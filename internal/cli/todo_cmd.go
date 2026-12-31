package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/gtasks"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) tasksClient(ctx context.Context, g globalOpts) (*gtasks.Client, error) {
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return nil, err
	}
	tok, err := c.GoogleAccessToken(ctx, model.GoogleTokenRequest{
		Scopes: []string{gtasks.TasksScope},
	})
	if err != nil {
		return nil, fmt.Errorf("fetch Google access token for Tasks: %w", err)
	}
	if strings.TrimSpace(tok.AccessToken) == "" {
		return nil, errors.New("backend returned empty Google access token; run `hihuu auth login`")
	}
	if a.NewTasksClient != nil {
		return a.NewTasksClient(tok.AccessToken), nil
	}
	return gtasks.New(tok.AccessToken, gtasks.WithUserAgent("hihuu-cli/"+a.Version)), nil
}

func resolveTaskListID(ctx context.Context, tc *gtasks.Client, listQuery string) (string, string, error) {
	lists, err := tc.ListTaskLists(ctx)
	if err != nil {
		return "", "", err
	}
	if len(lists) == 0 {
		return "", "", errors.New("no Google Tasks lists found for this account")
	}
	q := strings.TrimSpace(listQuery)
	if q == "" {
		return lists[0].ID, lists[0].Title, nil
	}
	for _, l := range lists {
		if l.ID == q || strings.EqualFold(l.Title, q) {
			return l.ID, l.Title, nil
		}
	}
	return "", "", fmt.Errorf("task list %q not found (run `hihuu todo lists` to see available lists)", q)
}

func resolveTaskID(tasks []model.TaskItem, query string) (model.TaskItem, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return model.TaskItem{}, errors.New("task id is required")
	}
	var flat []model.TaskItem
	for _, t := range tasks {
		flat = append(flat, t)
		flat = append(flat, t.Subtasks...)
	}
	for _, t := range flat {
		if t.ID == q {
			return t, nil
		}
	}
	var matches []model.TaskItem
	for _, t := range flat {
		if strings.HasPrefix(t.ID, q) {
			matches = append(matches, t)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return model.TaskItem{}, fmt.Errorf("ambiguous task id prefix %q (%d matches)", q, len(matches))
	}
	return model.TaskItem{}, fmt.Errorf("task %q not found", q)
}

