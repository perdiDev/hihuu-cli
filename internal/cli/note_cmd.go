package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runNote(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(a.Stderr, `Manage local Hihuu notes.

Usage:
  hihuu note list [--archived] [--trashed] [--pinned] [--tag <tag>] [--query <text>]
  hihuu note show <id>
  hihuu note add [--title <t>] [--content <c>] [--color <c>] [--tags a,b] [--checklist "a;b"] [--pinned] [--editor]
  hihuu note edit <id> [--title <t>] [--content <c>] [--color <c>] [--tags a,b] [--editor]
  hihuu note pin <id>
  hihuu note unpin <id>
  hihuu note archive <id>
  hihuu note unarchive <id>
  hihuu note check <id> <item-number>
  hihuu note delete <id> [--permanent]
`)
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

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tPIN\tTITLE\tTAGS\tUPDATED")
	for _, n := range filtered {
		pinMark := ""
		if n.IsPinned {
			pinMark = "*"
		}
		updated := "-"
		if !n.UpdatedAt.IsZero() {
			updated = n.UpdatedAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			store.ShortID(n.ID), pinMark, truncate(n.DisplayTitle(), 48), strings.Join(n.Tags.Value, ","), updated)
	}
	return tw.Flush()
}

func (a *App) runNoteShow(g globalOpts, args []string) error {
	if len(args) != 1 {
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
	idx, err := findNoteIndex(p.Notes, args[0])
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
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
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
		return errors.New("at least one of --title, --content, --checklist, or --editor is required")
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
	if len(args) == 0 {
		return errors.New("usage: hihuu note edit <id> [--title <t>] [--content <c>] [--color <c>] [--tags a,b] [--editor]")
	}
	idQuery := args[0]

	fs := flag.NewFlagSet("note edit", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var title, content, colorStr, tagsCSV string
	var useEditor bool
	fs.StringVar(&title, "title", "", "New title")
	fs.StringVar(&content, "content", "", "New content")
	fs.StringVar(&colorStr, "color", "", "New color")
	fs.StringVar(&tagsCSV, "tags", "", "Replace tags (comma-separated)")
	fs.BoolVar(&useEditor, "editor", false, "Edit note content in $EDITOR")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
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
	if len(args) != 1 {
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
	idx, err := findNoteIndex(p.Notes, args[0])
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
	if len(args) != 2 {
		return errors.New("usage: hihuu note check <id> <item-number>")
	}
	itemNum, err := strconv.Atoi(args[1])
	if err != nil || itemNum < 1 {
		return fmt.Errorf("invalid checklist item number %q (expected 1-based integer)", args[1])
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	idx, err := findNoteIndex(p.Notes, args[0])
	if err != nil {
		return err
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
	if len(args) == 0 {
		return errors.New("usage: hihuu note delete <id> [--permanent]")
	}
	idQuery := args[0]
	fs := flag.NewFlagSet("note delete", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var permanent bool
	fs.BoolVar(&permanent, "permanent", false, "Permanently remove note instead of moving to trash")
	if err := fs.Parse(args[1:]); err != nil {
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
