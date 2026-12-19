package discovery

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sandbanks/beads-everywhere/pkg/config"
)

func TestFindRepositoriesStopsAtTopLevelBeads(t *testing.T) {
	root := t.TempDir()

	// Real project: top-level .beads plus nested .beads folders
	// (test fixtures, sample db files, temp dirs) that must be ignored.
	repo := filepath.Join(root, "beads_rust")
	mustMkdirAll(t, filepath.Join(repo, ".beads"))
	mustMkdirAll(t, filepath.Join(repo, "tests", "fixtures", "workspace_failures", "corrupt_db_text", ".beads"))
	mustMkdirAll(t, filepath.Join(repo, "tests", "fixtures", "workspace_failures", "db_jsonl_disagreement", ".beads"))
	mustMkdirAll(t, filepath.Join(repo, "sample_beads_db_files", "repro_x", ".beads"))
	mustMkdirAll(t, filepath.Join(repo, "temp_test", ".beads"))

	// Sibling project nested deeper under the root must still be found.
	sibling := filepath.Join(root, "rust", "agentic_ssh")
	mustMkdirAll(t, filepath.Join(sibling, ".beads"))

	d := NewDiscoverer(&config.Config{
		ScanRoots:   []string{root},
		IgnoredDirs: []string{".git", "node_modules", "target", "vendor"},
	})

	projects, err := d.FindRepositories()
	if err != nil {
		t.Fatalf("FindRepositories: %v", err)
	}

	got := make(map[string]bool)
	for _, p := range projects {
		got[p.Path] = true
	}

	if len(projects) != 2 {
		t.Fatalf("expected 2 projects, got %d: %v", len(projects), projects)
	}
	if !got[repo] {
		t.Errorf("missing top-level project %s", repo)
	}
	if !got[sibling] {
		t.Errorf("missing sibling project %s", sibling)
	}

	for _, nested := range []string{
		filepath.Join(repo, "tests", "fixtures", "workspace_failures", "corrupt_db_text"),
		filepath.Join(repo, "tests", "fixtures", "workspace_failures", "db_jsonl_disagreement"),
		filepath.Join(repo, "sample_beads_db_files", "repro_x"),
		filepath.Join(repo, "temp_test"),
	} {
		if got[nested] {
			t.Errorf("nested .beads under %s must not be registered as a project", nested)
		}
	}
}

func TestFindRepositoriesSkipsHiddenDirSubtrees(t *testing.T) {
	root := t.TempDir()
	rootBase := filepath.Base(root)

	// 1. Hidden directory WITHOUT a top-level .beads containing nested .beads dirs.
	hiddenNoTop := filepath.Join(root, "beads_rust")
	mustMkdirAll(t, filepath.Join(hiddenNoTop, "tests", "fixtures", "corrupt_db_text", ".beads"))
	mustMkdirAll(t, filepath.Join(hiddenNoTop, "sample", "repro", ".beads"))

	// 2. Hidden directory WITH a top-level .beads and nested .beads.
	hiddenWithTop := filepath.Join(root, "hidden_with_top")
	mustMkdirAll(t, filepath.Join(hiddenWithTop, ".beads"))
	mustMkdirAll(t, filepath.Join(hiddenWithTop, "nested", ".beads"))

	// 3. Relative suffix entry in HiddenRepos; sibling must still be discovered.
	hiddenSuffix := filepath.Join(root, "rust", "hidden_sub")
	mustMkdirAll(t, filepath.Join(hiddenSuffix, "deep", ".beads"))
	visibleSibling := filepath.Join(root, "rust", "visible_repo")
	mustMkdirAll(t, filepath.Join(visibleSibling, ".beads"))

	// 4. Absolute path entry with a trailing slash.
	absHidden := filepath.Join(root, "abs_hidden")
	mustMkdirAll(t, filepath.Join(absHidden, "nested", ".beads"))

	// 5. Child directory matching filepath.Base(root) must be skipped without aborting root scan.
	childSameAsRoot := filepath.Join(root, rootBase)
	mustMkdirAll(t, filepath.Join(childSameAsRoot, "nested", ".beads"))

	// 6. IgnoredDirs directory WITHOUT a top-level .beads containing nested .beads dirs.
	ignoredDir := filepath.Join(root, "node_modules")
	mustMkdirAll(t, filepath.Join(ignoredDir, "some_pkg", ".beads"))

	d := NewDiscoverer(&config.Config{
		ScanRoots:   []string{root},
		IgnoredDirs: []string{"node_modules"},
		HiddenRepos: []string{
			"BEADS_RUST",
			"hidden_with_top",
			"rust/hidden_sub",
			absHidden + string(filepath.Separator),
			rootBase,
		},
	})

	projects, err := d.FindRepositories()
	if err != nil {
		t.Fatalf("FindRepositories: %v", err)
	}

	got := make(map[string]bool)
	for _, p := range projects {
		got[p.Path] = true
	}

	if len(projects) != 1 {
		t.Fatalf("expected 1 project (%s), got %d: %v", visibleSibling, len(projects), projects)
	}
	if !got[visibleSibling] {
		t.Errorf("missing visible sibling project %s", visibleSibling)
	}

	for _, excluded := range []string{
		filepath.Join(hiddenNoTop, "tests", "fixtures", "corrupt_db_text"),
		filepath.Join(hiddenNoTop, "sample", "repro"),
		hiddenWithTop,
		filepath.Join(hiddenWithTop, "nested"),
		filepath.Join(hiddenSuffix, "deep"),
		filepath.Join(absHidden, "nested"),
		filepath.Join(childSameAsRoot, "nested"),
		filepath.Join(ignoredDir, "some_pkg"),
	} {
		if got[excluded] {
			t.Errorf("excluded path %s must not be registered as a project", excluded)
		}
	}
}

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}