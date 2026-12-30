# hihuu-cli

Command-line companion & interactive Terminal UI for **Hihuu** (`hihuu-app` + `hihuu-backend`), written in Go.

## Build & Install

```bash
cd hihuu-cli
make build          # builds ./hihuu with version/commit/buildDate ldflags
make install        # installs into GOBIN / GOPATH/bin
# or directly:
go build -o hihuu ./cmd/hihuu
```

## Configuration

Configuration and credentials are stored under your OS config directory (`$XDG_CONFIG_HOME/hihuu` on Linux) with `0700` directory and `0600` file permissions.

```bash
hihuu config set --api-url https://hihuu-backend.<subdomain>.workers.dev \
  --google-client-id <GOOGLE_WEB_CLIENT_ID>
hihuu config show
```

Environment overrides:
- `HIHUU_API_URL`
- `HIHUU_GOOGLE_CLIENT_ID`
- `HIHUU_DEVICE_NAME`
- `HIHUU_TOKEN` (Bearer `hhu_...` token)
- `HIHUU_CONFIG_DIR`
- `HIHUU_DATA_DIR` (local working copy directory; default `$XDG_DATA_HOME/hihuu` or `~/.local/share/hihuu`)

## Usage

```bash
# Check backend health
hihuu health

# Sign in via web browser (default; no GOOGLE_CLIENT_ID needed on CLI)
hihuu auth login
# Sign in with pairing code (best for SSH / WSL / headless / phone)
hihuu auth login --device
# Legacy direct Google OAuth loopback
hihuu auth login --direct-google --google-client-id <GOOGLE_WEB_CLIENT_ID>
hihuu auth status
hihuu auth profile --nickname "Perdi"
hihuu auth google-token
hihuu auth sessions
hihuu auth logout

# Launch interactive full-screen Terminal UI (Bubble Tea + Lipgloss)
# Connects to /v1/realtime over WebSocket for live updates from hihuu-app
hihuu tui                  # or: hihuu ui
hihuu tui --tab habits     # jump directly to a tab (today|notes|habits|focus|journal)

# Optional external integrations (incremental Google OAuth consent)
hihuu integrations list
hihuu integrations authorize google_tasks    # or: google_calendar | all
hihuu integrations enable google_tasks
hihuu integrations disable google_tasks
hihuu integrations sync google_tasks

# Daily dashboard & cross-search
hihuu today
hihuu search --tag work "sprint"

# Export notes & journals to Markdown (with YAML frontmatter)
hihuu export md --output ./hihuu-markdown

# Shell completion
source <(hihuu completion bash)
# hihuu completion zsh > "${fpath[1]}/_hihuu"
# hihuu completion fish > ~/.config/fish/completions/hihuu.fish

# Sync local working copy with cloud backup (with conflict detection)
hihuu sync status
hihuu sync pull
hihuu sync push

# Todos (Google Tasks synced via `hihuu auth google-token`)
hihuu todo lists
hihuu todo list-add --title "Work"
hihuu todo list --list "Work" --all
hihuu todo add --title "Ship v2" --priority high --status doing --due 2026-12-30 --time 14:30 --starred
hihuu todo show <id>
hihuu todo edit <id> --status blocked --notes "Waiting on review"
hihuu todo done <id>
hihuu todo undo <id>
hihuu todo delete <id> --yes

# Notes (supports full UUID or unambiguous prefix)
hihuu note add --title "Sprint Plan" --tags "work,go" --checklist "Build;Test" --pinned
hihuu note list --tag work
hihuu note show <id>
hihuu note edit <id> --editor
hihuu note check <id> 1
hihuu note pin <id>
hihuu note archive <id>
hihuu note delete <id>

# Habits & streaks
hihuu habit add --title "Read 20 pages" --target 20 --step 10 --unit pages
hihuu habit list
hihuu habit check <id>
hihuu habit uncheck <id>
hihuu habit show <id>

# Focus timer & stats
hihuu focus start --minutes 25 --task "Deep Work"
hihuu focus log --minutes 30 --task "Code Review"
hihuu focus list
hihuu focus stats --days 7

# Journal & templates
hihuu journal today --title "Daily Log" --mood great --editor
hihuu journal show 2026-12-29
hihuu journal list --mood great
hihuu journal templates

# Raw cloud & native workspace backup operations
hihuu backup meta
hihuu backup history
hihuu backup export --output workspace.json   # export native D1 tasks/calendar
hihuu backup pull --output backup.json
hihuu backup validate backup.json
hihuu backup inspect backup.json
hihuu backup diff                       # compare cloud latest vs local store
hihuu backup diff base.json target.json # compare two backup files
hihuu backup push backup.json
hihuu backup restore workspace.json --yes     # restore native workspace to D1
hihuu backup restore <snapshot-id> --yes --sync-local
hihuu backup delete --yes

# Machine-readable JSON output
hihuu --json sync status
```

## Testing & Release

```bash
make check          # runs gofmt check, go vet, and go test -race
make cover          # runs tests with coverage summary
make release        # cross-compiles linux/darwin/windows (amd64/arm64) + checksums.txt into dist/
```

GitHub Actions workflows are included in `.github/workflows/ci.yml` (cross-OS CI) and `.github/workflows/release.yml` (tagged `v*.*.*` releases).

## License

`hihuu-cli` is open source and released under the [MIT License](LICENSE).

The Hihuu backend (`hihuu-backend`) and hosted service are proprietary and closed source. Contributions to this repository are welcome and only require mock/unit tests (`make check`) without access to the production backend.
