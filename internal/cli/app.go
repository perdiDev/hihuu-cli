// Package cli implements the hihuu command-line interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/gcal"
	"github.com/perdidev/hihuu-cli/internal/gtasks"
	"github.com/perdidev/hihuu-cli/internal/store"
)

// App wires together IO streams, config store, local data store, and HTTP client construction.
type App struct {
	Version        string
	Commit         string
	BuildDate      string
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
	Interactive    *bool
	Store          *config.Store
	Data           *store.LocalStore
	NewClient         func(baseURL, token string) *client.Client
	NewTasksClient    func(accessToken string) *gtasks.Client
	NewCalendarClient func(accessToken string) *gcal.Client
	ReleaseAPIURL     string
	Now            func() time.Time
	TickInterval   time.Duration
	OpenEditor     func(initial string) (string, error)

	promptSelectFn  func(title string, options []selectOption) (string, error)
	promptConfirmFn func(title string, defaultYes bool) (bool, error)
	promptTextFn    func(title, placeholder, defaultValue string, masked bool) (string, error)
}

// NewApp constructs a production App using DefaultStore, DefaultLocalStore, and stdout/stderr.
func NewApp(version string) (*App, error) {
	cfgStore, err := config.DefaultStore()
	if err != nil {
		return nil, err
	}
	dataStore, err := store.DefaultLocalStore()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(version) == "" {
		version = "dev"
	}
	return &App{
		Version:      version,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
		Store:        cfgStore,
		Data:         dataStore,
		Now:          time.Now,
		TickInterval: time.Second,
		OpenEditor:   defaultOpenEditor,
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(
				baseURL,
				client.WithToken(token),
				client.WithUserAgent("hihuu-cli/"+version),
			)
		},
	}, nil
}

type globalOpts struct {
	jsonOutput bool
}

// Run executes the CLI with args (typically os.Args[1:]).
func (a *App) Run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("hihuu", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)

	var g globalOpts
	fs.BoolVar(&g.jsonOutput, "json", false, "Output machine-readable JSON")
	fs.Usage = func() { a.printRootUsage() }

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	rest := fs.Args()
	if len(rest) == 0 {
		if a.isInteractive(g) {
			return a.runTUI(ctx, g, nil)
		}
		a.printRootUsage()
		return nil
	}

	switch rest[0] {
	case "help", "-h", "--help":
		a.printRootUsage()
		return nil
	case "version":
		for _, arg := range rest[1:] {
			if arg == "--check" || arg == "-check" {
				return a.runUpdate(ctx, g, nil)
			}
		}
		if g.jsonOutput {
			info := map[string]string{"version": a.Version}
			if a.Commit != "" && a.Commit != "none" {
				info["commit"] = a.Commit
			}
			if a.BuildDate != "" && a.BuildDate != "unknown" {
				info["buildDate"] = a.BuildDate
			}
			return a.writeJSON(info)
		}
		if a.Commit != "" && a.Commit != "none" {
			_, err := fmt.Fprintf(a.Stdout, "hihuu-cli %s (commit %s, built %s)\n", a.Version, a.Commit, a.BuildDate)
			return err
		}
		_, err := fmt.Fprintf(a.Stdout, "hihuu-cli %s\n", a.Version)
		return err
	case "health":
		return a.runHealth(ctx, g)
	case "doctor":
		return a.runDoctor(ctx, g, rest[1:])
	case "update":
		return a.runUpdate(ctx, g, rest[1:])
	case "config":
		return a.runConfig(g, rest[1:])
	case "auth":
		return a.runAuth(ctx, g, rest[1:])
	case "backup":
		return a.runBackup(ctx, g, rest[1:])
	case "sync":
		return a.runSync(ctx, g, rest[1:])
	case "integrations", "integration":
		return a.runIntegrations(ctx, g, rest[1:])
	case "note", "notes":
		return a.runNote(g, rest[1:])
	case "habit", "habits":
		return a.runHabit(g, rest[1:])
	case "todo", "todos", "task", "tasks":
		return a.runTodo(ctx, g, rest[1:])
	case "cal", "calendar":
		return a.runCalendar(ctx, g, rest[1:])
	case "focus":
		return a.runFocus(ctx, g, rest[1:])
	case "journal", "journals":
		return a.runJournal(g, rest[1:])
	case "today":
		return a.runToday(ctx, g, rest[1:])
	case "search":
		return a.runSearch(g, rest[1:])
	case "review":
		return a.runReview(g, rest[1:])
	case "export":
		return a.runExport(g, rest[1:])
	case "import":
		return a.runImport(g, rest[1:])
	case "completion":
		return a.runCompletion(rest[1:])
	case "tui", "ui":
		return a.runTUI(ctx, g, rest[1:])
	default:
		return fmt.Errorf("unknown command %q (run `hihuu help` for usage)", rest[0])
	}
}

