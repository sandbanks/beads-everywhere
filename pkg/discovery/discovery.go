package discovery

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sandbanks/beads-everywhere/pkg/config"
	"github.com/sandbanks/beads-everywhere/pkg/models"
)

type Discoverer struct {
	cfg *config.Config
}

func NewDiscoverer(cfg *config.Config) *Discoverer {
	return &Discoverer{cfg: cfg}
}

func (d *Discoverer) isRepoHidden(name, path string) bool {
	for _, hide := range d.cfg.HiddenRepos {
		hide = strings.TrimSpace(hide)
		if hide == "" {
			continue
		}
		hide = filepath.Clean(hide)
		if strings.EqualFold(name, hide) || path == hide || strings.HasSuffix(path, string(filepath.Separator)+hide) {
			return true
		}
	}
	return false
}

func (d *Discoverer) isRepoPermitted(name, path string) bool {
	// If allowed_repos whitelist is defined, must match at least one
	if len(d.cfg.AllowedRepos) > 0 {
		allowed := false
		for _, allow := range d.cfg.AllowedRepos {
			if strings.EqualFold(name, allow) || path == allow || strings.HasSuffix(path, "/"+allow) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}

	if d.isRepoHidden(name, path) {
		return false
	}

	return true
}

func (d *Discoverer) FindRepositories() ([]models.Project, error) {
	return d.findRepositoriesInRoots(d.cfg.ScanRoots, false)
}

func (d *Discoverer) FindAllRepositories() ([]models.Project, error) {
	active, err := d.findRepositoriesInRoots(d.cfg.ScanRoots, false)
	if err != nil {
		return nil, err
	}
	if len(d.cfg.ArchiveRoots) == 0 {
		return active, nil
	}
	archived, err := d.findRepositoriesInRoots(d.cfg.ArchiveRoots, true)
	if err != nil {
		return active, nil
	}
	combined := append(active, archived...)
	sort.Slice(combined, func(i, j int) bool {
		return strings.ToLower(combined[i].Name) < strings.ToLower(combined[j].Name)
	})
	return combined, nil
}

func (d *Discoverer) findRepositoriesInRoots(roots []string, isArchived bool) ([]models.Project, error) {
	ignoredMap := make(map[string]bool)
	for _, ign := range d.cfg.IgnoredDirs {
		ignoredMap[ign] = true
	}

	var mu sync.Mutex
	projectsMap := make(map[string]models.Project)
	var wg sync.WaitGroup

	for _, root := range roots {
		rootPath, err := filepath.Abs(root)
		if err != nil {
			continue
		}

		info, err := os.Stat(rootPath)
		if err != nil || !info.IsDir() {
			continue
		}

		wg.Add(1)
		go func(searchDir string) {
			defer wg.Done()

			_ = filepath.WalkDir(searchDir, func(path string, dEntry fs.DirEntry, walkErr error) error {
				if walkErr != nil || !dEntry.IsDir() {
					return nil
				}

				name := dEntry.Name()

				// Skip ignored directories (except search root itself)
				if path != searchDir && ignoredMap[name] {
					return filepath.SkipDir
				}

				// Skip hidden directories (except search root itself) so we never
				// descend into an excluded folder looking for nested .beads dirs.
				if path != searchDir && d.isRepoHidden(name, path) {
					return filepath.SkipDir
				}

				// A directory containing .beads is a project boundary.
				// Register the project and stop at the top level: never
				// descend into it looking for nested .beads folders.
				if info, err := os.Stat(filepath.Join(path, ".beads")); err == nil && info.IsDir() {
					repoDir := path
					repoName := filepath.Base(repoDir)

					if d.isRepoPermitted(repoName, repoDir) {
						hasGit := false
						if _, err := os.Stat(filepath.Join(repoDir, ".git")); err == nil {
							hasGit = true
						}

						mu.Lock()
						projectsMap[repoDir] = models.Project{
							Name:     repoName,
							Path:     repoDir,
							HasGit:   hasGit,
							Archived: isArchived,
						}
						mu.Unlock()
					}

					return filepath.SkipDir
				}

				return nil
			})
		}(rootPath)
	}

	wg.Wait()

	var result []models.Project
	for _, p := range projectsMap {
		result = append(result, p)
	}

	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result, nil
}
