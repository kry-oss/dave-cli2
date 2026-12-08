# CLAUDE.md — dave-cli2

A terminal UI for the DAVE deployment platform, built in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Building and running

```bash
go run .          # run directly
go build -o dave  # build binary
go vet ./...      # lint
```

Tests: `go test ./...` (currently only `internal/api/mappings_filter_test.go`).

## Architecture

The app follows the Bubble Tea Elm-style architecture: every model is a plain struct with `Init`, `Update`, and `View` — all value receivers. State is updated by returning a new copy of the model, never by mutating in place.

### Model hierarchy

```
Model                   (model.go)        — root; handles auth state machine
└── mainModel           (main_view.go)    — root tab bar (Projects / Environments)
    ├── projectsModel   (projects.go)     — project list + search + detail tabs
    │   ├── releasesModel    (releases_tab.go)
    │   ├── deploymentsModel (deployments_tab.go)
    │   └── mappingsModel    (mappings_tab.go)
    ├── envsModel       (environments.go) — environment list + detail tabs
    └── mineModel       (mine_tab.go)     — "My mappings": mappings updatedBy the session user, all environments
```

`mineModel` loads via `api.Client.ListAllDeploymentMappings()` (one call per environment, 8 in parallel; failed environments are reported, not fatal) and filters with `api.FilterMappings` at render time. The same two functions back the `dave mappings mine` CLI command. `enter` edits a mapping and `r` reverts it to `release`; both host a throwaway `mappingsModel` whose edit modal and update workflow are reused as-is. `mineModel.update` forwards all messages to it while `edit.editModal != nil`.

### Message routing

Bubble Tea delivers messages to the root `Model.Update`. Non-key messages (API results, spinner ticks) are forwarded down the hierarchy manually via explicit `case` type-switches in `projects.go` and `main_view.go`. **If you add a new async message type, you must add it to the forwarding `case` list in `projects.go` (and `environments.go` if applicable) or the message will be silently dropped.**

### Auth state machine

`Model` cycles through four states:

| State | Meaning |
|---|---|
| `stateChecking` | Pinging `/dave/ping` to validate the session |
| `stateLogin` | OAuth device-flow login |
| `stateMain` | Normal operation |
| `stateError` | Unrecoverable error (server down, etc.) |

A 401 from any API call emits `unauthorizedMsg`, which triggers a re-auth modal overlay without losing the current view. After successful re-auth, the original command that failed is retried via the `retry tea.Cmd` stored in `reAuthModal`.

### Authentication

Priority order:
1. `DAVE_API_KEY` env var → sent as `Dave-API-Key` header
2. Session cookie stored at `~/.dave/session` → sent as `Cookie: dave-session=...`

Session is written by `auth.SaveSessionID()` after a successful OAuth device-flow login.

### Configuration

Loaded by `config.Load()` from environment variables:

| Var | Default | Purpose |
|---|---|---|
| `DAVE_HOST` | `https://dave.webbhalsa.com` | API base URL |
| `DAVE_API_KEY` | — | API key auth (skips OAuth) |

### API client (`internal/api/`)

`client.go` — thin HTTP wrapper. All methods call `doRequest(method, path, body, result)` which handles auth headers, JSON marshalling, error parsing, and the `ErrUnauthorized` sentinel.

`types.go` — request/response structs. `FlexTime` is a custom JSON time type that handles timestamps with and without timezone offsets (including millisecond precision via `time.RFC3339Nano`).

### Window size propagation

`tea.WindowSizeMsg` is caught in `Model.Update` and forwarded explicitly to `mainModel` → `projectsModel`. Each sub-model that needs to know its available height stores it on `WindowSizeMsg` so that cursor/scroll boundary calculations in key handlers are correct. **If you add a new top-level sub-model, wire `WindowSizeMsg` forwarding the same way.**

### Styling

