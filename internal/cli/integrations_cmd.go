package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"
)

func (a *App) runIntegrations(ctx context.Context, g globalOpts, args []string) error {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		a.printHelp(helpSpec{
			Command: "integrations",
			Summary: "Manage optional Google Tasks & Google Calendar integrations.",
			Usage:   "hihuu integrations <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"list", "Show integration status (default if omitted)"},
						{"authorize <target>", "Grant OAuth scopes (google_tasks|google_calendar|all)"},
						{"enable <target>", "Enable an integration"},
						{"disable <target>", "Disable an integration"},
						{"sync <target>", "Trigger integration sync [--full]"},
					},
				},
			},
			FooterHint: `Run "hihuu integrations <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	sub := "list"
	rest := args
	if len(args) > 0 {
		sub = args[0]
		rest = args[1:]
	}

	switch sub {
	case "list", "status":
		return a.runIntegrationsList(ctx, g)
	case "authorize", "auth", "grant":
		return a.runIntegrationsAuthorize(ctx, g, rest)
	case "enable":
		return a.runIntegrationsToggle(ctx, g, rest, true)
	case "disable":
		return a.runIntegrationsToggle(ctx, g, rest, false)
	case "sync":
		return a.runIntegrationsSync(ctx, g, rest)
	default:
		return fmt.Errorf("unknown integrations subcommand %q (run `hihuu integrations help`)", sub)
	}
}

func validateProviderArg(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("provider is required: google_tasks or google_calendar")
	}
	p := strings.TrimSpace(strings.ToLower(args[0]))
	switch p {
	case "google_tasks", "google_calendar":
		return p, nil
	default:
		return "", fmt.Errorf("unsupported provider %q (use google_tasks or google_calendar)", p)
	}
}

func (a *App) runIntegrationsList(ctx context.Context, g globalOpts) error {
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	items, err := c.ListIntegrations(ctx)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(map[string]any{"integrations": items})
	}
	fmt.Fprintln(a.Stdout, "Optional Integrations:")
	for _, it := range items {
		state := "disabled"
		if it.Enabled {
			state = "enabled"
		}
		lastSynced := "never"
		if it.LastSyncedAt != nil && *it.LastSyncedAt > 0 {
			lastSynced = time.Unix(*it.LastSyncedAt, 0).Local().Format("2006-01-02 15:04")
		}
		line := fmt.Sprintf("  %-16s  %-8s  last sync: %s", it.Provider, state, lastSynced)
		if it.LastError != nil && strings.TrimSpace(*it.LastError) != "" {
			line += fmt.Sprintf("  (error: %s)", *it.LastError)
		}
		fmt.Fprintln(a.Stdout, line)
	}
	return nil
}

func (a *App) runIntegrationsAuthorize(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("provider is required: google_tasks, google_calendar, or all")
	}
	provider := strings.TrimSpace(strings.ToLower(args[0]))
	if provider != "google_tasks" && provider != "google_calendar" && provider != "all" {
		return fmt.Errorf("unsupported provider %q (use google_tasks, google_calendar, or all)", provider)
	}
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	started, err := c.StartCLIScopeUpgrade(ctx, provider)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(started)
	}
	fmt.Fprintf(a.Stdout, "Open this URL to grant %s access:\n  %s\n", provider, started.VerificationURLComplete)
	fmt.Fprintf(a.Stdout, "Code: %s\n", started.UserCode)
	fmt.Fprintln(a.Stdout, "Waiting for approval...")

	interval := time.Duration(started.Interval) * time.Second
	if interval <= 0 {
		interval = 3 * time.Second
	}
	deadline := time.Now().Add(time.Duration(started.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		poll, err := c.PollDeviceAuth(ctx, started.DeviceCode)
		if err != nil {
			return err
		}
		switch poll.Status {
		case "pending":
			continue
		case "approved":
			fmt.Fprintf(a.Stdout, "Permissions granted (%s).\n", strings.Join(poll.GrantedScopes, ", "))
			fmt.Fprintf(a.Stdout, "You can now run: hihuu integrations enable %s\n", provider)
			return nil
		default:
			return fmt.Errorf("authorization request expired; run `hihuu integrations authorize %s` again", provider)
		}
	}
	return fmt.Errorf("authorization timed out")
}

func (a *App) runIntegrationsToggle(ctx context.Context, g globalOpts, args []string, enabled bool) error {
	provider, err := validateProviderArg(args)
	if err != nil {
		return err
	}
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	updated, err := c.SetIntegrationEnabled(ctx, provider, enabled)
	if err != nil {
		if enabled && strings.Contains(err.Error(), "INSUFFICIENT_SCOPE") {
			return fmt.Errorf("%w\nRun `hihuu integrations authorize %s` to grant Google permission first", err, provider)
		}
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(updated)
	}
	if enabled {
		fmt.Fprintf(a.Stdout, "Enabled %s integration.\n", provider)
	} else {
		fmt.Fprintf(a.Stdout, "Disabled %s integration. Existing Hihuu data remains intact.\n", provider)
	}
	return nil
}

func (a *App) runIntegrationsSync(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("integrations sync", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	full := fs.Bool("full", false, "Force a full resync ignoring saved cursors")
	if err := fs.Parse(args); err != nil {
		return err
	}
	provider, err := validateProviderArg(fs.Args())
	if err != nil {
		return err
	}
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	res, err := c.SyncIntegration(ctx, provider, *full)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	if !res.Synced {
		fmt.Fprintf(a.Stdout, "%s not synced (%s). Enable it first with `hihuu integrations enable %s`.\n", provider, res.Reason, provider)
		return nil
	}
	fmt.Fprintf(a.Stdout, "Synced %s: +%d updated, -%d deleted.\n", provider, res.Pulled, res.Deleted)
	return nil
}
