package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"time"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/gcal"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
	"github.com/perdidev/hihuu-cli/internal/tui"
)

func (a *App) hasSessionCredentials() bool {
	if a.Store == nil {
		return false
	}
	creds, err := a.Store.LoadCredentials()
	return err == nil && strings.TrimSpace(creds.SessionToken) != ""
}

func (a *App) runTUIOnboarding(ctx context.Context, g globalOpts, ds *store.LocalStore) (bool, error) {
	choice, err := a.promptSelect("Welcome to Hihuu — how would you like to start?", []selectOption{
		{
			Value:       "browser",
			Label:       "Sign in via browser",
			Description: "Log in with your Hihuu account and sync cloud data",
		},
		{
			Value:       "device",
			Label:       "Sign in with device code",
			Description: "Best for SSH, headless terminals, or phone approval",
		},
		{
			Value:       "offline",
			Label:       "Continue offline (local only)",
			Description: "Start immediately with local storage; you can log in later",
		},
	})
	if err != nil {
		return false, err
	}

	switch choice {
	case "browser":
		if err := a.runAuthLogin(ctx, g, nil); err != nil {
			return false, err
		}
		_ = a.reconcilePostLoginSync(ctx, g, ds)
		return a.hasSessionCredentials(), nil

	case "device":
		if err := a.runAuthLogin(ctx, g, []string{"--device"}); err != nil {
			return false, err
		}
		_ = a.reconcilePostLoginSync(ctx, g, ds)
		return a.hasSessionCredentials(), nil

	case "offline":
		now := a.now().UTC()
		_, _, _ = ds.Save(store.EmptyPayload(now), now)
		return false, nil
	}

	return a.hasSessionCredentials(), nil
}

func flattenTaskItems(items []model.TaskItem) []model.TaskItem {
	out := make([]model.TaskItem, 0, len(items))
	for _, it := range items {
		out = append(out, it)
		if len(it.Subtasks) > 0 {
			out = append(out, flattenTaskItems(it.Subtasks)...)
		}
	}
	return out
}

func (a *App) runTUI(ctx context.Context, g globalOpts, args []string) error {
	if g.jsonOutput {
		return errors.New("--json is not supported with the interactive TUI")
	}

	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() {
		a.printHelp(helpSpec{
			Command: "hihuu tui",
			Summary: "Launch the interactive full-screen Terminal UI (default when running `hihuu` in a TTY).",
			Usage:   "hihuu tui [flags]",
			Flags: []helpItem{
				{"--tab <name>", "Initial tab: today|todos|habits|focus|notes|journal (default: today)"},
				{"--offline", "Skip first-run login prompt and start in local offline mode"},
			},
			Examples: []string{
				"hihuu",
				"hihuu tui --tab todos",
				"hihuu tui --offline",
			},
		})
	}
	var tabStr string
	var offline bool
	fs.StringVar(&tabStr, "tab", "today", "Initial tab (today|todos|habits|focus|notes|journal)")
	fs.BoolVar(&offline, "offline", false, "Skip first-run login prompt and start in local offline mode")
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

	hasAuth := a.hasSessionCredentials()
	if !hasAuth && !offline && !ds.Exists() && a.isInteractive(g) {
		authed, err := a.runTUIOnboarding(ctx, g, ds)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		hasAuth = authed
	}

	for {
		err := a.launchTUISession(ctx, g, ds, initialTab, hasAuth)
		if errors.Is(err, tui.ErrRequestLogin) {
			if loginErr := a.runAuthLogin(ctx, g, nil); loginErr != nil && !errors.Is(loginErr, ErrPromptCanceled) {
				fmt.Fprintln(a.Stderr, FormatError(loginErr))
			} else if a.hasSessionCredentials() {
				if recErr := a.reconcilePostLoginSync(ctx, g, ds); recErr != nil && !errors.Is(recErr, ErrPromptCanceled) {
					fmt.Fprintln(a.Stderr, FormatError(recErr))
				}
			}
			hasAuth = a.hasSessionCredentials()
			continue
		}
		return err
	}
}

