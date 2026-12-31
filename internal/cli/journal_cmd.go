package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runJournal(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(a.Stderr, `Write and browse local Hihuu journal entries and templates.

Usage:
  hihuu journal list [--limit 20] [--mood <mood>] [--tag <tag>] [--trashed]
  hihuu journal show <id-or-YYYY-MM-DD>
  hihuu journal today [--title <t>] [--content <c>] [--mood <mood>] [--tags a,b] [--template <id-or-name>] [--editor]
  hihuu journal add [--date YYYY-MM-DD] [--title <t>] [--content <c>] [--mood <mood>] [--tags a,b] [--template <id-or-name>] [--color <c>] [--editor]
  hihuu journal delete <id> [--permanent]
  hihuu journal templates
`)
		return nil
	}

	switch args[0] {
	case "list", "ls":
		return a.runJournalList(g, args[1:])
	case "show", "get":
		return a.runJournalShow(g, args[1:])
	case "today":
		return a.runJournalToday(g, args[1:])
	case "add", "new":
		return a.runJournalAdd(g, args[1:])
	case "delete", "rm":
		return a.runJournalDelete(g, args[1:])
	case "templates":
		return a.runJournalTemplates(g)
	default:
		return fmt.Errorf("unknown journal subcommand %q", args[0])
	}
}

func findJournalIndex(entries []model.JournalEntry, query string) (int, error) {
	ids := make([]string, len(entries))
	for i := range entries {
		ids[i] = entries[i].ID
	}
	resolved, err := store.ResolveIDPrefix(ids, query)
	if err != nil {
		return -1, err
	}
	for i := range entries {
		if entries[i].ID == resolved {
			return i, nil
		}
	}
	return -1, fmt.Errorf("journal entry %q not found", query)
}

func findJournalTemplate(templates []model.JournalTemplate, query string) (*model.JournalTemplate, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	// Exact name match first (case-insensitive).
	for i := range templates {
		if strings.EqualFold(templates[i].Name, q) {
			return &templates[i], nil
		}
	}
	ids := make([]string, len(templates))
	for i := range templates {
		ids[i] = templates[i].ID
	}
	resolved, err := store.ResolveIDPrefix(ids, q)
	if err != nil {
		return nil, fmt.Errorf("journal template %q not found", q)
	}
	for i := range templates {
		if templates[i].ID == resolved {
			return &templates[i], nil
		}
	}
	return nil, fmt.Errorf("journal template %q not found", q)
}

