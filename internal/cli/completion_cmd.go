package cli

import (
	"errors"
	"fmt"
	"strings"
)

func (a *App) runCompletion(args []string) error {
	if len(args) != 1 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "completion",
			Summary: "Generate shell completion script for bash, zsh, or fish.",
			Usage:   "hihuu completion <bash|zsh|fish>",
			Groups: []helpGroup{
				{
					Title: "Shells",
					Items: []helpItem{
						{"bash", "Generate Bash completion script"},
						{"zsh", "Generate Zsh completion script"},
						{"fish", "Generate Fish completion script"},
					},
				},
			},
			Examples: []string{
				"source <(hihuu completion bash)",
				`hihuu completion zsh > "${fpath[1]}/_hihuu"`,
				"hihuu completion fish > ~/.config/fish/completions/hihuu.fish",
			},
		})
		if len(args) == 0 {
			return errors.New("shell argument required (bash|zsh|fish)")
		}
		return nil
	}

	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "bash":
		_, err := fmt.Fprint(a.Stdout, bashCompletionScript)
		return err
	case "zsh":
		_, err := fmt.Fprint(a.Stdout, zshCompletionScript)
		return err
	case "fish":
		_, err := fmt.Fprint(a.Stdout, fishCompletionScript)
		return err
	default:
		return fmt.Errorf("unsupported shell %q (supported: bash, zsh, fish)", args[0])
	}
}

const bashCompletionScript = `# bash completion for hihuu
_hihuu_completions() {
  local cur prev cmd sub
  COMPREPLY=()
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"

  local top_cmds="tui ui today review cal calendar search export import sync integrations todo note habit focus journal backup auth config health doctor update completion version help"

  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "${top_cmds} --json --help" -- "${cur}") )
    return 0
  fi

  cmd="${COMP_WORDS[1]}"
  sub="${COMP_WORDS[2]}"
  if [[ "${cmd}" == "--json" ]]; then
    cmd="${COMP_WORDS[2]}"
    sub="${COMP_WORDS[3]}"
  fi

  case "${cmd}" in
    tui|ui)
      if [[ "${prev}" == "--tab" ]]; then
        COMPREPLY=( $(compgen -W "today todos habits focus notes journal" -- "${cur}") )
      else
        COMPREPLY=( $(compgen -W "--tab --offline --help" -- "${cur}") )
      fi
      ;;
    sync)         COMPREPLY=( $(compgen -W "status pull push" -- "${cur}") ) ;;
    integrations) COMPREPLY=( $(compgen -W "list authorize enable disable sync" -- "${cur}") ) ;;
    todo)         COMPREPLY=( $(compgen -W "lists list-add list show add edit done undo delete" -- "${cur}") ) ;;
    note)         COMPREPLY=( $(compgen -W "list show add edit pin unpin archive unarchive check delete" -- "${cur}") ) ;;
    habit)        COMPREPLY=( $(compgen -W "list show add check uncheck archive unarchive delete" -- "${cur}") ) ;;
    focus)        COMPREPLY=( $(compgen -W "start log list stats" -- "${cur}") ) ;;
    journal)      COMPREPLY=( $(compgen -W "today add list show delete templates" -- "${cur}") ) ;;
    backup)       COMPREPLY=( $(compgen -W "meta history export pull push validate inspect diff restore delete" -- "${cur}") ) ;;
    auth)         COMPREPLY=( $(compgen -W "login status profile google-token sessions revoke logout" -- "${cur}") ) ;;
    config)
      if [[ "${sub}" == "set" ]]; then
        COMPREPLY=( $(compgen -W "--device-name --google-client-id --auto-sync" -- "${cur}") )
      else
        COMPREPLY=( $(compgen -W "show set" -- "${cur}") )
      fi
      ;;
    export)       COMPREPLY=( $(compgen -W "md" -- "${cur}") ) ;;
    completion)   COMPREPLY=( $(compgen -W "bash zsh fish" -- "${cur}") ) ;;
  esac
}
complete -F _hihuu_completions hihuu
`

const zshCompletionScript = `#compdef hihuu

_hihuu() {
  local -a commands
  commands=(
    'tui:Launch interactive Terminal UI'
    'ui:Alias for tui'
    'review:Weekly productivity review'
    'import:Import Markdown files into local store'
    'today:Daily summary of habits, focus, journal, and pinned notes'
    'search:Search across notes, journals, and habits'
    'export:Export local data to Markdown'
    'sync:Sync local working copy with Hihuu cloud backup'
    'integrations:Manage optional Google Tasks and Calendar integrations'
    'todo:Manage Google Tasks synced with Hihuu'
    'note:Manage local notes'
    'habit:Track daily habits and streaks'
    'focus:Run focus timer and view stats'
    'journal:Write and browse journal entries'
    'backup:Manage cloud backups and diffs'
    'auth:Authenticate and manage sessions'
    'config:View or update CLI configuration'
    'health:Check backend health'
    'doctor:Run local and cloud diagnostics'
    'cal:View Google Calendar agenda'
    'update:Check for newer hihuu-cli releases'
    'completion:Generate shell completion scripts'
    'version:Print CLI version'
  )

  _arguments -C \
    '--json[Output machine-readable JSON]' \
    '1: :->cmd' \
    '*::arg:->args'

  case "$state" in
    cmd)
      _describe 'command' commands
      ;;
    args)
      case "$line[1]" in
        tui|ui)
          _arguments \
            '--tab[Initial tab]:tab:(today todos habits focus notes journal)' \
            '--offline[Skip first-run login prompt and start in offline mode]'
          ;;
        sync)         _values 'subcommand' status pull push ;;
        integrations) _values 'subcommand' list authorize enable disable sync ;;
        todo)         _values 'subcommand' lists list-add list show add edit done undo delete ;;
        note)         _values 'subcommand' list show add edit pin unpin archive unarchive check delete ;;
        habit)        _values 'subcommand' list show add check uncheck archive unarchive delete ;;
        focus)        _values 'subcommand' start log list stats ;;
        journal)      _values 'subcommand' today add list show delete templates ;;
        backup)       _values 'subcommand' meta history export pull push validate inspect diff restore delete ;;
        auth)         _values 'subcommand' login status profile google-token sessions revoke logout ;;
        config)
          if [[ "$line[2]" == "set" ]]; then
            _arguments \
              '--google-client-id[Google OAuth Web Client ID]:id:' \
              '--device-name[Device label]:name:' \
              '--auto-sync[Automatically push TUI edits to cloud]:enabled:(true false)'
          else
            _values 'subcommand' show set
          fi
          ;;
        export)       _values 'subcommand' md ;;
        completion)   _values 'shell' bash zsh fish ;;
      esac
      ;;
  esac
}

compdef _hihuu hihuu
`

