# beads-everywhere Interface Contract

## Scope

`beads-everywhere` (`be`) is a standalone Go CLI and local web dashboard (`chi/v5`, `cobra`, HTMX, embedded `html/template`, and minified Tailwind CSS) for discovering, auditing, syncing, and managing `.beads/` issue databases across local repositories. It reads `.beads/issues.jsonl` directly for fast listing (falling back to `br`/`bd list --json` when empty) and shells out to `br` (preferred) or `bd` plus `git` for mutations, health/migration checks, initialization, and sync.

## Binaries & Entrypoints

| Component | Entrypoint | Purpose |
| :--- | :--- | :--- |
| `be` (symlinked as `beads-everywhere`; Cobra aliases: `beads-everywhere`, `beads-fleet`) | `cmd/be/main.go` | Single Go binary providing CLI fleet management and the embedded web command center. Installed locally at `~/go/bin/be` (or via Homebrew `sandbanks/tap/beads_everywhere` / `go install github.com/sandbanks/beads-everywhere/cmd/be@latest`). |

### Global Flags

- `-c, --config <path>`: Path to a `beads-everywhere` TOML config file.
- `--root <dir>`: Override `scan_roots` with a single directory (`~/` expanded).
- `--allow <csv>`: Comma-separated whitelist replacing `allowed_repos` (`~/` expanded).
- `--hide <csv>`: Comma-separated blacklist appended to `hidden_repos` (`~/` expanded).

### Subcommands

| Command | Aliases & Flags | Purpose |
| :--- | :--- | :--- |
| `(default)` | — | Lists open issues across active projects sorted by priority then creation date. |
| `scan` | `-a, --all` | Discovers active (or active + archive) `.beads/` repositories with open, in-progress, closed, and total issue counts. |
| `repos` | `projects`, `fleet` | Lists tracked active repositories with ready, in-progress, and total issue counts. |
| `ready` | `list`, `ls`; `-r, --repo` | Lists open issues across the fleet or filtered to a single project. |
| `search <query>` | — | Case-insensitive substring search across title, description, ID, and project (all statuses). |
| `create` | `-r, --repo` (req), `-t, --title` (req), `-d, --description`, `--type` (default `task`), `-p, --priority` (default `2`) | Creates an issue via `br`/`bd create` and asynchronously triggers Git sync. |
| `sync` | — | Runs `br`/`bd sync --flush-only` and `git pull --rebase` across all active Git-backed repositories. |
| `doctor` | `migrate`, `health`; `-r, --repair`, `-q, --quiet`, `--active-only` | Audits active + archive workspaces (or active only), auto-applies eligible `br doctor migrate-schema` plans, optionally repairs degraded workspaces, and reports health and issue counts. |
| `init [path]` | `-r, --repo`, `-p, --prefix` | Resolves a directory path or repository name (up to depth 2 under `scan_roots`) and runs `br`/`bd init`. |
| `web` | `ui`, `serve`; `-p, --port` | Starts the HTTP dashboard server. |

## Configuration & Discovery

Configuration resolution order (`pkg/config/config.go`):

1. `-c` / `--config` flag path
2. `~/.config/beads-everywhere/config.toml`
3. Legacy `~/.config/beads-fleet/config.toml`

If neither default file exists, `~/.config/beads-everywhere/config.toml` is created with defaults.

| TOML Key | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `scan_roots` | `[]string` | `["~/projects", "~/.config/nix-config"]` | Active roots displayed in the web UI and daily CLI commands. `~/` expanded. |
| `archive_roots` | `[]string` | `["~/archives", "~/bin"]` | Maintenance/archive roots included by `scan --all`, `doctor` (without `--active-only`), `findRepoPath`, and `GetIssue` fallback. `~/` expanded. |
| `allowed_repos` | `[]string` | `[]` | Optional whitelist matched by case-insensitive repo name, exact path, or `/<entry>` suffix. `~/` expanded. |
| `hidden_repos` | `[]string` | `[]` | Optional blacklist matched by case-insensitive name, exact path, or OS-separator suffix (whitespace trimmed and `filepath.Clean`ed). `~/` expanded. |
| `ignored_dirs` | `[]string` | `[".git", "node_modules", "target", "vendor", ".cache", "tmp", "dist", "build", ".idea", ".tokensave", ".doctor", "Library"]` | Exact directory names pruned during scanning. |
| `port` | `string` | `"8425"` | Default web UI listen port. |
| `default_repo` | `string` | *(omitted)* | Reserved optional config field (`omitempty`). |

### Discovery Rules (`pkg/discovery/discovery.go`)

- Walks each root concurrently using `filepath.WalkDir`.
- Skips any subdirectory (other than the search root itself) matching `ignored_dirs` or `hidden_repos` via `filepath.SkipDir` before descending, so excluded trees never leak nested `.beads/` directories.
- Treats the first directory containing `.beads/` as a project boundary and returns `filepath.SkipDir`, never descending into nested `.beads/` folders (e.g., test fixtures or sample DBs).
- Registers a discovered repository only if permitted by `allowed_repos` and not matched by `hidden_repos`.

