package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail | skip
	Detail string `json:"detail"`
}

type doctorReport struct {
	Version   string        `json:"version"`
	OS        string        `json:"os"`
	Arch      string        `json:"arch"`
	Checks    []doctorCheck `json:"checks"`
	Hints     []string      `json:"hints,omitempty"`
	HasErrors bool          `json:"hasErrors"`
}

func detectEditorLabel() (string, bool) {
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			bin := strings.Fields(v)[0]
			if _, err := exec.LookPath(bin); err == nil {
				return fmt.Sprintf("%s (from $%s)", v, env), true
			}
			return fmt.Sprintf("%s (from $%s — not found in PATH)", v, env), false
		}
	}
	for _, fallback := range []string{"nvim", "vim", "vi", "nano"} {
		if _, err := exec.LookPath(fallback); err == nil {
			return fmt.Sprintf("%s (auto-detected)", fallback), true
		}
	}
	return "none detected", false
}

func (a *App) runDoctor(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() {
		a.printHelp(helpSpec{
			Command: "hihuu doctor",
			Summary: "Run local and cloud diagnostics for hihuu-cli.",
			Usage:   "hihuu doctor [flags]",
			Flags: []helpItem{
				{"--offline", "Skip network checks (API health, session verification, Google Tasks)"},
			},
			Examples: []string{
				"hihuu doctor",
				"hihuu doctor --offline",
				"hihuu --json doctor",
			},
		})
	}
	var offline bool
	fs.BoolVar(&offline, "offline", false, "Skip network checks")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	rep := doctorReport{
		Version: a.Version,
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
		Checks:  []doctorCheck{},
	}
	add := func(name, status, detail string) {
		rep.Checks = append(rep.Checks, doctorCheck{Name: name, Status: status, Detail: detail})
		if status == "fail" {
			rep.HasErrors = true
		}
	}
	addHint := func(h string) {
		rep.Hints = append(rep.Hints, h)
	}

	// 1. CLI build & environment
	verInfo := fmt.Sprintf("%s (%s/%s)", a.Version, runtime.GOOS, runtime.GOARCH)
	if a.Commit != "" && a.Commit != "none" {
		verInfo += " commit " + a.Commit
	}
	add("CLI", "ok", verInfo)

	// 2. External editor
	edLabel, edOK := detectEditorLabel()
	if edOK {
		add("Editor", "ok", edLabel)
	} else {
		add("Editor", "warn", edLabel)
		addHint("Set $EDITOR (e.g. export EDITOR=nvim) to enable `E` / `:edit!` in the TUI")
	}

	// 3. Config file
	cfg, cfgErr := a.loadConfig(g)
	if cfgErr != nil {
		add("Config", "fail", cfgErr.Error())
	} else {
		cfgPath := ""
		if a.Store != nil && a.Store.Dir != "" {
			cfgPath = filepath.Join(a.Store.Dir, "config.json")
		}
		autoSyncState := "off"
		if cfg.AutoSync {
			autoSyncState = "on"
		}
		add("Config", "ok", fmt.Sprintf("%s (auto-sync: %s)", cfgPath, autoSyncState))
	}

	// 4. Credentials & file permissions
	hasAuth := false
	if a.Store != nil {
		credPath := filepath.Join(a.Store.Dir, "credentials.json")
		creds, err := a.Store.LoadCredentials()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				add("Credentials", "warn", "not logged in")
				addHint("Run " + formatCommand("hihuu auth login") + " to connect your Hihuu account")
			} else {
				add("Credentials", "fail", err.Error())
			}
		} else {
			hasAuth = strings.TrimSpace(creds.SessionToken) != ""
			rel, expired, soon := formatRelativeExpiry(creds.ExpiresAt, a.now())
			label := creds.Email
			if strings.TrimSpace(label) == "" {
				label = "authenticated"
			}
			permWarn := ""
			if runtime.GOOS != "windows" {
				if info, statErr := os.Stat(credPath); statErr == nil && info.Mode().Perm()&0o077 != 0 {
					permWarn = fmt.Sprintf(" [mode %04o — expected 0600]", info.Mode().Perm())
					addHint("Tighten credentials permissions: chmod 600 " + credPath)
				}
			}
			switch {
			case expired:
				add("Credentials", "fail", fmt.Sprintf("%s (expired)%s", label, permWarn))
				addHint("Session expired — run " + formatCommand("hihuu auth login"))
			case soon || permWarn != "":
				add("Credentials", "warn", fmt.Sprintf("%s (expires %s)%s", label, rel, permWarn))
			default:
				add("Credentials", "ok", fmt.Sprintf("%s (expires %s)", label, rel))
			}
		}
	}

	// 5. Local data store
	ds, dsErr := a.dataStore()
	if dsErr != nil {
		add("Local Store", "fail", dsErr.Error())
	} else if !ds.Exists() {
		add("Local Store", "warn", fmt.Sprintf("not initialized (%s)", ds.StorePath()))
		addHint("Run " + formatCommand("hihuu sync pull") + " or create an item to initialize the local store")
	} else {
		p, loadErr := ds.Load()
		if loadErr != nil {
			add("Local Store", "fail", loadErr.Error())
		} else {
			dirty, _, _, _ := ds.IsDirty()
			syncState := "synced"
			status := "ok"
			if dirty {
				syncState = "unsynced local changes"
				status = "warn"
				addHint("Push local changes with " + formatCommand("hihuu sync push"))
			}
			add("Local Store", status, fmt.Sprintf("%d notes, %d habits, %d journals, %d focus (%s)",
				len(p.Notes), len(p.Habits), len(p.Journals), len(p.FocusSessions), syncState))
		}
	}

	// 6. Network checks: Backend Health, Auth Verification, Google Tasks
	if offline {
		add("Backend API", "skip", "skipped (--offline)")
		add("Google Tasks", "skip", "skipped (--offline)")
	} else {
		netCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()

		c, _, clientErr := a.apiClient(g, false)
		if clientErr != nil {
			add("Backend API", "fail", clientErr.Error())
		} else {
			start := time.Now()
			res, hErr := c.Health(netCtx)
			lat := time.Since(start).Milliseconds()
			if hErr != nil {
				add("Backend API", "fail", friendlyNetworkError(cfg.APIURL, hErr))
				addHint("Check your internet connection or try again later")
			} else {
				add("Backend API", "ok", fmt.Sprintf("%s (%s, %dms)", cfg.APIURL, res.Status, lat))
			}
		}

		if !hasAuth {
			add("Google Tasks", "skip", "requires Hihuu login")
		} else {
			tc, tErr := a.tasksClient(netCtx, g)
			if tErr != nil {
				add("Google Tasks", "warn", "not authorized")
				addHint("Authorize Google Tasks with " + formatCommand("hihuu integrations authorize google_tasks"))
			} else if lists, lErr := tc.ListTaskLists(netCtx); lErr != nil {
				add("Google Tasks", "warn", lErr.Error())
			} else {
				add("Google Tasks", "ok", fmt.Sprintf("connected (%d lists)", len(lists)))
			}
		}
	}

	if g.jsonOutput {
		return a.writeJSON(rep)
	}

	var items []string
	warnCount := 0
	for _, chk := range rep.Checks {
		var icon string
		var col lipgloss.TerminalColor
		switch chk.Status {
		case "ok":
			icon, col = "✓", uiSuccess
		case "warn":
			icon, col = "!", uiWarn
			warnCount++
		case "fail":
			icon, col = "✗", uiDanger
		default:
			icon, col = "–", uiMuted
		}
		items = append(items, renderChecklistItem(icon, col, chk.Name, chk.Detail))
	}

	badge := renderBadge("HEALTHY", uiSuccess)
	borderColor := uiSuccess
	if rep.HasErrors {
		badge = renderBadge("ISSUES FOUND", uiDanger)
		borderColor = uiDanger
	} else if warnCount > 0 {
		badge = renderBadge("WARNINGS", uiWarn)
		borderColor = uiWarn
	}

	blocks := []string{strings.Join(items, "\n")}
	if len(rep.Hints) > 0 {
		blocks = append(blocks, "", renderHintBox("Next Steps", rep.Hints, borderColor))
	}

	fmt.Fprintln(a.Stdout, renderCard("Hihuu Doctor", badge, lipgloss.JoinVertical(lipgloss.Left, blocks...), borderColor))
	return nil
}