const fishCompletionScript = `# fish completion for hihuu
complete -c hihuu -f
complete -c hihuu -n "__fish_use_subcommand" -a "tui" -d "Launch interactive Terminal UI"
complete -c hihuu -n "__fish_use_subcommand" -a "ui" -d "Alias for tui"
complete -c hihuu -n "__fish_use_subcommand" -a "review" -d "Weekly productivity review"
complete -c hihuu -n "__fish_use_subcommand" -a "import" -d "Import Markdown files into local store"
complete -c hihuu -n "__fish_use_subcommand" -a "today" -d "Daily dashboard summary"
complete -c hihuu -n "__fish_use_subcommand" -a "search" -d "Search notes, journals, and habits"
complete -c hihuu -n "__fish_use_subcommand" -a "export" -d "Export data to Markdown"
complete -c hihuu -n "__fish_use_subcommand" -a "sync" -d "Sync local store with cloud"
complete -c hihuu -n "__fish_use_subcommand" -a "integrations" -d "Manage Google Tasks and Calendar integrations"
complete -c hihuu -n "__fish_use_subcommand" -a "todo" -d "Manage Google Tasks"
complete -c hihuu -n "__fish_use_subcommand" -a "note" -d "Manage notes"
complete -c hihuu -n "__fish_use_subcommand" -a "habit" -d "Track habits and streaks"
complete -c hihuu -n "__fish_use_subcommand" -a "focus" -d "Focus timer and stats"
complete -c hihuu -n "__fish_use_subcommand" -a "journal" -d "Daily journal and templates"
complete -c hihuu -n "__fish_use_subcommand" -a "backup" -d "Manage cloud backups and diffs"
complete -c hihuu -n "__fish_use_subcommand" -a "auth" -d "Manage authentication and sessions"
complete -c hihuu -n "__fish_use_subcommand" -a "config" -d "Manage CLI configuration"
complete -c hihuu -n "__fish_use_subcommand" -a "health" -d "Check backend health"
complete -c hihuu -n "__fish_use_subcommand" -a "doctor" -d "Run local and cloud diagnostics"
complete -c hihuu -n "__fish_use_subcommand" -a "cal" -d "View Google Calendar agenda"
complete -c hihuu -n "__fish_use_subcommand" -a "update" -d "Check for newer hihuu-cli releases"
complete -c hihuu -n "__fish_use_subcommand" -a "completion" -d "Generate shell completion"
complete -c hihuu -n "__fish_use_subcommand" -a "version" -d "Print CLI version"

complete -c hihuu -n "__fish_seen_subcommand_from tui ui" -l tab -xa "today todos habits focus notes journal" -d "Initial TUI tab"
complete -c hihuu -n "__fish_seen_subcommand_from tui ui" -l offline -d "Skip first-run login prompt and start offline"
complete -c hihuu -n "__fish_seen_subcommand_from sync" -a "status pull push"
complete -c hihuu -n "__fish_seen_subcommand_from integrations" -a "list authorize enable disable sync"
complete -c hihuu -n "__fish_seen_subcommand_from todo" -a "lists list-add list show add edit done undo delete"
complete -c hihuu -n "__fish_seen_subcommand_from note" -a "list show add edit pin unpin archive unarchive check delete"
complete -c hihuu -n "__fish_seen_subcommand_from habit" -a "list show add check uncheck archive unarchive delete"
complete -c hihuu -n "__fish_seen_subcommand_from focus" -a "start log list stats"
complete -c hihuu -n "__fish_seen_subcommand_from journal" -a "today add list show delete templates"
complete -c hihuu -n "__fish_seen_subcommand_from backup" -a "meta history export pull push validate inspect diff restore delete"
complete -c hihuu -n "__fish_seen_subcommand_from auth" -a "login status profile google-token sessions revoke logout"
complete -c hihuu -n "__fish_seen_subcommand_from config" -a "show set"
complete -c hihuu -n "__fish_seen_subcommand_from config; and __fish_seen_subcommand_from set" -l google-client-id -d "Google OAuth Web Client ID"
complete -c hihuu -n "__fish_seen_subcommand_from config; and __fish_seen_subcommand_from set" -l device-name -d "Device label"
complete -c hihuu -n "__fish_seen_subcommand_from config; and __fish_seen_subcommand_from set" -l auto-sync -xa "true false" -d "Automatically push TUI edits to cloud"
complete -c hihuu -n "__fish_seen_subcommand_from export" -a "md"
complete -c hihuu -n "__fish_seen_subcommand_from completion" -a "bash zsh fish"
`