func (a *App) printRootUsage() {
	a.printHelp(helpSpec{
		Command: "hihuu",
		Badge:   a.Version,
		Summary: "CLI & Terminal UI companion for Hihuu.",
		Usage:   "hihuu [global flags] <command> [subcommand] [flags]",
		Groups: []helpGroup{
			{
				Title: "Daily & Productivity",
				Items: []helpItem{
					{"tui", "Launch interactive full-screen Terminal UI (default in TTY, alias: ui)"},
					{"today", "Daily summary of habits, todos, focus, journal, and pinned notes"},
					{"review", "Weekly productivity review across habits, focus, journal, and notes"},
					{"note", "Create, edit, search, pin, archive, and check notes"},
					{"habit", "Track daily habits, check-ins, and streaks"},
					{"focus", "Run Pomodoro/focus timer, log sessions, and view stats"},
					{"journal", "Write and browse daily journal entries and templates"},
					{"todo", "Manage Google Tasks synced with Hihuu"},
					{"cal", "View Google Calendar today & weekly agenda"},
					{"search", "Search across local notes, journals, and habits"},
				},
			},
			{
				Title: "Sync & Data",
				Items: []helpItem{
					{"sync", "Sync local working copy with Hihuu cloud backup"},
					{"backup", "Validate, inspect, diff, pull, push, and manage cloud backups"},
					{"export", "Export local notes and journals to Markdown"},
					{"import", "Import Markdown / Obsidian files into local store"},
					{"integrations", "Toggle and sync optional Google Tasks / Calendar integrations"},
				},
			},
			{
				Title: "Account & System",
				Items: []helpItem{
					{"auth", "Authenticate, update profile, and manage active sessions"},
					{"config", "View or update local CLI configuration"},
					{"health", "Check hihuu-backend and D1 database health"},
					{"doctor", "Run local & cloud diagnostics for hihuu-cli"},
					{"update", "Check for newer hihuu-cli releases on GitHub"},
					{"completion", "Generate shell completion script (bash|zsh|fish)"},
					{"version", "Print CLI version"},
				},
			},
		},
		Flags: []helpItem{
			{"--json", "Output machine-readable JSON"},
		},
		Examples: []string{
			"hihuu",
			"hihuu tui --tab notes",
			"hihuu today",
			`hihuu note add --title "Sprint ideas"`,
			"hihuu sync push",
		},
		FooterHint: `Run "hihuu <command> --help" for more information about a command.`,
	})
}

func (a *App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *App) dataStore() (*store.LocalStore, error) {
	if a.Data != nil {
		return a.Data, nil
	}
	return store.DefaultLocalStore()
}

func (a *App) currentUserID() string {
	if a.Store == nil {
		return ""
	}
	creds, err := a.Store.LoadCredentials()
	if err != nil {
		return ""
	}
	return creds.UserID
}

// readPipedStdin reads piped/redirected stdin content when stdin is not an interactive TTY.
func (a *App) readPipedStdin() (string, bool) {
	r := a.Stdin
	if r == nil {
		r = os.Stdin
	}
	if f, ok := r.(*os.File); ok {
		info, err := f.Stat()
		if err != nil || (info.Mode()&os.ModeCharDevice) != 0 {
			return "", false
		}
	}
	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return "", false
	}
	s := strings.TrimRight(string(data), "\r\n")
	if strings.TrimSpace(s) == "" {
		return "", false
	}
	return s, true
}

func (a *App) openEditor(initial string) (string, error) {
	if a.OpenEditor != nil {
		return a.OpenEditor(initial)
	}
	return defaultOpenEditor(initial)
}

func (a *App) loadConfig(_ globalOpts) (config.Config, error) {
	return a.Store.LoadConfig()
}

func (a *App) apiClient(g globalOpts, requireAuth bool) (*client.Client, config.Config, error) {
	cfg, err := a.loadConfig(g)
	if err != nil {
		return nil, config.Config{}, err
	}
	var token string
	if requireAuth {
		creds, err := a.Store.LoadCredentials()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, cfg, errors.New("not authenticated: run `hihuu auth login` or set HIHUU_TOKEN")
			}
			return nil, cfg, err
		}
		token = creds.SessionToken
	}
	return a.NewClient(cfg.APIURL, token), cfg, nil
}

