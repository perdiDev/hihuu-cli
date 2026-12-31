package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type searchHit struct {
	Type    string   `json:"type"` // note | journal | habit
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Snippet string   `json:"snippet,omitempty"`
	Date    string   `json:"date,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Mood    string   `json:"mood,omitempty"`
}

func (a *App) runSearch(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var kindFilter, tagFilter, moodFilter, fromDate, toDate string
	var includeArchived bool
	var limit int
	fs.StringVar(&kindFilter, "type", "all", "Entity type (all|note|journal|habit)")
	fs.StringVar(&tagFilter, "tag", "", "Filter by tag")
	fs.StringVar(&moodFilter, "mood", "", "Filter journals by mood")
	fs.StringVar(&fromDate, "from", "", "Filter items on or after YYYY-MM-DD")
	fs.StringVar(&toDate, "to", "", "Filter items on or before YYYY-MM-DD")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived notes and habits")
	fs.IntVar(&limit, "limit", 50, "Maximum results")
	fs.Usage = func() {
		a.printHelp(helpSpec{
			Command: "search",
			Summary: "Search across local notes, journals, and habits.",
			Usage:   "hihuu search [flags] [query]",
			Flags: []helpItem{
				{"--type <type>", "Restrict to all|note|journal|habit (default all)"},
				{"--tag <tag>", "Filter by tag"},
				{"--mood <mood>", "Filter journals by mood"},
				{"--from YYYY-MM-DD", "Include items on/after date"},
				{"--to YYYY-MM-DD", "Include items on/before date"},
				{"--include-archived", "Include archived notes and habits"},
				{"--limit <n>", "Maximum results (default 50)"},
			},
			Examples: []string{
				`hihuu search "sprint"`,
				`hihuu search --tag work --type note "release"`,
				"hihuu search --mood great --from 2026-12-01",
			},
		})
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	query := strings.ToLower(strings.TrimSpace(strings.Join(fs.Args(), " ")))
	kind := strings.ToLower(strings.TrimSpace(kindFilter))
	switch kind {
	case "all", "note", "notes", "journal", "journals", "habit", "habits":
	default:
		return fmt.Errorf("invalid --type %q (expected all|note|journal|habit)", kindFilter)
	}
	if fromDate != "" && !model.ValidDateKey(fromDate) {
		return fmt.Errorf("invalid --from date %q (expected YYYY-MM-DD)", fromDate)
	}
	if toDate != "" && !model.ValidDateKey(toDate) {
		return fmt.Errorf("invalid --to date %q (expected YYYY-MM-DD)", toDate)
	}
	if query == "" && tagFilter == "" && moodFilter == "" && fromDate == "" && toDate == "" {
		return errors.New("provide a search query or at least one filter (--tag, --mood, --from, --to)")
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	inDateRange := func(dk string) bool {
		if dk == "" {
			return fromDate == "" && toDate == ""
		}
		if fromDate != "" && dk < fromDate {
			return false
		}
		if toDate != "" && dk > toDate {
			return false
		}
		return true
	}
	hasTag := func(tags []string, want string) bool {
		if want == "" {
			return true
		}
		for _, t := range tags {
			if strings.EqualFold(t, want) {
				return true
			}
		}
		return false
	}

	hits := []searchHit{}

	// Notes
	if (kind == "all" || kind == "note" || kind == "notes") && moodFilter == "" {
		for _, n := range p.Notes {
			if bool(n.IsTrashed) || (!includeArchived && bool(n.IsArchived)) {
				continue
			}
			if !hasTag(n.Tags.Value, tagFilter) {
				continue
			}
			dk := ""
			if !n.UpdatedAt.IsZero() {
				dk = store.DateKey(n.UpdatedAt.Local())
			}
			if !inDateRange(dk) {
				continue
			}
			if query != "" {
				var sb strings.Builder
				sb.WriteString(n.Title)
				sb.WriteByte('\n')
				sb.WriteString(n.Content)
				for _, item := range n.Checklist.Value {
					sb.WriteByte('\n')
					sb.WriteString(item.Text)
				}
				for _, t := range n.Tags.Value {
					sb.WriteByte('\n')
					sb.WriteString(t)
				}
				if !strings.Contains(strings.ToLower(sb.String()), query) {
					continue
				}
			}
			hits = append(hits, searchHit{
				Type:    "note",
				ID:      n.ID,
				Title:   n.DisplayTitle(),
				Snippet: truncate(n.Content, 60),
				Date:    dk,
				Tags:    n.Tags.Value,
			})
		}
	}

	// Journals
	if kind == "all" || kind == "journal" || kind == "journals" {
		for _, j := range p.Journals {
			if j.IsTrashed {
				continue
			}
			if moodFilter != "" && !strings.EqualFold(string(j.Mood), moodFilter) {
				continue
			}
			if !hasTag(j.Tags.Value, tagFilter) {
				continue
			}
			if !inDateRange(j.DateKey) {
				continue
			}
			if query != "" {
				var sb strings.Builder
				sb.WriteString(j.Title)
				sb.WriteByte('\n')
				sb.WriteString(j.Content)
				for _, sec := range j.Sections.Value {
					sb.WriteByte('\n')
					sb.WriteString(sec.Title)
					sb.WriteByte('\n')
					sb.WriteString(sec.Answer)
				}
				for _, t := range j.Tags.Value {
					sb.WriteByte('\n')
					sb.WriteString(t)
				}
				if !strings.Contains(strings.ToLower(sb.String()), query) {
					continue
				}
			}
			title := strings.TrimSpace(j.Title)
			if title == "" {
				title = truncate(j.Content, 42)
			}
			hits = append(hits, searchHit{
				Type:    "journal",
				ID:      j.ID,
				Title:   title,
				Snippet: truncate(j.Content, 60),
				Date:    j.DateKey,
				Tags:    j.Tags.Value,
				Mood:    string(j.Mood),
			})
		}
	}

	// Habits
	if (kind == "all" || kind == "habit" || kind == "habits") && moodFilter == "" && tagFilter == "" {
		for _, h := range p.Habits {
			if !includeArchived && bool(h.IsArchived) {
				continue
			}
			dk := ""
			if !h.UpdatedAt.IsZero() {
				dk = store.DateKey(h.UpdatedAt.Local())
			}
			if !inDateRange(dk) {
				continue
			}
			if query != "" {
				haystack := strings.ToLower(h.Title + "\n" + h.Description + "\n" + h.Category)
				if !strings.Contains(haystack, query) {
					continue
				}
			}
			hits = append(hits, searchHit{
				Type:    "habit",
				ID:      h.ID,
				Title:   h.Title,
				Snippet: truncate(h.Description, 60),
				Date:    dk,
			})
		}
	}

	slices.SortFunc(hits, func(x, y searchHit) int {
		if c := strings.Compare(y.Date, x.Date); c != 0 {
			return c
		}
		if c := strings.Compare(x.Type, y.Type); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}

	if g.jsonOutput {
		return a.writeJSON(hits)
	}
	if len(hits) == 0 {
		fmt.Fprintln(a.Stdout, "No matching items found.")
		return nil
	}

	rows := make([][]string, 0, len(hits))
	for _, h := range hits {
		typeCell := uiStyleValue.Render(strings.ToUpper(h.Type))
		switch h.Type {
		case "note":
			typeCell = uiStyleCmd.Render("NOTE")
		case "journal":
			typeCell = uiStyleSection.Render("JOURNAL")
		case "habit":
			typeCell = uiStyleSuccess.Render("HABIT")
		}
		dateCell := uiStyleMuted.Render("-")
		if strings.TrimSpace(h.Date) != "" {
			dateCell = uiStyleMuted.Render(h.Date)
		}
		rows = append(rows, []string{
			typeCell,
			uiStyleMuted.Render(store.ShortID(h.ID)),
			dateCell,
			highlightQueryMatch(truncate(h.Title, 32), query, uiStyleTitle),
			highlightQueryMatch(truncate(h.Snippet, 44), query, uiStyleMuted),
		})
	}
	fmt.Fprint(a.Stdout, renderStyledTable([]string{"TYPE", "ID", "DATE", "TITLE", "SNIPPET"}, rows))
	return nil
}

func highlightQueryMatch(text, query string, baseStyle lipgloss.Style) string {
	if strings.TrimSpace(query) == "" || text == "" {
		return baseStyle.Render(text)
	}
	lowText := strings.ToLower(text)
	idx := strings.Index(lowText, query)
	if idx < 0 {
		return baseStyle.Render(text)
	}
	end := idx + len(query)
	if end > len(text) {
		return baseStyle.Render(text)
	}
	return baseStyle.Render(text[:idx]) + uiStyleWarn.Render(text[idx:end]) + baseStyle.Render(text[end:])
}