func (a *App) runTodo(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "todo",
			Summary: "Manage Google Tasks (Todos) synced with Hihuu.",
			Usage:   "hihuu todo <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"lists", "List Google Task lists (alias: tasklists)"},
						{"list-add", "Create a new task list"},
						{"list", "List tasks in a list (alias: ls)"},
						{"show <id>", "Show full details of a task"},
						{"add", "Create a new task"},
						{"edit <id>", "Update a task's title, priority, status, or due date"},
						{"done <id>", "Mark a task as completed (alias: check)"},
						{"undo <id>", "Reopen a completed task (alias: uncheck)"},
						{"delete <id>", "Delete a task (alias: rm, requires --yes)"},
					},
				},
			},
			Examples: []string{
				"hihuu todo list --priority high",
				`hihuu todo add --title "Review PR" --due 2026-12-31`,
				"hihuu todo done <id>",
			},
			FooterHint: `Run "hihuu todo <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "lists", "tasklists":
		return a.runTodoLists(ctx, g)
	case "list-add":
		return a.runTodoListAdd(ctx, g, args[1:])
	case "list", "ls":
		return a.runTodoList(ctx, g, args[1:])
	case "show", "get":
		return a.runTodoShow(ctx, g, args[1:])
	case "add", "new":
		return a.runTodoAdd(ctx, g, args[1:])
	case "edit", "update":
		return a.runTodoEdit(ctx, g, args[1:])
	case "done", "check", "complete":
		return a.runTodoToggle(ctx, g, args[1:], true)
	case "undo", "uncheck", "reopen":
		return a.runTodoToggle(ctx, g, args[1:], false)
	case "delete", "rm":
		return a.runTodoDelete(ctx, g, args[1:])
	default:
		return fmt.Errorf("unknown todo subcommand %q", args[0])
	}
}

func (a *App) runTodoLists(ctx context.Context, g globalOpts) error {
	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	lists, err := tc.ListTaskLists(ctx)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(lists)
	}
	if len(lists) == 0 {
		fmt.Fprintln(a.Stdout, "No task lists found.")
		return nil
	}
	rows := make([][]string, 0, len(lists))
	for _, l := range lists {
		upd := l.Updated
		if upd == "" {
			upd = "-"
		}
		rows = append(rows, []string{
			uiStyleMuted.Render(l.ID),
			uiStyleTitle.Render(l.Title),
			uiStyleMuted.Render(upd),
		})
	}
	fmt.Fprint(a.Stdout, renderStyledTable([]string{"ID", "TITLE", "UPDATED"}, rows))
	return nil
}

func (a *App) runTodoListAdd(ctx context.Context, g globalOpts, args []string) error {
	posTitle, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("todo list-add", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var title string
	fs.StringVar(&title, "title", "", "Task list title")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(title) == "" {
		var parts []string
		if posTitle != "" {
			parts = append(parts, posTitle)
		}
		if fs.NArg() > 0 {
			parts = append(parts, fs.Args()...)
		}
		title = strings.TrimSpace(strings.Join(parts, " "))
	}
	if strings.TrimSpace(title) == "" && a.isInteractive(g) {
		prompted, err := a.promptText("Task list title", "Work", "", false)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		title = prompted
	}
	if strings.TrimSpace(title) == "" {
		return errors.New("--title is required")
	}
	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	created, err := tc.CreateTaskList(ctx, title)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(created)
	}
	fmt.Fprintf(a.Stdout, "Created task list %s (%s)\n", created.Title, created.ID)
	return nil
}

func (a *App) runTodoList(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("todo list", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var listQuery, statusFilter, prioFilter, dueFilter string
	var showAll bool
	fs.StringVar(&listQuery, "list", "", "Task list ID or name (default: first list)")
	fs.BoolVar(&showAll, "all", false, "Include completed tasks")
	fs.StringVar(&statusFilter, "status", "", "Filter by status (todo|doing|blocked|done)")
	fs.StringVar(&prioFilter, "priority", "", "Filter by priority (high|medium|low|none)")
	fs.StringVar(&dueFilter, "due", "", "Filter by due date (YYYY-MM-DD)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	var wantStatus model.TaskStatus
	hasStatus := strings.TrimSpace(statusFilter) != ""
	if hasStatus {
		st, err := model.ParseTaskStatus(statusFilter)
		if err != nil {
			return err
		}
		wantStatus = st
		if st == model.TaskStatusDone {
			showAll = true
		}
	}

	var wantPrio model.TaskPriority
	hasPrio := strings.TrimSpace(prioFilter) != ""
	if hasPrio {
		p, err := model.ParseTaskPriority(prioFilter)
		if err != nil {
			return err
		}
		wantPrio = p
	}

	if strings.TrimSpace(dueFilter) != "" && !model.ValidDateKey(strings.TrimSpace(dueFilter)) {
		return fmt.Errorf("invalid --due date %q (expected YYYY-MM-DD)", dueFilter)
	}

	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	listID, listTitle, err := resolveTaskListID(ctx, tc, listQuery)
	if err != nil {
		return err
	}
	tasks, err := tc.ListTasks(ctx, listID, showAll)
	if err != nil {
		return err
	}

	filtered := make([]model.TaskItem, 0, len(tasks))
	for _, t := range tasks {
		if hasStatus && t.Status != wantStatus {
			continue
		}
		if hasPrio && t.Priority != wantPrio {
			continue
		}
		if dueFilter != "" && t.Due != strings.TrimSpace(dueFilter) {
			continue
		}
		filtered = append(filtered, t)
	}

	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"listId":    listID,
			"listTitle": listTitle,
			"tasks":     filtered,
		})
	}

	if len(filtered) == 0 {
		fmt.Fprintf(a.Stdout, "No todos found in %q.\n", listTitle)
		return nil
	}

	fmt.Fprintf(a.Stdout, "%s %s\n", uiStyleBrand.Render("TODOS"), uiStyleTitle.Render(listTitle))
	for _, t := range filtered {
		a.printTaskRow(t, "")
		for _, sub := range t.Subtasks {
			a.printTaskRow(sub, "  └ ")
		}
	}
	return nil
}

func (a *App) printTaskRow(t model.TaskItem, prefix string) {
	mark := uiStyleMuted.Render("[ ]")
	if t.IsCompleted {
		mark = uiStyleSuccess.Render("[x]")
	} else if t.Status == model.TaskStatusInProgress {
		mark = uiStyleCmd.Render("[~]")
	} else if t.Status == model.TaskStatusBlocked {
		mark = uiStyleDanger.Render("[!]")
	}
	var tags []string
	if t.Priority != model.TaskPriorityNone {
		pTag := strings.Trim(t.Priority.Tag(), "[]")
		switch t.Priority {
		case model.TaskPriorityHigh:
			tags = append(tags, uiStyleDanger.Render(pTag))
		case model.TaskPriorityMedium:
			tags = append(tags, uiStyleWarn.Render(pTag))
		default:
			tags = append(tags, uiStyleCmd.Render(pTag))
		}
	}
	if t.IsStarred {
		tags = append(tags, uiStyleWarn.Render("★"))
	}
	if t.Due != "" {
		todayKey := store.DateKey(a.now())
		tags = append(tags, formatDueStyled(t.Due, t.DueTime, todayKey, t.IsCompleted))
	}
	meta := ""
	if len(tags) > 0 {
		meta = "  " + uiStyleMuted.Render("[") + strings.Join(tags, uiStyleMuted.Render(" · ")) + uiStyleMuted.Render("]")
	}
	titleStyled := uiStyleValue.Render(t.Title)
	if t.IsCompleted {
		titleStyled = lipgloss.NewStyle().Foreground(uiMuted).Strikethrough(true).Render(t.Title)
	}
	fmt.Fprintf(a.Stdout, "%s%s %s  %s%s\n", uiStyleMuted.Render(prefix), mark, uiStyleMuted.Render(t.ID), titleStyled, meta)
}

func splitLeadingID(args []string) (id string, rest []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}

func (a *App) runTodoShow(ctx context.Context, g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("todo show", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var listQuery string
	fs.StringVar(&listQuery, "list", "", "Task list ID or name")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return errors.New("usage: hihuu todo show <id> [--list <id|name>]")
	}

	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	listID, listTitle, err := resolveTaskListID(ctx, tc, listQuery)
	if err != nil {
		return err
	}
	tasks, err := tc.ListTasks(ctx, listID, true)
	if err != nil {
		return err
	}
	var t model.TaskItem
	if idQuery == "" {
		t, err = a.pickTask(tasks, "Select todo to show", nil)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	} else {
		t, err = resolveTaskID(tasks, idQuery)
	}
	if err != nil {
		return err
	}

	if g.jsonOutput {
		return a.writeJSON(t)
	}

	fmt.Fprintf(a.Stdout, "ID:       %s\n", t.ID)
	fmt.Fprintf(a.Stdout, "List:     %s (%s)\n", listTitle, listID)
	fmt.Fprintf(a.Stdout, "Title:    %s\n", t.Title)
	fmt.Fprintf(a.Stdout, "Status:   %s\n", t.Status)
	fmt.Fprintf(a.Stdout, "Priority: %s\n", t.Priority)
	if t.Due != "" {
		due := t.Due
		if t.DueTime != "" {
			due += " " + t.DueTime
		}
		fmt.Fprintf(a.Stdout, "Due:      %s\n", due)
	}
	if t.IsStarred {
		fmt.Fprintf(a.Stdout, "Starred:  true\n")
	}
	if t.RecurrenceRaw != "" {
		fmt.Fprintf(a.Stdout, "Repeat:   %s\n", t.RecurrenceRaw)
	}
	if t.Notes != "" {
		fmt.Fprintf(a.Stdout, "Notes:\n%s\n", t.Notes)
	}
	if len(t.Subtasks) > 0 {
		fmt.Fprintln(a.Stdout, "Subtasks:")
		for _, sub := range t.Subtasks {
			a.printTaskRow(sub, "  ")
		}
	}
	return nil
}

func (a *App) runTodoAdd(ctx context.Context, g globalOpts, args []string) error {
	posTitle, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("todo add", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var listQuery, title, notes, prioStr, statusStr, due, dueTime, parentID string
	var starred bool
	fs.StringVar(&listQuery, "list", "", "Task list ID or name (default: first list)")
	fs.StringVar(&title, "title", "", "Task title")
	fs.StringVar(&notes, "notes", "", "Task notes")
	fs.StringVar(&prioStr, "priority", "none", "Priority (none|low|medium|high)")
	fs.StringVar(&statusStr, "status", "todo", "Status (todo|doing|blocked)")
	fs.StringVar(&due, "due", "", "Due date (YYYY-MM-DD)")
	fs.StringVar(&dueTime, "time", "", "Due time (HH:MM, requires --due)")
	fs.BoolVar(&starred, "starred", false, "Mark task as starred")
	fs.StringVar(&parentID, "parent", "", "Parent task ID (creates a subtask)")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(title) == "" {
		var parts []string
		if posTitle != "" {
			parts = append(parts, posTitle)
		}
		if fs.NArg() > 0 {
			parts = append(parts, fs.Args()...)
		}
		title = strings.TrimSpace(strings.Join(parts, " "))
	}
	if strings.TrimSpace(title) == "" && a.isInteractive(g) {
		prompted, err := a.promptText("Todo title", "Review PR", "", false)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		title = prompted
	}
	if strings.TrimSpace(title) == "" {
		return errors.New("--title is required")
	}
	prio, err := model.ParseTaskPriority(prioStr)
	if err != nil {
		return err
	}
	status, err := model.ParseTaskStatus(statusStr)
	if err != nil {
		return err
	}
	if strings.TrimSpace(due) != "" && !model.ValidDateKey(strings.TrimSpace(due)) {
		return fmt.Errorf("invalid --due date %q (expected YYYY-MM-DD)", due)
	}
	normTime, err := model.NormalizeTaskTime(dueTime)
	if err != nil {
		return err
	}
	if normTime != "" && strings.TrimSpace(due) == "" {
		return errors.New("--time requires --due")
	}

	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	listID, _, err := resolveTaskListID(ctx, tc, listQuery)
	if err != nil {
		return err
	}

	created, err := tc.CreateTask(ctx, model.TaskItem{
		TaskListID:          listID,
		Title:               strings.TrimSpace(title),
		Notes:               notes,
		Priority:            prio,
		Status:              status,
		IsCompleted:         status == model.TaskStatusDone,
		Due:                 strings.TrimSpace(due),
		DueTime:             normTime,
		IsStarred:           starred,
		RemindBeforeMinutes: 60,
	}, parentID)
	if err != nil {
		return err
	}

	if g.jsonOutput {
		return a.writeJSON(created)
	}
	fmt.Fprintf(a.Stdout, "Created todo %s: %s\n", created.ID, created.Title)
	return nil
}

func (a *App) runTodoEdit(ctx context.Context, g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("todo edit", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var listQuery, title, notes, prioStr, statusStr, due, dueTime string
	var clearDue, clearTime, starred, unstar bool
	fs.StringVar(&listQuery, "list", "", "Task list ID or name")
	fs.StringVar(&title, "title", "", "New task title")
	fs.StringVar(&notes, "notes", "", "New task notes")
	fs.StringVar(&prioStr, "priority", "", "New priority (none|low|medium|high)")
	fs.StringVar(&statusStr, "status", "", "New status (todo|doing|blocked|done)")
	fs.StringVar(&due, "due", "", "New due date (YYYY-MM-DD)")
	fs.BoolVar(&clearDue, "clear-due", false, "Clear due date and time")
	fs.StringVar(&dueTime, "time", "", "New due time (HH:MM)")
	fs.BoolVar(&clearTime, "clear-time", false, "Clear due time")
	fs.BoolVar(&starred, "starred", false, "Star this task")
	fs.BoolVar(&unstar, "unstar", false, "Unstar this task")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return errors.New("usage: hihuu todo edit <id> [flags]")
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	listID, _, err := resolveTaskListID(ctx, tc, listQuery)
	if err != nil {
		return err
	}
	tasks, err := tc.ListTasks(ctx, listID, true)
	if err != nil {
		return err
	}
	var cur model.TaskItem
	if idQuery == "" {
		cur, err = a.pickTask(tasks, "Select todo to edit", nil)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	} else {
		cur, err = resolveTaskID(tasks, idQuery)
	}
	if err != nil {
		return err
	}

	if visited["title"] {
		if strings.TrimSpace(title) == "" {
			return errors.New("--title cannot be empty")
		}
		cur.Title = strings.TrimSpace(title)
	}
	if visited["notes"] {
		cur.Notes = notes
	}
	if visited["priority"] {
		p, err := model.ParseTaskPriority(prioStr)
		if err != nil {
			return err
		}
		cur.Priority = p
	}
	if visited["status"] {
		st, err := model.ParseTaskStatus(statusStr)
		if err != nil {
			return err
		}
		cur.Status = st
		cur.IsCompleted = st == model.TaskStatusDone
		if !cur.IsCompleted {
			cur.CompletedAt = ""
		}
	}
	if clearDue {
		cur.Due = ""
		cur.DueTime = ""
	} else if visited["due"] {
		if !model.ValidDateKey(strings.TrimSpace(due)) {
			return fmt.Errorf("invalid --due date %q (expected YYYY-MM-DD)", due)
		}
		cur.Due = strings.TrimSpace(due)
	}
	if clearTime {
		cur.DueTime = ""
	} else if visited["time"] {
		nt, err := model.NormalizeTaskTime(dueTime)
		if err != nil {
			return err
		}
		if nt != "" && cur.Due == "" {
			return errors.New("--time requires a due date (pass --due YYYY-MM-DD)")
		}
		cur.DueTime = nt
	}
	if starred {
		cur.IsStarred = true
	} else if unstar {
		cur.IsStarred = false
	}

	updated, err := tc.UpdateTask(ctx, cur)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(updated)
	}
	fmt.Fprintf(a.Stdout, "Updated todo %s: %s\n", updated.ID, updated.Title)
	return nil
}

func (a *App) runTodoToggle(ctx context.Context, g globalOpts, args []string, completed bool) error {
	verb := "done"
	if !completed {
		verb = "undo"
	}
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("todo "+verb, flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var listQuery string
	fs.StringVar(&listQuery, "list", "", "Task list ID or name")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return fmt.Errorf("usage: hihuu todo %s <id> [--list <id|name>]", verb)
	}

	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	listID, _, err := resolveTaskListID(ctx, tc, listQuery)
	if err != nil {
		return err
	}
	tasks, err := tc.ListTasks(ctx, listID, true)
	if err != nil {
		return err
	}
	var t model.TaskItem
	if idQuery == "" {
		title := "Select todo to mark done"
		if !completed {
			title = "Select completed todo to reopen"
		}
		t, err = a.pickTask(tasks, title, func(item model.TaskItem) bool {
			return item.IsCompleted != completed
		})
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	} else {
		t, err = resolveTaskID(tasks, idQuery)
	}
	if err != nil {
		return err
	}

	updated, err := tc.SetTaskCompleted(ctx, listID, t.ID, completed)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(updated)
	}
	if completed {
		fmt.Fprintf(a.Stdout, "Completed todo %s: %s\n", updated.ID, updated.Title)
	} else {
		fmt.Fprintf(a.Stdout, "Reopened todo %s: %s\n", updated.ID, updated.Title)
	}
	return nil
}

func (a *App) runTodoDelete(ctx context.Context, g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("todo delete", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var listQuery string
	var yes bool
	fs.StringVar(&listQuery, "list", "", "Task list ID or name")
	fs.BoolVar(&yes, "yes", false, "Confirm deletion")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return errors.New("usage: hihuu todo delete <id> [--list <id|name>] --yes")
	}
	if !yes && !a.isInteractive(g) {
		return errors.New("pass --yes to confirm deleting this todo from Google Tasks")
	}

	tc, err := a.tasksClient(ctx, g)
	if err != nil {
		return err
	}
	listID, _, err := resolveTaskListID(ctx, tc, listQuery)
	if err != nil {
		return err
	}
	tasks, err := tc.ListTasks(ctx, listID, true)
	if err != nil {
		return err
	}
	var t model.TaskItem
	if idQuery == "" {
		t, err = a.pickTask(tasks, "Select todo to delete", nil)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	} else {
		t, err = resolveTaskID(tasks, idQuery)
		if err != nil {
			return err
		}
	}
	if !yes {
		ok, err := a.promptConfirm(fmt.Sprintf("Delete todo %q from Google Tasks?", t.Title), false)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		if !ok {
			return nil
		}
	}

	if err := tc.DeleteTask(ctx, listID, t.ID); err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(map[string]any{"deleted": true, "id": t.ID, "listId": listID})
	}
	fmt.Fprintf(a.Stdout, "Deleted todo %s: %s\n", t.ID, t.Title)
	return nil
}