All colours and shared lipgloss styles live in `internal/tui/styles.go`. Inline ANSI escape sequences (raw `\033[48;2;R;G;Bm` strings) are used in a few places (notably the mappings edit modal) where lipgloss `Width()` rendering would otherwise strip background colours from shorter lines.

`visualLen(s string) int` in `mappings_tab.go` computes the terminal display width of a string accounting for double-wide characters (emoji, CJK), used for button padding calculations.

## Key files

| File | Responsibility |
|---|---|
| `main.go` | Entry point — wires config, API client, Bubble Tea program |
| `internal/config/config.go` | Env-var config loading |
| `internal/auth/session.go` | Read/write `~/.dave/session` |
| `internal/api/types.go` | All API request/response types |
| `internal/api/client.go` | All API calls |
| `internal/tui/model.go` | Root model + auth state machine |
| `internal/tui/main_view.go` | Root tab bar (Projects / Environments) |
| `internal/tui/projects.go` | Project list, search, message routing |
| `internal/tui/mappings_tab.go` | Deployment mappings tab (most complex) |
| `internal/tui/releases_tab.go` | Releases tab (branch list + release list) |
| `internal/tui/deployments_tab.go` | Deployments tab (env list + deployment list) |
| `internal/tui/environments.go` | Environments root tab |
| `internal/tui/mine_tab.go` | My mappings root tab |
| `internal/api/mappings_filter.go` | Cross-project mapping listing + updatedBy/branch filter (shared by CLI and TUI) |
| `internal/tui/styles.go` | All colours and lipgloss styles |

## Mappings tab — update workflow

The mappings edit modal has a multi-step async workflow triggered when the user presses Update:

1. **Updating** — PUT deployment mapping
2. **CheckingReleases** — list releases for the new branch
3. **FetchingRelease** — fetch full release info (commit details)
4. **AwaitingChoice** — show action buttons to the user (deploy existing release / trigger build / cancel)
5. **Deploying / Building** — execute the chosen action
6. **Done / Error** — terminal state

Progress is displayed as an append-only log (`[]workflowLogEntry`) rendered inside the modal. Spinner entries are replaced in-place via `replaceLastSpinner()` when a step completes. The modal closes and reloads the mapping list only if `didUpdate == true` (set when the PUT succeeds).

## DAVE API reference

The full API is documented in the README of the DAVE server repository. Key endpoints used by this CLI:

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/dave/environments` | List all environments |
| POST | `/dave/environments` | Create environment — body: `{"id", "environmentTypeId"}` |
| GET | `/dave/environmenttypes` | List environment types — returns `{"hits": [{"id", "name"}]}` |
| GET | `/dave/environments/:id/attributes` | Get environment attributes |
| POST | `/dave/environments/:id/attributes` | Set attributes — body: `{"attributes": [{key, value}]}` |
| GET | `/dave/projects/:id/isadmin` | Returns bare `true`/`false` for admin check |

**Auth**: All endpoints accept both API Key (`Dave-API-Key` header) and OAuth session cookie. Create/mutate operations are not restricted to API key only — OAuth works too.

## Releasing

### 1. Add a changelog entry

Before tagging, add an entry for the new version to the **top** of `internal/changelog/entries.json`:

```json
{
  "version": "v1.2.3",
  "date": "YYYY-MM-DD",
  "changes": [
    "Short description of change one",
    "Short description of change two"
  ]
}
```

This file is embedded in the binary at build time and shown to users as a "What's new" splash screen on first launch after upgrading. GoReleaser will fail if the entry is missing.

### 2. Commit and tag

```bash
git add internal/changelog/entries.json
git commit -m "release v1.2.3"
git tag v1.2.3
git push origin main --tags
```

GoReleaser builds binaries for darwin/linux × amd64/arm64, publishes a GitHub Release, and updates the Homebrew formula in `Formula/` of `kry-oss/homebrew-tap` (with a token from the kry-oss tap GitHub App).