func (a *App) runJournalList(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("journal list", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var limit int
	var moodFilter, tagFilter string
	var trashed bool
	fs.IntVar(&limit, "limit", 20, "Maximum entries to display")
	fs.StringVar(&moodFilter, "mood", "", "Filter by mood (none|great|good|neutral|low|stressed)")
	fs.StringVar(&tagFilter, "tag", "", "Filter by tag")
	fs.BoolVar(&trashed, "trashed", false, "Show trashed journal entries")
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
	filtered := make([]model.JournalEntry, 0, len(p.Journals))
	for _, j := range p.Journals {
		if bool(j.IsTrashed) != trashed {
			continue
		}
		if moodFilter != "" && !strings.EqualFold(string(j.Mood), moodFilter) {
			continue
		}
		if tagLower != "" {
			ok := false
			for _, t := range j.Tags.Value {
				if strings.EqualFold(t, tagLower) {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		filtered = append(filtered, j)
	}

	slices.SortFunc(filtered, func(x, y model.JournalEntry) int {
		if c := strings.Compare(y.DateKey, x.DateKey); c != 0 {
			return c
		}
		if x.UpdatedAt.After(y.UpdatedAt.Time) {
			return -1
		}
		if x.UpdatedAt.Before(y.UpdatedAt.Time) {
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[:limit]
	}

	if g.jsonOutput {
		return a.writeJSON(filtered)
	}
	if len(filtered) == 0 {
		fmt.Fprintln(a.Stdout, "No journal entries found.")
		return nil
	}

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tDATE\tMOOD\tTITLE\tTAGS")
	for _, j := range filtered {
		title := strings.TrimSpace(j.Title)
		if title == "" {
			title = truncate(j.Content, 42)
		}
		if title == "" {
			title = "(untitled)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			store.ShortID(j.ID), j.DateKey, j.Mood, truncate(title, 42), strings.Join(j.Tags.Value, ","))
	}
	return tw.Flush()
}

func (a *App) printJournalEntry(j model.JournalEntry) {
	fmt.Fprintf(a.Stdout, "ID:       %s\n", j.ID)
	fmt.Fprintf(a.Stdout, "Date:     %s\n", j.DateKey)
	if j.Title != "" {
		fmt.Fprintf(a.Stdout, "Title:    %s\n", j.Title)
	}
	if j.Mood != "" && j.Mood != model.JournalMoodNone {
		fmt.Fprintf(a.Stdout, "Mood:     %s\n", j.Mood)
	}
	if j.TemplateName != "" {
		fmt.Fprintf(a.Stdout, "Template: %s\n", j.TemplateName)
	}
	if len(j.Tags.Value) > 0 {
		fmt.Fprintf(a.Stdout, "Tags:     %s\n", strings.Join(j.Tags.Value, ", "))
	}
	if strings.TrimSpace(j.Content) != "" {
		fmt.Fprintf(a.Stdout, "\n%s\n", j.Content)
	}
	if len(j.Sections.Value) > 0 {
		fmt.Fprintln(a.Stdout, "\nSections:")
		for _, s := range j.Sections.Value {
			fmt.Fprintf(a.Stdout, "  ## %s\n", s.Title)
			if strings.TrimSpace(s.Answer) != "" {
				fmt.Fprintf(a.Stdout, "  %s\n", s.Answer)
			}
		}
	}
}

func (a *App) runJournalShow(g globalOpts, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: hihuu journal show <id-or-YYYY-MM-DD>")
	}
	q := strings.TrimSpace(args[0])

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	if model.ValidDateKey(q) {
		var matches []model.JournalEntry
		for _, j := range p.Journals {
			if !j.IsTrashed && j.DateKey == q {
				matches = append(matches, j)
			}
		}
		if len(matches) == 0 {
			return fmt.Errorf("no journal entry found for date %s", q)
		}
		if g.jsonOutput {
			if len(matches) == 1 {
				return a.writeJSON(matches[0])
			}
			return a.writeJSON(matches)
		}
		for i, j := range matches {
			if i > 0 {
				fmt.Fprintln(a.Stdout, "\n---")
			}
			a.printJournalEntry(j)
		}
		return nil
	}

	idx, err := findJournalIndex(p.Journals, q)
	if err != nil {
		return err
	}
	j := p.Journals[idx]
	if g.jsonOutput {
		return a.writeJSON(j)
	}
	a.printJournalEntry(j)
	return nil
}

func (a *App) runJournalToday(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("journal today", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var title, content, moodStr, tagsCSV, tmplQuery string
	var useEditor bool
	fs.StringVar(&title, "title", "", "Entry title")
	fs.StringVar(&content, "content", "", "Entry content")
	fs.StringVar(&moodStr, "mood", "", "Mood (none|great|good|neutral|low|stressed)")
	fs.StringVar(&tagsCSV, "tags", "", "Comma-separated tags")
	fs.StringVar(&tmplQuery, "template", "", "Template name or ID (when creating)")
	fs.BoolVar(&useEditor, "editor", false, "Compose or edit entry in $EDITOR")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })
	hasEdits := setFlags["title"] || setFlags["content"] || setFlags["mood"] || setFlags["tags"] || setFlags["template"] || useEditor

	now := a.now()
	todayKey := store.DateKey(now)

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	existingIdx := -1
	for i := range p.Journals {
		if !p.Journals[i].IsTrashed && p.Journals[i].DateKey == todayKey {
			existingIdx = i
			break
		}
	}

	if !hasEdits {
		if existingIdx < 0 {
			if g.jsonOutput {
				return a.writeJSON(map[string]any{"dateKey": todayKey, "exists": false})
			}
			fmt.Fprintf(a.Stdout, "No journal entry for %s yet. Create one with `hihuu journal today --content \"...\"` or `--editor`.\n", todayKey)
			return nil
		}
		if g.jsonOutput {
			return a.writeJSON(p.Journals[existingIdx])
		}
		a.printJournalEntry(p.Journals[existingIdx])
		return nil
	}

	nowUTC := now.UTC()
	if existingIdx >= 0 {
		entry := &p.Journals[existingIdx]
		if setFlags["title"] {
			entry.Title = strings.TrimSpace(title)
		}
		if setFlags["content"] {
			entry.Content = content
		}
		if setFlags["mood"] {
			m := model.JournalMood(strings.TrimSpace(moodStr))
			if !m.IsValid() {
				return fmt.Errorf("invalid mood %q", moodStr)
			}
			entry.Mood = m
		}
		if setFlags["tags"] {
			entry.Tags = model.JSONString[[]string]{Value: parseCSVTags(tagsCSV)}
		}
		if useEditor {
			edited, err := a.openEditor(entry.Content)
			if err != nil {
				return err
			}
			entry.Content = edited
		}
		entry.UpdatedAt = model.FlexTime{Time: nowUTC}
		if _, _, err := ds.Save(p, nowUTC); err != nil {
			return err
		}
		a.autoPushNative(g, p, "notes_journals")
		if g.jsonOutput {
			return a.writeJSON(entry)
		}
		fmt.Fprintf(a.Stdout, "Updated today's journal entry %s (%s)\n", store.ShortID(entry.ID), todayKey)
		return nil
	}

	// Create new entry for today.
	addArgs := []string{"--date", todayKey}
	if setFlags["title"] {
		addArgs = append(addArgs, "--title", title)
	}
	if setFlags["content"] {
		addArgs = append(addArgs, "--content", content)
	}
	if setFlags["mood"] {
		addArgs = append(addArgs, "--mood", moodStr)
	}
	if setFlags["tags"] {
		addArgs = append(addArgs, "--tags", tagsCSV)
	}
	if setFlags["template"] {
		addArgs = append(addArgs, "--template", tmplQuery)
	}
	if useEditor {
		addArgs = append(addArgs, "--editor")
	}
	return a.runJournalAdd(g, addArgs)
}

func (a *App) runJournalAdd(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("journal add", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var dateKey, title, content, moodStr, tagsCSV, tmplQuery, colorStr string
	var useEditor bool
	fs.StringVar(&dateKey, "date", "", "Entry date (YYYY-MM-DD, default today)")
	fs.StringVar(&title, "title", "", "Entry title")
	fs.StringVar(&content, "content", "", "Entry content")
	fs.StringVar(&moodStr, "mood", string(model.JournalMoodNone), "Mood (none|great|good|neutral|low|stressed)")
	fs.StringVar(&tagsCSV, "tags", "", "Comma-separated tags")
	fs.StringVar(&tmplQuery, "template", "", "Template name or ID")
	fs.StringVar(&colorStr, "color", string(model.NoteColorNone), "Card color")
	fs.BoolVar(&useEditor, "editor", false, "Compose content in $EDITOR")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	now := a.now()
	if strings.TrimSpace(dateKey) == "" {
		dateKey = store.DateKey(now)
	} else if !model.ValidDateKey(dateKey) {
		return fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", dateKey)
	}

	mood := model.JournalMood(strings.TrimSpace(moodStr))
	if !mood.IsValid() {
		return fmt.Errorf("invalid mood %q", moodStr)
	}
	color := model.NoteColor(strings.TrimSpace(colorStr))
	if !color.IsValid() {
		return fmt.Errorf("invalid color %q", colorStr)
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	var tmplID *string
	var tmplName string
	sections := []model.JournalSectionAnswer{}
	tags := parseCSVTags(tagsCSV)

	if strings.TrimSpace(tmplQuery) != "" {
		tmpl, err := findJournalTemplate(p.JournalTemplates, tmplQuery)
		if err != nil {
			return err
		}
		idCopy := tmpl.ID
		tmplID = &idCopy
		tmplName = tmpl.Name
		for _, sec := range tmpl.Sections.Value {
			sections = append(sections, model.JournalSectionAnswer{
				ID:    sec.ID,
				Title: sec.Title,
				Hint:  sec.Hint,
			})
		}
		if len(tags) == 0 && len(tmpl.DefaultTags.Value) > 0 {
			tags = append(tags, tmpl.DefaultTags.Value...)
		}
	}

	if useEditor {
		initial := content
		if initial == "" && len(sections) > 0 {
			var sb strings.Builder
			for _, sec := range sections {
				sb.WriteString("## " + sec.Title + "\n\n")
			}
			initial = sb.String()
		}
		edited, err := a.openEditor(initial)
		if err != nil {
			return err
		}
		content = edited
	}

	if strings.TrimSpace(title) == "" && strings.TrimSpace(content) == "" && tmplID == nil {
		return errors.New("at least one of --title, --content, --template, or --editor is required")
	}

	id, err := store.NewID()
	if err != nil {
		return err
	}
	nowUTC := now.UTC()
	entry := model.JournalEntry{
		ID:           id,
		UserID:       a.currentUserID(),
		DateKey:      dateKey,
		TemplateID:   tmplID,
		TemplateName: tmplName,
		Title:        strings.TrimSpace(title),
		Content:      content,
		Sections:     model.JSONString[[]model.JournalSectionAnswer]{Value: sections},
		Mood:         mood,
		Tags:         model.JSONString[[]string]{Value: tags},
		Color:        color,
		CreatedAt:    model.FlexTime{Time: nowUTC},
		UpdatedAt:    model.FlexTime{Time: nowUTC},
	}
	if err := entry.Validate(); err != nil {
		return err
	}

	p.Journals = append(p.Journals, entry)
	if _, _, err := ds.Save(p, nowUTC); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")

	if g.jsonOutput {
		return a.writeJSON(entry)
	}
	fmt.Fprintf(a.Stdout, "Created journal entry %s (%s)\n", store.ShortID(entry.ID), entry.DateKey)
	return nil
}

func (a *App) runJournalDelete(g globalOpts, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: hihuu journal delete <id> [--permanent]")
	}
	idQuery := args[0]
	fs := flag.NewFlagSet("journal delete", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var permanent bool
	fs.BoolVar(&permanent, "permanent", false, "Permanently remove entry instead of moving to trash")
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
	idx, err := findJournalIndex(p.Journals, idQuery)
	if err != nil {
		return err
	}
	entry := p.Journals[idx]
	nowUTC := a.now().UTC()
	if permanent {
		p.Journals = append(p.Journals[:idx], p.Journals[idx+1:]...)
	} else {
		p.Journals[idx].IsTrashed = true
		p.Journals[idx].UpdatedAt = model.FlexTime{Time: nowUTC}
	}
	if _, _, err := ds.Save(p, nowUTC); err != nil {
		return err
	}
	a.autoPushNative(g, p, "notes_journals")

	if g.jsonOutput {
		return a.writeJSON(map[string]any{"id": entry.ID, "deleted": true, "permanent": permanent})
	}
	if permanent {
		fmt.Fprintf(a.Stdout, "Permanently deleted journal entry %s (%s)\n", store.ShortID(entry.ID), entry.DateKey)
	} else {
		fmt.Fprintf(a.Stdout, "Moved journal entry %s (%s) to trash\n", store.ShortID(entry.ID), entry.DateKey)
	}
	return nil
}

func (a *App) runJournalTemplates(g globalOpts) error {
	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(p.JournalTemplates)
	}
	if len(p.JournalTemplates) == 0 {
		fmt.Fprintln(a.Stdout, "No journal templates found.")
		return nil
	}
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tSECTIONS\tTAGS")
	for _, t := range p.JournalTemplates {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n",
			store.ShortID(t.ID), t.Name, len(t.Sections.Value), strings.Join(t.DefaultTags.Value, ","))
	}
	return tw.Flush()
}
