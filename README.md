# hihuu-cli

Command-line companion & interactive Neovim-style Terminal UI for **Hihuu** (`hihuu-app` + `hihuu-backend`), written in Go.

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
hihuu config set --device-name "Work Laptop" --auto-sync=true
hihuu config show
```

Environment overrides:
- `HIHUU_GOOGLE_CLIENT_ID`
- `HIHUU_DEVICE_NAME`
- `HIHUU_AUTO_SYNC` (`true`/`false` — enables debounced background push & sync-on-exit in TUI)
- `HIHUU_TOKEN` (Bearer `hhu_...` token)
- `HIHUU_CONFIG_DIR`
- `HIHUU_DATA_DIR` (local working copy directory; default `$XDG_DATA_HOME/hihuu` or `~/.local/share/hihuu`)

## Usage

Running bare `hihuu` in an interactive terminal launches the full-screen TUI directly (with a first-run login/offline onboarding prompt when no credentials or local store exist). Non-TTY invocations, `--json`, and `hihuu --help` print structured CLI help.

```bash
# Launch interactive full-screen Terminal UI (Bubble Tea + Lipgloss)
hihuu                      # launches TUI in interactive TTY
hihuu tui                  # explicit TUI launch (alias: hihuu ui)
hihuu tui --tab todos      # jump directly to a tab (today|todos|habits|focus|notes|journal)
hihuu tui --offline        # skip first-run login prompt and start in local offline mode

# Check backend health & run full local/cloud diagnostics
hihuu health
hihuu doctor               # checks CLI, $EDITOR, config, credentials, local store, API & Google Tasks
hihuu doctor --offline     # local-only diagnostics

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

# Optional external integrations (incremental Google OAuth consent)
hihuu integrations list
hihuu integrations authorize google_tasks    # or: google_calendar | all
hihuu integrations enable google_tasks
hihuu integrations disable google_tasks
hihuu integrations sync google_tasks

# Daily dashboard, weekly review, calendar agenda & cross-search
hihuu today
hihuu review               # 7-day productivity insights (habits, focus sparkline, moods)
hihuu cal                  # today's Google Calendar agenda (or: hihuu cal week)
hihuu search --tag work "sprint"
hihuu update               # check GitHub Releases for newer hihuu-cli versions (or: hihuu version --check)

# Stdin piping for quick capture
pbpaste | hihuu note add "Meeting Notes"
git log -5 --oneline | hihuu journal today --title "Daily Progress"

# Export & import Markdown / Obsidian (with YAML frontmatter)
hihuu export md --output ./hihuu-markdown
hihuu import md ./obsidian-vault --tag imported

# Shell completion
source <(hihuu completion bash)
# hihuu completion zsh > "${fpath[1]}/_hihuu"
# hihuu completion fish > ~/.config/fish/completions/hihuu.fish

# Sync local working copy with cloud backup (with conflict detection & offline-to-online merge)
hihuu sync status
hihuu sync pull
hihuu sync push
```

### Interactive CLI Pickers (No Need to Memorize IDs)

When run in an interactive terminal (TTY), subcommands that normally require `<id>` automatically open a scrollable interactive picker if `<id>` is omitted:

```bash
# Notes (supports full UUID, prefix, or interactive picker when <id> is omitted)
hihuu note list --tag work
hihuu note add "Sprint Plan" --tags "work,go" --checklist "Build;Test" --pinned  # positional title or interactive prompt
hihuu note show            # opens picker (or pass <id>)
hihuu note edit            # picks note and opens $EDITOR (or pass <id> [flags])
hihuu note check           # picks note & checklist item (or pass <id> <item-number>)
hihuu note pin             # or: unpin / archive / unarchive / delete

# Habits & streaks
hihuu habit list
hihuu habit add "Read 20 pages" --target 20 --step 10 --unit pages               # positional title or interactive prompt
hihuu habit check          # opens picker (or pass <id>)
hihuu habit uncheck
hihuu habit show
hihuu habit delete         # opens picker + interactive confirmation (or pass <id> --yes)

