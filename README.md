# dave

A terminal UI for [DAVE](https://github.com/webbhalsa/dave), Kry's deployment orchestration platform. Browse projects, releases, deployments, and manage deployment mappings — all from the command line.

## Installation

> **Upgrading from the old Python-based dave CLI?** Uninstall it first to avoid conflicts:
> ```bash
> pip3 uninstall dave
> ```

```bash
brew install kry-oss/tap/dave
```

Upgrade with `brew upgrade dave`.

> **Installed from `webbhalsa/tap` before?** Switch to the new tap:
> ```bash
> brew uninstall dave && brew install kry-oss/tap/dave
> ```

## Usage

Running `dave` with no arguments opens the interactive TUI. Passing any argument switches to CLI mode.

### Authentication

```bash
dave auth login    # log in via browser (OAuth device flow)
dave auth status   # show who you're logged in as
dave auth logout   # remove the stored session
```

Authentication is implicit — any command that requires it will prompt you to log in if your session is missing or expired. You can also authenticate with an API key by setting `DAVE_API_KEY`.

### Projects

```bash
dave projects list
dave projects get <project-id>
dave projects create <project-id> --repository <org/repo> --service-name <name>
dave projects delete <project-id> --yes
```

### Environments

```bash
dave environments list
dave environments get <env-id>
dave environments create <env-id> --type <type-id>
dave environments delete <env-id> --yes
dave environments types                        # list available environment types
```

#### Attributes

```bash
dave environments attrs list <env-id>
dave environments attrs set <env-id> key=value [key=value ...]
dave environments attrs delete <env-id> <key> [key ...]
```

### Releases

```bash
dave releases list <project-id> [--branch <branch>] [--limit 20]
dave releases get <project-id> <release-id>
```

### Deployments

```bash
dave deployments list <project-id> [--environment <env-id>] [--limit 20]
dave deployments get <project-id> <deployment-id>
dave deployments create <project-id> --environment <env-id> --release <release-id>
dave deployments wait <project-id> <deployment-id> [--interval 10] [--timeout 600]
```

`deployments wait` polls until the deployment reaches a terminal state (success, failure, error, etc.) and exits 0 on success, 1 on failure. Useful for CI/CD pipelines and AI agents.

### Deployment mappings

```bash
dave mappings list <project-id> [--interpolate]
dave mappings mine [--ignore-branches release] [--user <name>]   # mappings you last changed, across all environments
dave mappings create <project-id> --environment <env-id> --branch <branch> [--auto-deploy]
dave mappings update <project-id> <mapping-id> --branch <branch> [--auto-deploy]
dave mappings delete <project-id> <mapping-id> --yes
```

`mappings mine` goes through every environment and keeps the mappings whose "updated by" matches your session (full name, email or username). `--ignore-branches` is a comma-separated list and defaults to `release`; pass `--ignore-branches ""` to include every branch. Wildcard mappings (environment `test-*`) are not listed. If a single environment fails to load, the rest is still printed and a warning goes to stderr.

The TUI has the same view under the **[Y] My mappings** tab. Press `enter` on a row to open the usual edit dialog and change the branch or auto-deploy. Press `r` to set that mapping back to `release` in one step; both offer to deploy the latest release afterwards.

### Builds

```bash
dave build dispatch <project-id> --ref <branch-or-sha>
```

### Global flags

| Flag | Short | Description |
|------|-------|-------------|
| `--json` | `-j` | Output as JSON instead of a table |
| `--help` | `-h` | Help for any command |

### Exit codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | General error |
| 2 | Authentication error |
| 3 | Resource not found |

### Update notifications

If a newer version is available, a banner is printed to stderr after the command output:

```
Update available: v1.2.3 → v1.3.0  Run: brew upgrade kry-oss/tap/dave
```

---

## Releasing a new version

1. Make sure your changes are merged to `main`.
2. Add a changelog entry to the **top** of `internal/changelog/entries.json`:
   ```json
   {
     "version": "v1.2.3",
     "date": "YYYY-MM-DD",
     "changes": [
       "Short description of what changed",
       "Another change"
     ]
   }
   ```
   This is shown to users as a "What's new" splash screen on first launch after upgrading. The release will fail if the entry is missing.
3. Commit and tag:
   ```bash
   git add internal/changelog/entries.json
   git commit -m "release v1.2.3"
   git tag v1.2.3
   git push origin main --tags
   ```
4. The [Release workflow](.github/workflows/release.yml) builds binaries for macOS and Linux and publishes a GitHub Release. GoReleaser then writes `Formula/dave.rb` in [kry-oss/homebrew-tap](https://github.com/kry-oss/homebrew-tap), using a short-lived token from the kry-oss tap GitHub App.

Tags must follow [semver](https://semver.org/) and start with `v` (e.g. `v1.2.3`).

## License

[MIT](LICENSE)