## Ports

- **Web server (`be web`)**: Binds `0.0.0.0:8425` by default (port precedence: `--port` flag → `config.toml` `port` → `"8425"`).

## HTTP API & Web Endpoints

Defined in `runWebServer` (`cmd/be/main.go`):

| Method | Path | Params | Response |
| :--- | :--- | :--- | :--- |
| `GET` | `/static/*` | — | Serves embedded static assets (`static.go`, falling back to local `static/`). |
| `GET` | `/` | Query: `repo`, `status` (default `open`) | Full dashboard HTML (`base` template). |
| `GET` | `/issues/filter` | Query: `repo`, `status` | HTMX partial (`issue_list_with_tabs.html`, OOB tabs). |
| `GET` | `/issues/search` | Query: `repo`, `search` | HTMX partial across all statuses (`issue_list_with_tabs.html`, OOB tabs). |
| `POST` | `/issues` | Form: `repo`, `title`, `description`, `issue_type`, `priority` (default `2`) | Creates issue, triggers async Git sync, returns open issue list partial for `repo`. |
| `GET` | `/issues/{id}` | Path: `id` | Renders `issue_detail_modal.html`. |
| `GET` | `/issues/{id}/details` | Path: `id` | Renders `issue_detail_modal.html`. |
| `GET` | `/issues/{id}/edit` | Path: `id` | Renders `issue_edit_modal.html`. |
| `POST` | `/issues/{id}/edit` | Path: `id`; Form: `title`, `description`, `issue_type`, `priority` | Updates issue, triggers async Git sync, returns `issue_card.html`. |
| `POST` | `/issues/{id}/status` | Path: `id`; Query or form: `status` | Updates status (`closed` runs `close --reason=Completed`; other values run `update --status=...`), triggers async Git sync, returns `issue_card.html`. |
| `DELETE` | `/issues/{id}` | Path: `id` | Deletes issue via `br`/`bd delete`, triggers async Git sync, returns `200 OK`. |
| `POST` | `/sync` | — | Triggers async `SyncAll()` across active Git repositories; returns `200 OK` (`Syncing fleet...`). |

## External Dependencies

- **`br` (preferred) or `bd` CLI on `PATH`**: Issue CRUD, JSON fallback listing, `sync --flush-only`, `doctor` health/repair/schema migrations, and `init`.
- **`git` on `PATH`**: Background `pull --rebase`, `add .beads/issues.jsonl`, `commit`, and `push` on sync and issue mutations.
- **`tailwindcss` CLI (build-time only)**: Compiles `static/css/input.css` to embedded `static/css/output.css` (`just css`).

## Build, Service & Release Targets

- **Local build & deploy (`justfile`)**:
  - `just css` — Compile and minify `static/css/output.css`.
  - `just build` — Run `css` and build `./be` from `./cmd/be`.
  - `just cross-build` — Build static binaries (`CGO_ENABLED=0`) in `dist/` for `darwin/arm64`, `linux/amd64`, and `linux/arm64`.
  - `just install` — Build, copy to `~/go/bin/be`, symlink `~/go/bin/beads-everywhere`, and ad-hoc `codesign` on macOS.
  - `just restart` / `just deploy` — Restart the background service (`deploy` runs `install` then `restart`).
  - `just logs` — Tail `~/logs/beads-everywhere.log` (fallback `~/logs/beads-fleet.log`).
  - `just dev` — Build and run `./be web --port 8425`.
  - `just clean` — Remove built binaries and `static/css/output.css`.
- **Local background service**:
  - **macOS (`launchd` via `~/.config/nix-config/home.nix`)**: `org.nix-community.home.beads_everywhere` runs `~/go/bin/be web --port 8425` with `WorkingDirectory=~/projects` and logs to `~/logs/beads-everywhere.log`.
  - **Linux (`systemd --user`)**: `beads-everywhere` (fallback `beads-fleet` in `just restart`).
- **CI & Distribution**:
  - **GitHub Actions (`.github/workflows/ci.yml`)**: Runs `go mod verify`, `go test -v ./...`, and `go build -v ./cmd/be` on push/PR to `main`.
  - **GitHub Actions (`.github/workflows/release.yml`)**: On non-prerelease GitHub Release publish, builds static (`CGO_ENABLED=0`) archives and Homebrew bottles for `darwin-arm64` (`arm64_sonoma`), `linux-amd64` (`x86_64_linux`), and `linux-arm64` (`arm64_linux`), uploads them to the release, and updates `sandbanks/homebrew-tap` (`Formula/beads_everywhere.rb`).
  - **Forgejo (`.forgejo/workflows/ci.yml`)**: No-op shield on `pi5-runner`; builds and releases are owned by GitHub Actions.
