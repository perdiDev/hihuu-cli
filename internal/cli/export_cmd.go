package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runExport(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "export",
			Summary: "Export local Hihuu notes and journals to portable formats.",
			Usage:   "hihuu export <format> [flags]",
			Groups: []helpGroup{
				{
					Title: "Formats",
					Items: []helpItem{
						{"md", "Export notes & journals to Markdown with YAML frontmatter (alias: markdown)"},
					},
				},
			},
			Examples: []string{
				"hihuu export md --output ./hihuu-markdown",
				"hihuu export md --output ./notes --only notes",
			},
			FooterHint: `Run "hihuu export md --help" to see all export flags.`,
		})
		return nil
	}

	switch args[0] {
	case "md", "markdown":
		return a.runExportMarkdown(g, args[1:])
	default:
		return fmt.Errorf("unknown export format %q (supported: md)", args[0])
	}
}

func (a *App) runExportMarkdown(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("export md", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var outDir, only string
	var includeTrashed bool
	fs.StringVar(&outDir, "output", "", "Destination directory for Markdown files (required)")
	fs.StringVar(&only, "only", "all", "Export subset (all|notes|journals)")
	fs.BoolVar(&includeTrashed, "include-trashed", false, "Include trashed notes and journals")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	outDir = strings.TrimSpace(outDir)
	if outDir == "" {
		return errors.New("--output <dir> is required")
	}
	only = strings.ToLower(strings.TrimSpace(only))
	if only != "all" && only != "notes" && only != "journals" {
		return fmt.Errorf("invalid --only %q (expected all|notes|journals)", only)
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	notesExported := 0
	journalsExported := 0

	if only == "all" || only == "notes" {
		notesDir := filepath.Join(outDir, "notes")
		if err := os.MkdirAll(notesDir, 0o700); err != nil {
			return fmt.Errorf("create notes dir: %w", err)
		}
		for _, n := range p.Notes {
			if bool(n.IsTrashed) && !includeTrashed {
				continue
			}
			filename := fmt.Sprintf("%s-%s.md", slugify(n.DisplayTitle(), 40), store.ShortID(n.ID))
			content := renderNoteMarkdown(n)
			if err := os.WriteFile(filepath.Join(notesDir, filename), []byte(content), 0o600); err != nil {
				return fmt.Errorf("write note %s: %w", filename, err)
			}
			notesExported++
		}
	}

	if only == "all" || only == "journals" {
		journalsDir := filepath.Join(outDir, "journals")
		if err := os.MkdirAll(journalsDir, 0o700); err != nil {
			return fmt.Errorf("create journals dir: %w", err)
		}
		for _, j := range p.Journals {
			if bool(j.IsTrashed) && !includeTrashed {
				continue
			}
			title := strings.TrimSpace(j.Title)
			if title == "" {
				title = "journal"
			}
			filename := fmt.Sprintf("%s-%s-%s.md", j.DateKey, slugify(title, 36), store.ShortID(j.ID))
			content := renderJournalMarkdown(j)
			if err := os.WriteFile(filepath.Join(journalsDir, filename), []byte(content), 0o600); err != nil {
				return fmt.Errorf("write journal %s: %w", filename, err)
			}
			journalsExported++
		}
	}

	summary := map[string]any{
		"output":           outDir,
		"notesExported":    notesExported,
		"journalsExported": journalsExported,
	}
	if g.jsonOutput {
		return a.writeJSON(summary)
	}
	fmt.Fprintf(a.Stdout, "Exported %d notes and %d journals to %s\n", notesExported, journalsExported, outDir)
	return nil
}

func renderNoteMarkdown(n model.Note) string {
	var sb strings.Builder
	sb.WriteString("---\n")
	fmt.Fprintf(&sb, "id: %q\n", n.ID)
	fmt.Fprintf(&sb, "title: %q\n", n.DisplayTitle())
	if n.Color != "" && n.Color != model.NoteColorNone {
		fmt.Fprintf(&sb, "color: %q\n", n.Color)
	}
	fmt.Fprintf(&sb, "pinned: %t\n", bool(n.IsPinned))
	fmt.Fprintf(&sb, "archived: %t\n", bool(n.IsArchived))
	if len(n.Tags.Value) > 0 {
		sb.WriteString("tags:\n")
		for _, t := range n.Tags.Value {
			fmt.Fprintf(&sb, "  - %q\n", t)
		}
	}
	if !n.CreatedAt.IsZero() {
		fmt.Fprintf(&sb, "created_at: %q\n", n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	}
	if !n.UpdatedAt.IsZero() {
		fmt.Fprintf(&sb, "updated_at: %q\n", n.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	}
	sb.WriteString("---\n\n")
	fmt.Fprintf(&sb, "# %s\n", n.DisplayTitle())
	if strings.TrimSpace(n.Content) != "" {
		sb.WriteString("\n")
		sb.WriteString(strings.TrimRight(n.Content, "\n"))
		sb.WriteString("\n")
	}
	if len(n.Checklist.Value) > 0 {
		sb.WriteString("\n")
		for _, item := range n.Checklist.Value {
			mark := " "
			if item.IsDone {
				mark = "x"
			}
			fmt.Fprintf(&sb, "- [%s] %s\n", mark, item.Text)
		}
	}
	return sb.String()
}

func renderJournalMarkdown(j model.JournalEntry) string {
	var sb strings.Builder
	title := strings.TrimSpace(j.Title)
	if title == "" {
		title = "Journal — " + j.DateKey
	}
	sb.WriteString("---\n")
	fmt.Fprintf(&sb, "id: %q\n", j.ID)
	fmt.Fprintf(&sb, "date: %q\n", j.DateKey)
	fmt.Fprintf(&sb, "title: %q\n", title)
	if j.Mood != "" && j.Mood != model.JournalMoodNone {
		fmt.Fprintf(&sb, "mood: %q\n", j.Mood)
	}
	if j.TemplateName != "" {
		fmt.Fprintf(&sb, "template: %q\n", j.TemplateName)
	}
	if len(j.Tags.Value) > 0 {
		sb.WriteString("tags:\n")
		for _, t := range j.Tags.Value {
			fmt.Fprintf(&sb, "  - %q\n", t)
		}
	}
	if !j.UpdatedAt.IsZero() {
		fmt.Fprintf(&sb, "updated_at: %q\n", j.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	}
	sb.WriteString("---\n\n")
	fmt.Fprintf(&sb, "# %s\n", title)
	if strings.TrimSpace(j.Content) != "" {
		sb.WriteString("\n")
		sb.WriteString(strings.TrimRight(j.Content, "\n"))
		sb.WriteString("\n")
	}
	for _, sec := range j.Sections.Value {
		fmt.Fprintf(&sb, "\n## %s\n", sec.Title)
		if strings.TrimSpace(sec.Answer) != "" {
			sb.WriteString("\n")
			sb.WriteString(strings.TrimRight(sec.Answer, "\n"))
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func slugify(s string, maxLen int) string {
	var sb strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
			prevDash = false
		} else if !prevDash && sb.Len() > 0 {
			sb.WriteByte('-')
			prevDash = true
		}
		if sb.Len() >= maxLen {
			break
		}
	}
	out := strings.Trim(sb.String(), "-")
	if out == "" {
		return "item"
	}
	return out
}