# Todos (Google Tasks)
hihuu todo lists
hihuu todo list-add --title "Work"
hihuu todo list --list "Work" --all
hihuu todo add "Ship v2" --priority high --status doing --due 2026-12-30 --time 14:30 --starred
hihuu todo show            # opens picker (or pass <id>)
hihuu todo done            # picks incomplete todo (or pass <id>)
hihuu todo undo            # picks completed todo (or pass <id>)
hihuu todo edit <id> --status blocked --notes "Waiting on review"
hihuu todo delete          # opens picker + confirmation (or pass <id> --yes)

# Focus timer & stats
hihuu focus start --minutes 25 --task "Deep Work"
hihuu focus log --minutes 30 --task "Code Review"
hihuu focus list
hihuu focus stats --days 7

# Journal & templates
hihuu journal today --title "Daily Log" --mood great --editor
hihuu journal list --mood great
hihuu journal show         # opens picker (or pass <id|YYYY-MM-DD>)
hihuu journal delete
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

## TUI Neovim Keybindings

The TUI uses explicit modes (**`NORMAL`**, **`INSERT`**, **`COMMAND`**, **`SEARCH`**) shown in a pinned bottom statusline. Press `Esc` or `Ctrl+[` anytime to return to `NORMAL` mode.

| Category | Keys | Action |
| :--- | :--- | :--- |
| **Count Prefix** | `1`–`9` | Repeat motions/tabs (e.g. `5j`, `3k`, `10G`, `2gt`) |
| **Motions** | `j`/`k`, `gg`/`G`, `Ctrl+d`/`Ctrl+u`, `Ctrl+f`/`Ctrl+b` | Move cursor, jump top/bottom, half/full page scroll |
| **Tabs** | `gt` / `gT`, `[1-6]gt`, `Tab` / `Shift+Tab`, `:1`–`:6` | Switch between `1:Today`, `2:Todos`, `3:Habits`, `4:Focus`, `5:Notes`, `6:Journal` |
| **Split Panes** | `Ctrl+w h` / `l` / `w` (or `h` / `l`) | Switch focus between list pane and detail pane (scroll long notes/journals or toggle checklists) |
| **Notes Checklist** | `Ctrl+w l` then `j`/`k` + `Space`/`Enter`/`x` | Select and toggle checklist items directly in the Notes detail pane |
| **Create & Edit** | `o` / `a`, `e` / `i`, `E` | Create new item, quick modal edit, or open Note/Journal in `$EDITOR` (`nvim`/`vi`) |
| **Operators** | `dd`, `yy`, `u`, `p` | Delete/trash item, yank to register, undo last action, pin note / cycle Todo priority |
| **Todos & Today** | `L` / `:list`, `t` / `T`, `f`, `j`/`k` + `Space` on Today | Switch task list, set due today/tomorrow, launch Focus timer from Todo (`f`), or check-in habits from `1:Today` |
| **Focus & Clipboard** | `t` (Focus), `yy` | Set/clear active focus task label; `yy` copies directly to OS clipboard (native / OSC 52) |
| **Command Palette** | `Ctrl+p` | Global fuzzy quick-jump across all Notes, Habits, Journals, Todos & actions |
| **Search** | `/`, `n` / `N`, `:noh` | Inline filter/search, jump next/previous match, clear search |
| **Sync & Auth** | `S`, `:sync`, `:push`, `:pull`, `:autosync [on\|off]`, `:login` | Sync with cloud, toggle 3s debounced auto-sync, or sign in from TUI |
| **Commands** | `:w`, `:q`, `:wq`, `:e`, `:edit!`, `:nvim`, `:new`, `:help` | Save, quit, reload, open external editor, create item, open help |
| **Insert Mode** | `Ctrl+w`, `Ctrl+u`, `Ctrl+a`, `Ctrl+e`, `Ctrl+h` | Delete word, clear to start, jump start/end of line, backspace |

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
