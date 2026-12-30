package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/tui"
)

func (a *App) runTUI(g globalOpts, args []string) error {
	if g.jsonOutput {
		return errors.New("--json is not supported with the interactive TUI")
	}

	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var tabStr string
	fs.StringVar(&tabStr, "tab", "today", "Initial tab (today|notes|habits|focus|journal)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	initialTab, err := tui.ParseTab(tabStr)
	if err != nil {
		return err
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}

	var listener *client.RealtimeListener
	var onRealtimeSync func(ctx context.Context, eventType string) error
	rtCtx, cancelRT := context.WithCancel(context.Background())
	defer cancelRT()
	if creds, err := a.Store.LoadCredentials(); err == nil && creds.SessionToken != "" {
		if c, _, err := a.apiClient(g, false); err == nil {
			if wsURL, err := c.WebSocketURL(); err == nil && wsURL != "" {
				listener = client.NewRealtimeListener(wsURL, creds.SessionToken)
				go listener.Start(rtCtx)
			}
			onRealtimeSync = func(ctx context.Context, eventType string) error {
				now := a.now().UTC()
				switch eventType {
				case "notes.updated", "journals.updated":
					if _, err := syncNotesAndJournalsPull(ctx, c, ds, now); err != nil {
						return err
					}
					if eventType == "journals.updated" {
						_, err := syncJournalTemplatesPull(ctx, c, ds, now)
						return err
					}
					return nil
				case "journal_templates.updated":
					_, err := syncJournalTemplatesPull(ctx, c, ds, now)
					return err
				case "habits.updated":
					_, err := syncHabitsAndLogsPull(ctx, c, ds, now)
					return err
				case "focus.updated":
					_, err := syncFocusSessionsPull(ctx, c, ds, now)
					return err
				default:
					return nil
				}
			}
		}
	}

	if err := tui.Run(tui.Options{
		Store:          ds,
		Version:        a.Version,
		UserID:         a.currentUserID(),
		InitialTab:     initialTab,
		Now:            a.now,
		Realtime:       listener,
		OnRealtimeSync: onRealtimeSync,
	}); err != nil {
		return fmt.Errorf("run tui: %w", err)
	}
	return nil
}
