package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runNote(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "note",
			Summary: "Create, edit, search, pin, archive, and check local Hihuu notes.",
			Usage:   "hihuu note <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"list", "List notes (alias: ls) [--archived] [--trashed] [--pinned] [--tag] [--query]"},
						{"show <id>", "Show full note details (alias: get)"},
						{"add", "Create a new note (alias: new)"},
						{"edit <id>", "Edit an existing note"},
						{"pin <id>", "Pin a note to the top"},
						{"unpin <id>", "Unpin a note"},
						{"archive <id>", "Archive a note"},
						{"unarchive <id>", "Restore an archived note"},
						{"check <id> <n>", "Toggle checklist item number <n>"},
						{"delete <id>", "Move note to trash, or --permanent to delete (alias: rm)"},
						{"restore [id]", "Restore a trashed note (interactive picker if omitted)"},
					},
				},
			},
			Examples: []string{
				"hihuu note list --pinned",
				`hihuu note add --title "Meeting" --tags work --editor`,
				"hihuu note show <id>",
			},
			FooterHint: `Run "hihuu note <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "list", "ls":
		return a.runNoteList(g, args[1:])
	case "show", "get":
		return a.runNoteShow(g, args[1:])
	case "add", "new":
		return a.runNoteAdd(g, args[1:])
	case "edit":
		return a.runNoteEdit(g, args[1:])
	case "pin":
		return a.runNoteFlagToggle(g, args[1:], "pin", true)
	case "unpin":
		return a.runNoteFlagToggle(g, args[1:], "pin", false)
	case "archive":
		return a.runNoteFlagToggle(g, args[1:], "archive", true)
	case "unarchive":
		return a.runNoteFlagToggle(g, args[1:], "archive", false)
	case "check":
		return a.runNoteCheck(g, args[1:])
	case "delete", "rm":
		return a.runNoteDelete(g, args[1:])
	case "restore":
		return a.runNoteRestore(g, args[1:])
	default:
		return fmt.Errorf("unknown note subcommand %q", args[0])
	}
}

func findNoteIndex(notes []model.Note, query string) (int, error) {
	ids := make([]string, len(notes))
	for i := range notes {
		ids[i] = notes[i].ID
	}
	resolved, err := store.ResolveIDPrefix(ids, query)
	if err != nil {
		return -1, err
	}
	for i := range notes {
		if notes[i].ID == resolved {
			return i, nil
		}
	}
	return -1, fmt.Errorf("note %q not found", query)
}

func (a *App) runNoteList(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("note list", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var archived, trashed, pinned bool
	var tagFilter, query string
	fs.BoolVar(&archived, "archived", false, "Show archived notes")
	fs.BoolVar(&trashed, "trashed", false, "Show trashed notes")
	fs.BoolVar(&pinned, "pinned", false, "Only show pinned notes")
	fs.StringVar(&tagFilter, "tag", "", "Filter by tag")
	fs.StringVar(&query, "query", "", "Filter by title/content substring")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	tagLower := strings.ToLower(strings.TrimSpace(tagFilter))
	qLower := strings.ToLower(strings.TrimSpace(query))

	filtered := make([]model.Note, 0, len(p.Notes))
	for _, n := range p.Notes {
		if bool(n.IsTrashed) != trashed {
			continue
		}
		if !trashed && bool(n.IsArchived) != archived {
			continue
		}
		if pinned && !bool(n.IsPinned) {
			continue
		}
		if tagLower != "" {
			hasTag := false
			for _, t := range n.Tags.Value {
				if strings.EqualFold(t, tagLower) {
					hasTag = true
					break
				}
			}
			if !hasTag {
				continue
			}
		}
		if qLower != "" {
			haystack := strings.ToLower(n.Title + "\n" + n.Content)
			if !strings.Contains(haystack, qLower) {
				continue
			}
		}
		filtered = append(filtered, n)
	}

	slices.SortFunc(filtered, func(x, y model.Note) int {
		if x.IsPinned != y.IsPinned {
			if x.IsPinned {
				return -1
			}
			return 1
		}
		if x.UpdatedAt.After(y.UpdatedAt.Time) {
			return -1
		}
		if x.UpdatedAt.Before(y.UpdatedAt.Time) {
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})

	if g.jsonOutput {
		return a.writeJSON(filtered)
	}
	if len(filtered) == 0 {
		fmt.Fprintln(a.Stdout, "No notes found.")
		return nil
	}

	rows := make([][]string, 0, len(filtered))
	for _, n := range filtered {
		pinMark := ""
		if n.IsPinned {
			pinMark = uiStyleWarn.Render("★")
		}
		titleText := truncate(n.DisplayTitle(), 44)
		titleCell := uiStyleValue.Render(titleText)
		if n.IsPinned {
			titleCell = uiStyleTitle.Render(titleText)
		}
		if len(n.Checklist.Value) > 0 {
			done := 0
			for _, it := range n.Checklist.Value {
				if it.IsDone {
					done++
				}
			}
			clLabel := fmt.Sprintf("[%d/%d]", done, len(n.Checklist.Value))
			if done == len(n.Checklist.Value) {
				titleCell += " " + uiStyleSuccess.Render(clLabel)
			} else {
				titleCell += " " + uiStyleMuted.Render(clLabel)
			}
		}
		updated := "-"
		if !n.UpdatedAt.IsZero() {
			updated = n.UpdatedAt.Local().Format("2006-01-02 15:04")
		}
		rows = append(rows, []string{
			uiStyleMuted.Render(store.ShortID(n.ID)),
			pinMark,
			titleCell,
			formatTagsStyled(n.Tags.Value),
			uiStyleMuted.Render(updated),
		})
	}
	fmt.Fprint(a.Stdout, renderStyledTable([]string{"ID", "PIN", "TITLE", "TAGS", "UPDATED"}, rows))
	return nil
}

func (a *App) runNoteShow(g globalOpts, args []string) error {
	if len(args) > 1 || (len(args) == 0 && !a.isInteractive(g)) {
		return errors.New("usage: hihuu note show <id>")
	}
	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	idQuery := ""
	if len(args) == 1 {
		idQuery = args[0]
	} else {
		idQuery, err = a.pickNoteID(p.Notes, "Select note to show", func(n model.Note) bool { return !bool(n.IsTrashed) })
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findNoteIndex(p.Notes, idQuery)
	if err != nil {
		return err
	}
	n := p.Notes[idx]
	if g.jsonOutput {
		return a.writeJSON(n)
	}

	fmt.Fprintf(a.Stdout, "ID:      %s\n", n.ID)
	fmt.Fprintf(a.Stdout, "Title:   %s\n", n.DisplayTitle())
	if n.Color != "" && n.Color != model.NoteColorNone {
		fmt.Fprintf(a.Stdout, "Color:   %s\n", n.Color)
	}
	if len(n.Tags.Value) > 0 {
		fmt.Fprintf(a.Stdout, "Tags:    %s\n", strings.Join(n.Tags.Value, ", "))
	}
	var flags []string
	if n.IsPinned {
		flags = append(flags, "pinned")
	}
	if n.IsArchived {
		flags = append(flags, "archived")
	}
	if n.IsTrashed {
		flags = append(flags, "trashed")
	}
	if len(flags) > 0 {
		fmt.Fprintf(a.Stdout, "Flags:   %s\n", strings.Join(flags, ", "))
	}
	if !n.UpdatedAt.IsZero() {
		fmt.Fprintf(a.Stdout, "Updated: %s\n", n.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	}
	if strings.TrimSpace(n.Content) != "" {
		fmt.Fprintf(a.Stdout, "\n%s\n", n.Content)
	}
	if len(n.Checklist.Value) > 0 {
		fmt.Fprintln(a.Stdout, "\nChecklist:")
		for i, item := range n.Checklist.Value {
			mark := "[ ]"
			if item.IsDone {
				mark = "[x]"
			}
			fmt.Fprintf(a.Stdout, "  %d. %s %s\n", i+1, mark, item.Text)
		}
	}
	return nil
}

func (a *App) runNoteAdd(g globalOpts, args []string) error {
	posTitle, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("note add", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var title, content, colorStr, tagsCSV, checklistRaw string
	var pinned, useEditor bool
	fs.StringVar(&title, "title", "", "Note title")
	fs.StringVar(&content, "content", "", "Note body text")
	fs.StringVar(&colorStr, "color", string(model.NoteColorNone), "Note color (none|sand|sage|sky|lavender|peach|rose)")
	fs.StringVar(&tagsCSV, "tags", "", "Comma-separated tags")
	fs.StringVar(&checklistRaw, "checklist", "", "Semicolon-separated checklist items")
	fs.BoolVar(&pinned, "pinned", false, "Pin note")
	fs.BoolVar(&useEditor, "editor", false, "Compose note content in $EDITOR")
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

	if strings.TrimSpace(content) == "" && !useEditor {
		if piped, ok := a.readPipedStdin(); ok {
			content = piped
		}
	}

	if useEditor {
		edited, err := a.openEditor(content)
		if err != nil {
			return err
		}
		content = edited
	}

	var checklist []model.NoteChecklistItem
	if strings.TrimSpace(checklistRaw) != "" {
		for _, part := range strings.Split(checklistRaw, ";") {
			txt := strings.TrimSpace(part)
			if txt == "" {
				continue
			}
			cid, err := store.NewID()
			if err != nil {
				return err
			}
			checklist = append(checklist, model.NoteChecklistItem{
				ID:     cid,
				Text:   txt,
				IsDone: false,
			})
		}
	}
	if checklist == nil {
		checklist = []model.NoteChecklistItem{}
	}

	if strings.TrimSpace(title) == "" && strings.TrimSpace(content) == "" && len(checklist) == 0 {
		if a.isInteractive(g) {
			prompted, err := a.promptText("Note title", "Sprint ideas", "", false)
			if err != nil {
				if errors.Is(err, ErrPromptCanceled) {
					return nil
				}
				return err
			}
			title = prompted
		}
		if strings.TrimSpace(title) == "" {
			return errors.New("at least one of --title, --content, --checklist, or --editor is required")
		}
	}

	color := model.NoteColor(strings.TrimSpace(colorStr))
	if !color.IsValid() {
		return fmt.Errorf("invalid note color %q", colorStr)
	}

	id, err := store.NewID()
	if err != nil {
		return err
	}
	now := a.now().UTC()
	note := model.Note{
		ID:        id,
		UserID:    a.currentUserID(),
		Title:     strings.TrimSpace(title),
		Content:   content,
		Checklist: model.JSONString[[]model.NoteChecklistItem]{Value: checklist},
		Tags:      model.JSONString[[]string]{Value: parseCSVTags(tagsCSV)},
		Color:     color,
		IsPinned:  model.IntBool(pinned),
		CreatedAt: model.FlexTime{Time: now},
		UpdatedAt: model.FlexTime{Time: now},
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	p.Notes = append(p.Notes, note)
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")

	if g.jsonOutput {
		return a.writeJSON(note)
	}
	fmt.Fprintf(a.Stdout, "Created note %s (%s)\n", store.ShortID(note.ID), note.DisplayTitle())
	return nil
}

func (a *App) runNoteEdit(g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)

	fs := flag.NewFlagSet("note edit", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var title, content, colorStr, tagsCSV string
	var useEditor bool
	fs.StringVar(&title, "title", "", "New title")
	fs.StringVar(&content, "content", "", "New content")
	fs.StringVar(&colorStr, "color", "", "New color")
	fs.StringVar(&tagsCSV, "tags", "", "Replace tags (comma-separated)")
	fs.BoolVar(&useEditor, "editor", false, "Edit note content in $EDITOR")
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
		return errors.New("usage: hihuu note edit <id> [--title <t>] [--content <c>] [--color <c>] [--tags a,b] [--editor]")
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	if idQuery == "" {
		idQuery, err = a.pickNoteID(p.Notes, "Select note to edit", func(n model.Note) bool { return !bool(n.IsTrashed) })
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		if len(setFlags) == 0 {
			useEditor = true
		}
	}
	idx, err := findNoteIndex(p.Notes, idQuery)
	if err != nil {
		return err
	}

	note := &p.Notes[idx]
	changed := false
	if setFlags["title"] {
		note.Title = strings.TrimSpace(title)
		changed = true
	}
	if setFlags["content"] {
		note.Content = content
		changed = true
	}
	if setFlags["color"] {
		c := model.NoteColor(strings.TrimSpace(colorStr))
		if !c.IsValid() {
			return fmt.Errorf("invalid note color %q", colorStr)
		}
		note.Color = c
		changed = true
	}
	if setFlags["tags"] {
		note.Tags = model.JSONString[[]string]{Value: parseCSVTags(tagsCSV)}
		changed = true
	}
	if useEditor {
		edited, err := a.openEditor(note.Content)
		if err != nil {
			return err
		}
		note.Content = edited
		changed = true
	}
	if !changed {
		return errors.New("no changes specified (use --title, --content, --color, --tags, or --editor)")
	}

	now := a.now().UTC()
	note.UpdatedAt = model.FlexTime{Time: now}
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")

	if g.jsonOutput {
		return a.writeJSON(note)
	}
	fmt.Fprintf(a.Stdout, "Updated note %s (%s)\n", store.ShortID(note.ID), note.DisplayTitle())
	return nil
}

func (a *App) runNoteFlagToggle(g globalOpts, args []string, kind string, value bool) error {
	if len(args) > 1 || (len(args) == 0 && !a.isInteractive(g)) {
		return fmt.Errorf("usage: hihuu note %s <id>", kind)
	}
	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	idQuery := ""
	if len(args) == 1 {
		idQuery = args[0]
	} else {
		verb := kind
		if !value {
			verb = "un" + kind
		}
		idQuery, err = a.pickNoteID(p.Notes, fmt.Sprintf("Select note to %s", verb), func(n model.Note) bool {
			if n.IsTrashed {
				return false
			}
			switch kind {
			case "pin":
				return bool(n.IsPinned) != value && !bool(n.IsArchived)
			case "archive":
				return bool(n.IsArchived) != value
			default:
				return true
			}
		})
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findNoteIndex(p.Notes, idQuery)
	if err != nil {
		return err
	}
	now := a.now().UTC()
	note := &p.Notes[idx]
	switch kind {
	case "pin":
		note.IsPinned = model.IntBool(value)
	case "archive":
		note.IsArchived = model.IntBool(value)
	}
	note.UpdatedAt = model.FlexTime{Time: now}
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")
	if g.jsonOutput {
		return a.writeJSON(note)
	}
	fmt.Fprintf(a.Stdout, "Updated note %s (%s): %s=%t\n", store.ShortID(note.ID), note.DisplayTitle(), kind, value)
	return nil
}

func (a *App) runNoteCheck(g globalOpts, args []string) error {
	if len(args) > 2 || (len(args) < 2 && !a.isInteractive(g)) {
		return errors.New("usage: hihuu note check <id> <item-number>")
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	idQuery := ""
	if len(args) >= 1 {
		idQuery = args[0]
	} else {
		idQuery, err = a.pickNoteID(p.Notes, "Select note with checklist", func(n model.Note) bool {
			return !bool(n.IsTrashed) && len(n.Checklist.Value) > 0
		})
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findNoteIndex(p.Notes, idQuery)
	if err != nil {
		return err
	}
	var itemNum int
	if len(args) == 2 {
		itemNum, err = strconv.Atoi(args[1])
		if err != nil || itemNum < 1 {
			return fmt.Errorf("invalid checklist item number %q (expected 1-based integer)", args[1])
		}
	} else {
		itemNum, err = a.pickChecklistItemNum(p.Notes[idx])
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	note := &p.Notes[idx]
	if itemNum > len(note.Checklist.Value) {
		return fmt.Errorf("note %s only has %d checklist items", store.ShortID(note.ID), len(note.Checklist.Value))
	}

	item := &note.Checklist.Value[itemNum-1]
	item.IsDone = !item.IsDone
	now := a.now().UTC()
	note.UpdatedAt = model.FlexTime{Time: now}
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")
	if g.jsonOutput {
		return a.writeJSON(note)
	}
	mark := "[ ]"
	if item.IsDone {
		mark = "[x]"
	}
	fmt.Fprintf(a.Stdout, "Toggled %s #%d: %s %s\n", store.ShortID(note.ID), itemNum, mark, item.Text)
	return nil
}

func (a *App) runNoteDelete(g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("note delete", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var permanent bool
	fs.BoolVar(&permanent, "permanent", false, "Permanently remove note instead of moving to trash")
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
		return errors.New("usage: hihuu note delete <id> [--permanent]")
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	if idQuery == "" {
		idQuery, err = a.pickNoteID(p.Notes, "Select note to delete", func(n model.Note) bool {
			return permanent || !bool(n.IsTrashed)
		})
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findNoteIndex(p.Notes, idQuery)
	if err != nil {
		return err
	}
	now := a.now().UTC()
	note := p.Notes[idx]

	if permanent {
		p.Notes = append(p.Notes[:idx], p.Notes[idx+1:]...)
	} else {
		p.Notes[idx].IsTrashed = true
		p.Notes[idx].UpdatedAt = model.FlexTime{Time: now}
	}
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")

	if g.jsonOutput {
		return a.writeJSON(map[string]any{"id": note.ID, "deleted": true, "permanent": permanent})
	}
	if permanent {
		fmt.Fprintf(a.Stdout, "Permanently deleted note %s (%s)\n", store.ShortID(note.ID), note.DisplayTitle())
	} else {
		fmt.Fprintf(a.Stdout, "Moved note %s (%s) to trash\n", store.ShortID(note.ID), note.DisplayTitle())
	}
	return nil
}

func (a *App) runNoteRestore(g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("note restore", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	if idQuery == "" {
		if !a.isInteractive(g) {
			return errors.New("usage: hihuu note restore <id>")
		}
		var opts []selectOption
		for _, n := range p.Notes {
			if !bool(n.IsTrashed) {
				continue
			}
			opts = append(opts, selectOption{
				Value:       n.ID,
				Label:       n.DisplayTitle(),
				Description: store.ShortID(n.ID),
			})
		}
		if len(opts) == 0 {
			fmt.Fprintln(a.Stdout, uiStyleMuted.Render("Trash is empty — no trashed notes to restore."))
			return nil
		}
		picked, err := a.promptSelect("Restore trashed note", opts)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		idQuery = picked
	}

	idx, err := findNoteIndex(p.Notes, idQuery)
	if err != nil {
		return err
	}
	if !bool(p.Notes[idx].IsTrashed) {
		fmt.Fprintf(a.Stdout, "Note %s is not in trash.\n", store.ShortID(p.Notes[idx].ID))
		return nil
	}
	now := a.now().UTC()
	p.Notes[idx].IsTrashed = false
	p.Notes[idx].UpdatedAt = model.FlexTime{Time: now}
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(p.Notes[idx])
	}
	fmt.Fprintf(a.Stdout, "Restored note %s (%s).\n", store.ShortID(p.Notes[idx].ID), p.Notes[idx].DisplayTitle())
	return nil
}
