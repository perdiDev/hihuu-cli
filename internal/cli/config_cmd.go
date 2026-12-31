package cli

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (a *App) runConfig(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "config",
			Summary: "Manage local hihuu-cli configuration.",
			Usage:   "hihuu config <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"show", "Display current local CLI configuration"},
						{"set", "Update device name, Google Client ID, or auto-sync"},
					},
				},
			},
			Examples: []string{
				"hihuu config show",
				`hihuu config set --device-name "Work Laptop"`,
				"hihuu config set --auto-sync=true",
			},
			FooterHint: `Run "hihuu config <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "show":
		cfg, err := a.loadConfig(g)
		if err != nil {
			return err
		}
		if g.jsonOutput {
			return a.writeJSON(cfg)
		}
		autoSyncVal := uiStyleMuted.Render("disabled")
		if cfg.AutoSync {
			autoSyncVal = uiStyleSuccess.Render("enabled")
		}
		rows := [][2]string{
			{"Config Dir", uiStyleValue.Render(a.Store.Dir)},
			{"API URL", uiStyleValue.Render(cfg.APIURL)},
			{"Google Client ID", uiStyleValue.Render(emptyDash(cfg.GoogleClientID))},
			{"Device Name", uiStyleValue.Render(emptyDash(cfg.DeviceName))},
			{"Auto Sync", autoSyncVal},
		}
		var hints []string
		if strings.TrimSpace(cfg.DeviceName) == "" {
			hints = append(hints, "Set a friendly device label with "+formatCommand("hihuu config set --device-name <name>"))
		}
		hints = append(hints, "Run "+formatCommand("hihuu config set")+" interactively or "+formatCommand("hihuu health")+" to verify connectivity")
		body := lipgloss.JoinVertical(lipgloss.Left, renderKV(rows), "", renderHintBox("Tips", hints, uiAccent))
		_, err = fmt.Fprintln(a.Stdout, renderCard("Configuration", renderBadge("LOCAL", uiPrimary), body, uiPrimary))
		return err

	case "set":
		fs := flag.NewFlagSet("config set", flag.ContinueOnError)
		fs.SetOutput(a.Stderr)
		var googleClientID, deviceName string
		var autoSync bool
		fs.StringVar(&googleClientID, "google-client-id", "", "Google OAuth Web Application Client ID")
		fs.StringVar(&deviceName, "device-name", "", "Device label recorded on CLI sessions")
		fs.BoolVar(&autoSync, "auto-sync", false, "Automatically push TUI edits to cloud (true|false)")
		if err := fs.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		visited := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

		cfg, err := a.Store.LoadConfig()
		if err != nil {
			return err
		}
		changed := false
		if strings.TrimSpace(googleClientID) != "" {
			cfg.GoogleClientID = strings.TrimSpace(googleClientID)
			changed = true
		}
		if strings.TrimSpace(deviceName) != "" {
			cfg.DeviceName = strings.TrimSpace(deviceName)
			changed = true
		}
		if visited["auto-sync"] {
			cfg.AutoSync = autoSync
			changed = true
		}
		if !changed {
			if !a.isInteractive(g) {
				return errors.New("nothing to update: pass --device-name, --google-client-id, or --auto-sync")
			}
			newDevice, err := a.promptText("Device Name", "my-laptop", cfg.DeviceName, false)
			if err != nil {
				if errors.Is(err, ErrPromptCanceled) {
					return nil
				}
				return err
			}
			newClientID, err := a.promptText("Google Client ID (optional, only for --direct-google)", "", cfg.GoogleClientID, false)
			if err != nil {
				if errors.Is(err, ErrPromptCanceled) {
					return nil
				}
				return err
			}
			if newDevice != cfg.DeviceName {
				cfg.DeviceName = newDevice
				changed = true
			}
			newAutoSync, err := a.promptConfirm("Enable automatic cloud sync in TUI?", cfg.AutoSync)
			if err != nil {
				if errors.Is(err, ErrPromptCanceled) {
					return nil
				}
				return err
			}
			if newClientID != cfg.GoogleClientID {
				cfg.GoogleClientID = newClientID
				changed = true
			}
			if newAutoSync != cfg.AutoSync {
				cfg.AutoSync = newAutoSync
				changed = true
			}
			if !changed {
				fmt.Fprintln(a.Stdout, renderCard("Configuration", renderBadge("UNCHANGED", uiMuted), uiStyleMuted.Render("No changes were made."), uiSubtle))
				return nil
			}
		}
		if err := a.Store.SaveConfig(cfg); err != nil {
			return err
		}
		if g.jsonOutput {
			return a.writeJSON(cfg)
		}
		autoSyncVal := uiStyleMuted.Render("disabled")
		if cfg.AutoSync {
			autoSyncVal = uiStyleSuccess.Render("enabled")
		}
		rows := [][2]string{
			{"Config Dir", uiStyleValue.Render(a.Store.Dir)},
			{"API URL", uiStyleValue.Render(cfg.APIURL)},
			{"Google Client ID", uiStyleValue.Render(emptyDash(cfg.GoogleClientID))},
			{"Device Name", uiStyleValue.Render(emptyDash(cfg.DeviceName))},
			{"Auto Sync", autoSyncVal},
		}
		_, err = fmt.Fprintln(a.Stdout, renderCard("Configuration Saved", renderBadge("SAVED", uiSuccess), renderKV(rows), uiSuccess))
		return err

	default:
		return fmt.Errorf("unknown config subcommand %q", args[0])
	}
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