func (a *App) runHealth(ctx context.Context, g globalOpts) error {
	c, cfg, err := a.apiClient(g, false)
	if err != nil {
		return err
	}
	start := time.Now()
	res, err := c.Health(ctx)
	latency := time.Since(start)
	if err != nil {
		if g.jsonOutput {
			return err
		}
		rows := [][2]string{
			{"Status", uiStyleDanger.Render("unreachable")},
			{"API URL", uiStyleValue.Render(cfg.APIURL)},
			{"Error", uiStyleValue.Render(friendlyNetworkError(cfg.APIURL, err))},
		}
		hints := []string{
			"Check your internet connection and confirm the backend is running",
			"Inspect your config with " + formatCommand("hihuu config show"),
		}
		body := lipgloss.JoinVertical(lipgloss.Left,
			renderKV(rows),
			"",
			renderHintBox("How to fix", hints, uiDanger),
		)
		fmt.Fprintln(a.Stderr, renderCard("Backend Health", renderBadge("OFFLINE", uiDanger), body, uiDanger))
		return ErrAlreadyRendered{Err: err}
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}

	statusBadge := renderBadge("ONLINE", uiSuccess)
	borderColor := uiSuccess
	statusVal := uiStyleSuccess.Render(res.Status)
	if !strings.EqualFold(res.Status, "ok") {
		statusBadge = renderBadge(strings.ToUpper(res.Status), uiWarn)
		borderColor = uiWarn
		statusVal = uiStyleWarn.Render(res.Status)
	}

	rows := [][2]string{
		{"Status", statusVal},
		{"Service", uiStyleValue.Render(res.Service)},
		{"API URL", uiStyleValue.Render(cfg.APIURL)},
		{"Latency", uiStyleValue.Render(fmt.Sprintf("%d ms", latency.Milliseconds()))},
		{"Server Time", uiStyleValue.Render(formatUnix(res.Timestamp))},
	}

	var checks []string
	var hints []string

	// Local auth readiness check (non-blocking).
	if a.Store != nil {
		creds, credErr := a.Store.LoadCredentials()
		if credErr != nil {
			checks = append(checks, renderChecklistItem("!", uiWarn, "Auth", "not logged in"))
			hints = append(hints, "You are not logged in yet — run "+formatCommand("hihuu auth login")+" (or "+formatCommand("hihuu auth login --device")+")")
		} else {
			rel, expired, soon := formatRelativeExpiry(creds.ExpiresAt, a.now())
			label := creds.Email
			if strings.TrimSpace(label) == "" {
				label = "signed in"
			}
			switch {
			case expired:
				checks = append(checks, renderChecklistItem("✗", uiDanger, "Auth", label+" (session expired)"))
				hints = append(hints, "Your session has expired — run "+formatCommand("hihuu auth login")+" to sign in again")
			case soon:
				checks = append(checks, renderChecklistItem("!", uiWarn, "Auth", fmt.Sprintf("%s (expires %s)", label, rel)))
				hints = append(hints, "Your session expires soon — run "+formatCommand("hihuu auth login")+" to refresh it")
			default:
				checks = append(checks, renderChecklistItem("✓", uiSuccess, "Auth", fmt.Sprintf("%s (expires %s)", label, rel)))
			}
		}
	}

	// Local store readiness check (non-blocking).
	if a.Data != nil {
		if !a.Data.Exists() {
			checks = append(checks, renderChecklistItem("·", uiMuted, "Local Store", "not initialized yet"))
			hints = append(hints, "Run "+formatCommand("hihuu sync pull")+" after logging in to download your cloud backup")
		} else if dirty, _, _, derr := a.Data.IsDirty(); derr == nil && dirty {
			checks = append(checks, renderChecklistItem("!", uiWarn, "Local Store", "unsynced local changes"))
			hints = append(hints, "Push your local changes with "+formatCommand("hihuu sync push"))
		} else {
			checks = append(checks, renderChecklistItem("✓", uiSuccess, "Local Store", "ready & clean"))
		}
	}

	sections := []string{renderKV(rows)}
	if len(checks) > 0 {
		sections = append(sections, "", uiStyleSection.Render("Local Readiness"), strings.Join(checks, "\n"))
	}
	if len(hints) > 0 {
		sections = append(sections, "", renderHintBox("Next steps", hints, uiWarn))
	}

	body := lipgloss.JoinVertical(lipgloss.Left, sections...)
	_, err = fmt.Fprintln(a.Stdout, renderCard("Backend Health", statusBadge, body, borderColor))
	return err
}

func (a *App) writeJSON(v any) error {
	enc := json.NewEncoder(a.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func formatUnix(sec int64) string {
	if sec <= 0 {
		return "-"
	}
	return time.Unix(sec, 0).UTC().Format(time.RFC3339)
}
