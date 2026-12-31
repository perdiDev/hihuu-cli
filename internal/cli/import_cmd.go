package cli

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type parsedMarkdownDoc struct {
	Title     string
	Body      string
	Tags      []string
	DateKey   string
	Mood      model.JournalMood
	Pinned    bool
	Checklist []model.NoteChecklistItem
}

var (
	datePrefixRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})`)
	checkLineRe  = regexp.MustCompile(`^\s*[-*]\s+\[([ xX])\]\s+(.+)$`)
)

func parseMarkdownFile(raw, fallbackTitle string) parsedMarkdownDoc {
	doc := parsedMarkdownDoc{Title: fallbackTitle}
	content := strings.ReplaceAll(raw, "\r\n", "\n")

	// Parse optional YAML frontmatter delimited by ---
	if strings.HasPrefix(content, "---\n") {
		if endIdx := strings.Index(content[4:], "\n---"); endIdx != -1 {
			fm := content[4 : 4+endIdx]
			rest := content[4+endIdx+4:]
			rest = strings.TrimPrefix(rest, "\n")
			content = rest

			inTagsList := false
			for _, line := range strings.Split(fm, "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "#") {
					continue
				}
				if inTagsList && strings.HasPrefix(trimmed, "- ") {
					tag := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)
					if tag != "" {
						doc.Tags = append(doc.Tags, tag)
					}
					continue
				}
				inTagsList = false
				k, v, ok := strings.Cut(trimmed, ":")
				if !ok {
					continue
				}
				key := strings.ToLower(strings.TrimSpace(k))
				val := strings.Trim(strings.TrimSpace(v), `"'`)
				switch key {
				case "title":
					if val != "" {
						doc.Title = val
					}
				case "date", "datekey", "date_key":
					if m := datePrefixRe.FindStringSubmatch(val); len(m) == 2 {
						doc.DateKey = m[1]
					}
				case "mood":
					jm := model.JournalMood(strings.ToLower(val))
					if jm.IsValid() {
						doc.Mood = jm
					}
				case "pinned", "is_pinned", "ispinned":
					doc.Pinned = strings.EqualFold(val, "true") || val == "1"
				case "tags":
					if val == "" {
						inTagsList = true
					} else {
						val = strings.Trim(val, "[]")
						for _, part := range strings.Split(val, ",") {
							tag := strings.Trim(strings.TrimSpace(part), `"'#`)
							if tag != "" {
								doc.Tags = append(doc.Tags, tag)
							}
						}
					}
				}
			}
		}
	}

	// Extract H1 title if frontmatter didn't set one, and extract checkbox items
	lines := strings.Split(content, "\n")
	var bodyLines []string
	for i, line := range lines {
		if i == 0 && strings.HasPrefix(line, "# ") && doc.Title == fallbackTitle {
			h1 := strings.TrimSpace(strings.TrimPrefix(line, "# "))
			if h1 != "" {
				doc.Title = h1
				continue
			}
		}
		if m := checkLineRe.FindStringSubmatch(line); len(m) == 3 {
			cid, _ := store.NewID()
			doc.Checklist = append(doc.Checklist, model.NoteChecklistItem{
				ID:     cid,
				Text:   strings.TrimSpace(m[2]),
				IsDone: strings.EqualFold(m[1], "x"),
			})
			continue
		}
		bodyLines = append(bodyLines, line)
	}
	doc.Body = strings.TrimSpace(strings.Join(bodyLines, "\n"))
	return doc
}