func (a *App) launchTUISession(ctx context.Context, g globalOpts, ds *store.LocalStore, initialTab tui.Tab, hasAuth bool) error {
	var listener *client.RealtimeListener
	var onRealtimeSync func(ctx context.Context, eventType string) error
	rtCtx, cancelRT := context.WithCancel(context.Background())
	defer cancelRT()

	if hasAuth {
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
	}

	quietApp := *a
	quietApp.Stdout = io.Discard
	quietApp.Stderr = io.Discard

	onSyncPush := func(syncCtx context.Context) error {
		return quietApp.runSyncPush(syncCtx, g, nil)
	}
	onSyncPull := func(syncCtx context.Context) error {
		return quietApp.runSyncPull(syncCtx, g, nil)
	}

	onLoadTodos := func(todoCtx context.Context) ([]model.TaskItem, string, error) {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return nil, "", err
		}
		lists, err := tc.ListTaskLists(todoCtx)
		if err != nil {
			return nil, "", err
		}
		if len(lists) == 0 {
			return []model.TaskItem{}, "", nil
		}
		listID := lists[0].ID
		items, err := tc.ListTasks(todoCtx, listID, true)
		if err != nil {
			return nil, listID, err
		}
		return flattenTaskItems(items), listID, nil
	}

	onAddTodo := func(todoCtx context.Context, listID, title, notes string) (*model.TaskItem, error) {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(listID) == "" {
			lists, err := tc.ListTaskLists(todoCtx)
			if err != nil {
				return nil, err
			}
			if len(lists) == 0 {
				return nil, errors.New("no Google Tasks list found")
			}
			listID = lists[0].ID
		}
		return tc.CreateTask(todoCtx, model.TaskItem{
			TaskListID: listID,
			Title:      title,
			Notes:      notes,
			Priority:   model.TaskPriorityNone,
			Status:     model.TaskStatusTodo,
		}, "")
	}

	onToggleTodo := func(todoCtx context.Context, listID, taskID string, completed bool) error {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return err
		}
		_, err = tc.SetTaskCompleted(todoCtx, listID, taskID, completed)
		return err
	}

	onLoadTaskLists := func(todoCtx context.Context) ([]model.TaskList, error) {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return nil, err
		}
		return tc.ListTaskLists(todoCtx)
	}

	onLoadTodosForList := func(todoCtx context.Context, listID string) ([]model.TaskItem, error) {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return nil, err
		}
		items, err := tc.ListTasks(todoCtx, listID, true)
		if err != nil {
			return nil, err
		}
		return flattenTaskItems(items), nil
	}

	onUpdateTodo := func(todoCtx context.Context, item model.TaskItem) error {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return err
		}
		_, err = tc.UpdateTask(todoCtx, item)
		return err
	}

	onDeleteTodo := func(todoCtx context.Context, listID, taskID string) error {
		tc, err := a.tasksClient(todoCtx, g)
		if err != nil {
			return err
		}
		return tc.DeleteTask(todoCtx, listID, taskID)
	}

	onLoadCalendarEvents := func(calCtx context.Context) ([]gcal.Event, error) {
		cc, err := a.calendarClient(calCtx, g)
		if err != nil {
			return nil, err
		}
		now := a.now()
		startDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		return cc.ListEvents(calCtx, "primary", startDay, startDay.AddDate(0, 0, 1))
	}

	onFocusComplete := func(mode model.FocusTimerMode, minutes int) {
		_, _ = fmt.Fprint(a.Stderr, "\a")
		sendDesktopNotification("Hihuu Focus Complete", fmt.Sprintf("Completed %dm %s session", minutes, mode))
	}

	autoSync := false
	if cfg, cfgErr := a.loadConfig(g); cfgErr == nil {
		autoSync = cfg.AutoSync
	}

	if err := tui.Run(tui.Options{
		Store:          ds,
		Version:        a.Version,
		UserID:         a.currentUserID(),
		Authenticated:  hasAuth,
		AutoSync:       autoSync,
		InitialTab:     initialTab,
		Now:            a.now,
		Realtime:       listener,
		OnRealtimeSync: onRealtimeSync,
		OnSyncPush:     onSyncPush,
		OnSyncPull:     onSyncPull,
		OnLoadTodos:        onLoadTodos,
		OnLoadTaskLists:    onLoadTaskLists,
		OnLoadTodosForList: onLoadTodosForList,
		OnAddTodo:          onAddTodo,
		OnUpdateTodo:       onUpdateTodo,
		OnToggleTodo:       onToggleTodo,
		OnDeleteTodo:         onDeleteTodo,
		OnLoadCalendarEvents: onLoadCalendarEvents,
		OnFocusComplete:      onFocusComplete,
	}); err != nil {
		if errors.Is(err, tui.ErrRequestLogin) {
			return err
		}
		return fmt.Errorf("run tui: %w", err)
	}

	if hasAuth && autoSync {
		if dirty, _, _, dirtyErr := ds.IsDirty(); dirtyErr == nil && dirty {
			fmt.Fprintln(a.Stderr, uiStyleMuted.Render("Auto-syncing local changes to cloud..."))
			if pushErr := onSyncPush(ctx); pushErr != nil {
				fmt.Fprintf(a.Stderr, "%s %v\n", uiStyleWarn.Render("! Auto-sync skipped:"), pushErr)
			} else {
				fmt.Fprintln(a.Stderr, uiStyleSuccess.Render("✓ Synced local changes to cloud."))
			}
		}
	}
	return nil
}
