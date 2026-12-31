package cli

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type helpItem struct {
	Name string
	Desc string
}

type helpGroup struct {
	Title string
	Items []helpItem
}

type helpSpec struct {
	Command    string
	Badge      string
	Summary    string
	Usage      string
	Groups     []helpGroup
	Flags      []helpItem
	Examples   []string
	FooterHint string
}

func renderHelp(spec helpSpec) string {
	var b strings.Builder

	// Header
	headerParts := []string{uiStyleBrand.Render("HIHUU")}
	if strings.TrimSpace(spec.Command) != "" {
		headerParts = append(headerParts, uiStyleTitle.Render(spec.Command))
	}
	if strings.TrimSpace(spec.Badge) != "" {
		headerParts = append(headerParts, uiStyleMuted.Render(spec.Badge))
	}
	b.WriteString(strings.Join(headerParts, " "))
	b.WriteByte('\n')
	if strings.TrimSpace(spec.Summary) != "" {
		b.WriteString(uiStyleMuted.Render(spec.Summary))
		b.WriteByte('\n')
	}

	// Usage
	if strings.TrimSpace(spec.Usage) != "" {
		b.WriteByte('\n')
		b.WriteString(uiStyleSection.Render("USAGE"))
		b.WriteByte('\n')
		b.WriteString("  ")
		b.WriteString(uiStyleCmd.Render(spec.Usage))
		b.WriteByte('\n')
	}

	// Calculate consistent column width across all groups and flags
	colW := 16
	for _, g := range spec.Groups {
		for _, it := range g.Items {
			if w := lipgloss.Width(it.Name); w > colW {
				colW = w
			}
		}
	}
	for _, f := range spec.Flags {
		if w := lipgloss.Width(f.Name); w > colW {
			colW = w
		}
	}
	colW += 3

	renderItems := func(items []helpItem) {
		for _, it := range items {
			pad := colW - lipgloss.Width(it.Name)
			if pad < 2 {
				pad = 2
			}
			b.WriteString("  ")
			b.WriteString(uiStyleCmd.Render(it.Name))
			b.WriteString(strings.Repeat(" ", pad))
			b.WriteString(uiStyleValue.Render(it.Desc))
			b.WriteByte('\n')
		}
	}

	// Command / Subcommand groups
	for _, g := range spec.Groups {
		if len(g.Items) == 0 {
			continue
		}
		b.WriteByte('\n')
		b.WriteString(uiStyleSection.Render(strings.ToUpper(g.Title)))
		b.WriteByte('\n')
		renderItems(g.Items)
	}

	// Flags
	if len(spec.Flags) > 0 {
		b.WriteByte('\n')
		b.WriteString(uiStyleSection.Render("FLAGS"))
		b.WriteByte('\n')
		renderItems(spec.Flags)
	}

	// Examples
	if len(spec.Examples) > 0 {
		b.WriteByte('\n')
		b.WriteString(uiStyleSection.Render("EXAMPLES"))
		b.WriteByte('\n')
		for _, ex := range spec.Examples {
			b.WriteString("  ")
			b.WriteString(uiStyleMuted.Render("$ "))
			b.WriteString(uiStyleValue.Render(ex))
			b.WriteByte('\n')
		}
	}

	// Footer hint
	if strings.TrimSpace(spec.FooterHint) != "" {
		b.WriteByte('\n')
		b.WriteString(uiStyleMuted.Render(spec.FooterHint))
		b.WriteByte('\n')
	}

	return b.String()
}

func (a *App) printHelp(spec helpSpec) {
	fmt.Fprint(a.Stderr, renderHelp(spec))
}