func (a *App) runImport(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "hihuu import",
			Summary: "Import Markdown files (e.g. Obsidian / Notion / Hihuu export) into local store.",
			Usage:   "hihuu import md <file-or-dir> [flags]",
			Groups: []helpGroup{{
				Title: "Subcommands",
				Items: []helpItem{
					{"md <path>", "Import a Markdown file or directory of .md files"},
				},
			}},
			Flags: []helpItem{
				{"--type <mode>", "Target type: auto|note|journal (default: auto)"},
				{"--tag <tag>", "Add an extra tag to every imported item"},
				{"--dry-run", "Preview what would be imported without writing"},
			},
			Examples: []string{
				"hihuu import md ./obsidian-vault",
				"hihuu import md ./notes.md --type note --tag imported",
				"hihuu import md ./hihuu-markdown --dry-run",
			},
		})
		return nil
	}

	if args[0] != "md" && args[0] != "markdown" {
		return fmt.Errorf("unknown import format %q (expected md)", args[0])
	}

	posPath, flagArgs := splitLeadingID(args[1:])
	flags := flag.NewFlagSet("import md", flag.ContinueOnError)
	flags.SetOutput(a.Stderr)
	var kind, extraTag string
	var dryRun bool
	flags.StringVar(&kind, "type", "auto", "Target type (auto|note|journal)")
	flags.StringVar(&extraTag, "tag", "", "Extra tag to attach to imported items")
	flags.BoolVar(&dryRun, "dry-run", false, "Preview import without modifying local store")
	if err := flags.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	target := posPath
	if target == "" && flags.NArg() > 0 {
		target = flags.Arg(0)
	}
	if strings.TrimSpace(target) == "" {
		return errors.New("usage: hihuu import md <file-or-dir> [--type auto|note|journal]")
	}

	var mdFiles []string
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if info.IsDir() {
		err = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && p != target {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(d.Name()), ".md") {
				mdFiles = append(mdFiles, p)
			}
			return nil
		})
		if err != nil {
			return err
		}
	} else {
		mdFiles = append(mdFiles, target)
	}

	if len(mdFiles) == 0 {
		fmt.Fprintln(a.Stdout, uiStyleMuted.Render("No Markdown (.md) files found."))
		return nil
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	existingNotes := map[string]bool{}
	for _, n := range p.Notes {
		if !n.IsTrashed {
			existingNotes[strings.ToLower(strings.TrimSpace(n.Title))+"\x00"+strings.TrimSpace(n.Content)] = true
		}
	}
	existingJournalDates := map[string]bool{}
	for _, j := range p.Journals {
		if !j.IsTrashed {
			existingJournalDates[j.DateKey] = true
		}
	}

	now := a.now().UTC()
	userID := a.currentUserID()
	notesAdded, journalsAdded, skipped := 0, 0, 0

	for _, fp := range mdFiles {
		raw, err := os.ReadFile(fp)
		if err != nil {
			return err
		}
		base := strings.TrimSuffix(filepath.Base(fp), filepath.Ext(fp))
		doc := parseMarkdownFile(string(raw), base)

		if doc.DateKey == "" {
			if m := datePrefixRe.FindStringSubmatch(base); len(m) == 2 {
				doc.DateKey = m[1]
			}
		}
		if strings.TrimSpace(extraTag) != "" {
			doc.Tags = append(doc.Tags, strings.TrimSpace(extraTag))
		}
		if doc.Tags == nil {
			doc.Tags = []string{}
		}
		if doc.Checklist == nil {
			doc.Checklist = []model.NoteChecklistItem{}
		}

		isJournal := false
		switch strings.ToLower(strings.TrimSpace(kind)) {
		case "journal":
			isJournal = true
		case "note":
			isJournal = false
		default:
			lowerPath := strings.ToLower(filepath.ToSlash(fp))
			isJournal = doc.DateKey != "" && (strings.Contains(lowerPath, "/journals/") || datePrefixRe.MatchString(base))
		}

		if isJournal {
			dk := doc.DateKey
			if dk == "" {
				dk = store.DateKey(now)
			}
			if existingJournalDates[dk] {
				skipped++
				continue
			}
			id, err := store.NewID()
			if err != nil {
				return err
			}
			p.Journals = append(p.Journals, model.JournalEntry{
				ID:        id,
				UserID:    userID,
				DateKey:   dk,
				Title:     doc.Title,
				Content:   doc.Body,
				Mood:      doc.Mood,
				Tags:      model.JSONString[[]string]{Value: doc.Tags},
				Sections:  model.JSONString[[]model.JournalSectionAnswer]{Value: []model.JournalSectionAnswer{}},
				CreatedAt: model.FlexTime{Time: now},
				UpdatedAt: model.FlexTime{Time: now},
			})
			existingJournalDates[dk] = true
			journalsAdded++
		} else {
			dedupKey := strings.ToLower(strings.TrimSpace(doc.Title)) + "\x00" + strings.TrimSpace(doc.Body)
			if existingNotes[dedupKey] {
				skipped++
				continue
			}
			id, err := store.NewID()
			if err != nil {
				return err
			}
			p.Notes = append(p.Notes, model.Note{
				ID:        id,
				UserID:    userID,
				Title:     doc.Title,
				Content:   doc.Body,
				Color:     model.NoteColorNone,
				IsPinned:  model.IntBool(doc.Pinned),
				Tags:      model.JSONString[[]string]{Value: doc.Tags},
				Checklist: model.JSONString[[]model.NoteChecklistItem]{Value: doc.Checklist},
				CreatedAt: model.FlexTime{Time: now},
				UpdatedAt: model.FlexTime{Time: now},
			})
			existingNotes[dedupKey] = true
			notesAdded++
		}
	}

	if !dryRun && (notesAdded > 0 || journalsAdded > 0) {
		if _, _, err := ds.Save(p, now); err != nil {
			return err
		}
	}

	res := map[string]any{
		"filesScanned":  len(mdFiles),
		"notesAdded":    notesAdded,
		"journalsAdded": journalsAdded,
		"skipped":       skipped,
		"dryRun":        dryRun,
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}

	modeTag := "IMPORTED"
	if dryRun {
		modeTag = "DRY RUN"
	}
	rows := [][2]string{
		{"Files scanned", fmt.Sprintf("%d", len(mdFiles))},
		{"Notes imported", uiStyleSuccess.Render(fmt.Sprintf("%d", notesAdded))},
		{"Journals imported", uiStyleSuccess.Render(fmt.Sprintf("%d", journalsAdded))},
		{"Skipped (duplicates)", uiStyleMuted.Render(fmt.Sprintf("%d", skipped))},
	}
	fmt.Fprintln(a.Stdout, renderCard("Markdown Import", renderBadge(modeTag, uiPrimary), renderKV(rows), uiPrimary))
	return nil
}
