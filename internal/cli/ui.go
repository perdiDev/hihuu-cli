package cli

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/model"
)

// Shared Hihuu CLI visual theme matching internal/tui.
// noColorEnabled reports whether the NO_COLOR standard (no-color.org) is active.
func noColorEnabled() bool {
	_, ok := os.LookupEnv("NO_COLOR")
	return ok && strings.TrimSpace(os.Getenv("NO_COLOR")) != ""
}

var (
	uiPrimary = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#8B5CF6"} // violet
	uiAccent  = lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"} // sky
	uiSuccess = lipgloss.AdaptiveColor{Light: "#059669", Dark: "#10B981"} // emerald
	uiWarn    = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#F59E0B"} // amber
	uiDanger  = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#EF4444"} // rose
	uiMuted   = lipgloss.AdaptiveColor{Light: "#475569", Dark: "#64748B"} // slate
	uiText    = lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"}
	uiOnFill  = lipgloss.Color("#F8FAFC")
	uiSubtle  = lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#334155"}

	uiStyleBrand = lipgloss.NewStyle().
			Bold(true).
			Foreground(uiOnFill).
			Background(uiPrimary).
			Padding(0, 1)

	uiStyleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(uiText)

	uiStyleSection = lipgloss.NewStyle().
			Bold(true).
			Foreground(uiAccent)

	uiStyleLabel = lipgloss.NewStyle().
			Foreground(uiMuted)

	uiStyleValue = lipgloss.NewStyle().
			Foreground(uiText)

	uiStyleMuted = lipgloss.NewStyle().
			Foreground(uiMuted)

	uiStyleSuccess = lipgloss.NewStyle().
			Foreground(uiSuccess).
			Bold(true)

	uiStyleWarn = lipgloss.NewStyle().
			Foreground(uiWarn).
			Bold(true)

	uiStyleDanger = lipgloss.NewStyle().
			Foreground(uiDanger).
			Bold(true)

	uiStyleCmd = lipgloss.NewStyle().
			Foreground(uiAccent).
			Bold(true)

	uiStyleCodeBox = lipgloss.NewStyle().
			Bold(true).
			Foreground(uiOnFill).
			Background(uiPrimary).
			Padding(0, 2)
)

// ErrAlreadyRendered wraps an error whose user-friendly card has already been printed.
type ErrAlreadyRendered struct {
	Err error
}

func (e ErrAlreadyRendered) Error() string {
	if e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e ErrAlreadyRendered) Unwrap() error {
	return e.Err
}

// IsAlreadyRendered reports whether err was already rendered as a styled card.
func IsAlreadyRendered(err error) bool {
	var target ErrAlreadyRendered
	return errors.As(err, &target)
}

func renderBadge(label string, color lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(uiOnFill).
		Background(color).
		Padding(0, 1).
		Render(label)
}

const defaultCardTotalWidth = 78

func cardTotalWidth() int {
	if raw := strings.TrimSpace(os.Getenv("COLUMNS")); raw != "" {
		if cols, err := strconv.Atoi(raw); err == nil && cols > 0 {
			w := cols - 2
			if w > 88 {
				w = 88
			}
			if w < 44 {
				w = 44
			}
			return w
		}
	}
	return defaultCardTotalWidth
}

func cardContentWidth() int {
	// Subtract 2 border columns + 4 horizontal padding columns (Padding(1, 2)).
	return cardTotalWidth() - 6
}

func renderCard(title, badge, body string, borderColor lipgloss.TerminalColor) string {
	if borderColor == nil {
		borderColor = uiSubtle
	}
	headerParts := []string{uiStyleBrand.Render("HIHUU")}
	if strings.TrimSpace(title) != "" {
		headerParts = append(headerParts, uiStyleTitle.Render(title))
	}
	if strings.TrimSpace(badge) != "" {
		headerParts = append(headerParts, badge)
	}
	header := strings.Join(headerParts, " ")

	content := header
	if strings.TrimSpace(body) != "" {
		content = lipgloss.JoinVertical(lipgloss.Left, header, "", body)
	}

	cw := cardContentWidth()
	if lipgloss.Width(content) > cw {
		content = lipgloss.NewStyle().Width(cw).Render(content)
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(1, 2).
		Width(cw + 4).
		Render(content)
}

func renderKV(rows [][2]string) string {
	maxKey := 0
	for _, r := range rows {
		if l := lipgloss.Width(r[0]); l > maxKey {
			maxKey = l
		}
	}
	valMax := cardContentWidth() - maxKey - 2
	if valMax < 20 {
		valMax = 20
	}
	valStyle := lipgloss.NewStyle().Width(valMax)
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		pad := strings.Repeat(" ", maxKey-lipgloss.Width(r[0])+2)
		keyStr := uiStyleLabel.Render(r[0]) + pad
		val := r[1]
		if lipgloss.Width(val) > valMax {
			val = valStyle.Render(val)
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, keyStr, val))
	}
	return strings.Join(lines, "\n")
}

func renderHintBox(title string, hints []string, borderColor lipgloss.TerminalColor) string {
	if len(hints) == 0 {
		return ""
	}
	if borderColor == nil {
		borderColor = uiWarn
	}
	maxText := cardContentWidth() - 6
	if maxText < 24 {
		maxText = 24
	}
	wrapStyle := lipgloss.NewStyle().Width(maxText)

	lines := make([]string, 0, len(hints)+1)
	if strings.TrimSpace(title) != "" {
		headerStyle := lipgloss.NewStyle().Bold(true).Foreground(borderColor)
		lines = append(lines, headerStyle.Render(title))
	}
	for _, h := range hints {
		if lipgloss.Width(h) > maxText {
			wrapped := wrapStyle.Render(h)
			lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, "  • ", wrapped))
		} else {
			lines = append(lines, "  • "+h)
		}
	}
	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(borderColor).
		PaddingLeft(1).
		Render(strings.Join(lines, "\n"))
}

func friendlyNetworkError(apiURL string, err error) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	low := strings.ToLower(raw)
	switch {
	case strings.Contains(low, "connection refused"):
		return fmt.Sprintf("Cannot connect to %s (connection refused)", apiURL)
	case strings.Contains(low, "no such host"):
		return fmt.Sprintf("Cannot resolve host for %s", apiURL)
	case strings.Contains(low, "i/o timeout") || strings.Contains(low, "context deadline exceeded"):
		return fmt.Sprintf("Connection to %s timed out", apiURL)
	case strings.Contains(low, "network is unreachable"):
		return fmt.Sprintf("Network is unreachable (%s)", apiURL)
	default:
		return raw
	}
}

func renderChecklistItem(icon string, color lipgloss.TerminalColor, label, detail string) string {
	i := lipgloss.NewStyle().Bold(true).Foreground(color).Render(icon)
	if strings.TrimSpace(detail) == "" {
		return fmt.Sprintf("%s %s", i, uiStyleValue.Render(label))
	}
	return fmt.Sprintf("%s %s %s", i, uiStyleValue.Render(label), uiStyleMuted.Render("— "+detail))
}

func renderProgressBar(done, total, width int) string {
	if width <= 0 {
		width = 16
	}
	if total <= 0 {
		return uiStyleMuted.Render(strings.Repeat("░", width)) + " 0%"
	}
	if done < 0 {
		done = 0
	}
	if done > total {
		done = total
	}
	filled := (done * width) / total
	if done > 0 && filled == 0 {
		filled = 1
	}
	pct := (done * 100) / total
	barColor := uiPrimary
	if pct >= 100 {
		barColor = uiSuccess
	} else if pct >= 50 {
		barColor = uiAccent
	}
	bar := lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("█", filled)) +
		uiStyleMuted.Render(strings.Repeat("░", width-filled))
	return fmt.Sprintf("%s %d%%", bar, pct)
}

func formatRelativeExpiry(expiresAt int64, now time.Time) (string, bool, bool) {
	if expiresAt <= 0 {
		return "-", false, false
	}
	exp := time.Unix(expiresAt, 0).UTC()
	d := exp.Sub(now.UTC())
	if d <= 0 {
		return "expired", true, false
	}
	expiringSoon := d < 7*24*time.Hour
	if d >= 24*time.Hour {
		days := int(d / (24 * time.Hour))
		hours := int((d % (24 * time.Hour)) / time.Hour)
		return fmt.Sprintf("in %dd %dh", days, hours), false, expiringSoon
	}
	if d >= time.Hour {
		hours := int(d / time.Hour)
		mins := int((d % time.Hour) / time.Minute)
		return fmt.Sprintf("in %dh %dm", hours, mins), false, true
	}
	mins := int(d / time.Minute)
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("in %dm", mins), false, true
}

func formatCommand(cmd string) string {
	return uiStyleCmd.Render(cmd)
}

func isAuthNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not authenticated") || errors.Is(err, os.ErrNotExist)
}

func isUnauthorizedError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *model.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 401 {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unauthorized") || strings.Contains(msg, "session expired") || strings.Contains(msg, "invalid session")
}

func isNetworkError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "dial tcp") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "context deadline exceeded") ||
		strings.Contains(msg, "network is unreachable") ||
		strings.Contains(msg, "tls:")
}

// FormatError renders an attractive, actionable diagnostic card for CLI errors.
func FormatError(err error) string {
	if err == nil {
		return ""
	}
	title := "Command Failed"
	badge := renderBadge("ERROR", uiDanger)
	msg := err.Error()
	var hints []string
	var extra []string

	var apiErr *model.APIError
	if errors.As(err, &apiErr) {
		msg = apiErr.Error()
		if apiErr.RequestID != "" {
			extra = append(extra, uiStyleMuted.Render("Request ID: "+apiErr.RequestID))
		}
	}

	switch {
	case isAuthNotFoundError(err):
		title = "Not Logged In"
		badge = renderBadge("AUTH", uiWarn)
		msg = "You are not signed in to Hihuu yet."
		hints = []string{
			"Run " + formatCommand("hihuu auth login") + " to sign in via browser",
			"Run " + formatCommand("hihuu auth login --device") + " for SSH / headless / phone login",
			"Or set " + formatCommand("HIHUU_TOKEN") + " for CI / non-interactive use",
		}
	case isUnauthorizedError(err):
		title = "Session Expired"
		badge = renderBadge("401", uiWarn)
		msg = "Your session token is invalid or has expired."
		hints = []string{
			"Run " + formatCommand("hihuu auth login") + " to sign in again",
			"Check your active config with " + formatCommand("hihuu config show"),
		}
	case isNetworkError(err):
		title = "Backend Unreachable"
		badge = renderBadge("OFFLINE", uiDanger)
		hints = []string{
			"Check your internet connection and verify the backend is running",
			"Inspect your API URL with " + formatCommand("hihuu config show"),
			"Retry diagnostics with " + formatCommand("hihuu health"),
		}
	case strings.Contains(strings.ToLower(msg), "local store does not exist"):
		title = "Local Store Missing"
		hints = []string{
			"Run " + formatCommand("hihuu sync pull") + " to download your cloud backup",
			"Or create your first item with " + formatCommand("hihuu note add") + " / " + formatCommand("hihuu habit add"),
		}
	case strings.Contains(strings.ToLower(msg), "unsynced changes") || strings.Contains(strings.ToLower(msg), "remote backup changed"):
		title = "Sync Conflict Detected"
		badge = renderBadge("CONFLICT", uiWarn)
		hints = []string{
			"Inspect both sides with " + formatCommand("hihuu sync status") + " or " + formatCommand("hihuu backup diff"),
			"Push local changes with " + formatCommand("hihuu sync push") + " (or " + formatCommand("--force") + ")",
			"Or pull remote changes with " + formatCommand("hihuu sync pull --force"),
		}
	}

	parts := []string{uiStyleValue.Render(msg)}
	parts = append(parts, extra...)
	if len(hints) > 0 {
		parts = append(parts, "", renderHintBox("How to fix", hints, uiWarn))
	}
	borderColor := uiDanger
	if isAuthNotFoundError(err) || isUnauthorizedError(err) || strings.Contains(strings.ToLower(msg), "conflict") || strings.Contains(strings.ToLower(msg), "unsynced changes") {
		borderColor = uiWarn
	}
	return renderCard(title, badge, lipgloss.JoinVertical(lipgloss.Left, parts...), borderColor) + "\n"
}

// renderStyledTable renders an ANSI-aware Lipgloss table with aligned columns and a header divider.
func renderStyledTable(headers []string, rows [][]string) string {
	if len(headers) == 0 {
		return ""
	}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = lipgloss.Width(h)
	}
	for _, row := range rows {
		for i := 0; i < len(headers) && i < len(row); i++ {
			if w := lipgloss.Width(row[i]); w > widths[i] {
				widths[i] = w
			}
		}
	}

	var b strings.Builder
	// Header row
	for i, h := range headers {
		cell := uiStyleSection.Render(h)
		b.WriteString(cell)
		if i < len(headers)-1 {
			pad := widths[i] - lipgloss.Width(h) + 2
			if pad < 2 {
				pad = 2
			}
			b.WriteString(strings.Repeat(" ", pad))
		}
	}
	b.WriteByte('\n')

	// Subtle divider
	divStyle := lipgloss.NewStyle().Foreground(uiSubtle)
	for i, w := range widths {
		if w < 1 {
			w = 1
		}
		b.WriteString(divStyle.Render(strings.Repeat("─", w)))
		if i < len(widths)-1 {
			b.WriteString("  ")
		}
	}
	b.WriteByte('\n')

	// Data rows
	for _, row := range rows {
		for i := 0; i < len(headers); i++ {
			val := ""
			if i < len(row) {
				val = row[i]
			}
			b.WriteString(val)
			if i < len(headers)-1 {
				pad := widths[i] - lipgloss.Width(val) + 2
				if pad < 2 {
					pad = 2
				}
				b.WriteString(strings.Repeat(" ", pad))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func formatMoodStyled(mood model.JournalMood) string {
	switch mood {
	case model.JournalMoodGreat:
		return uiStyleSuccess.Render("great")
	case model.JournalMoodGood:
		return uiStyleCmd.Render("good")
	case model.JournalMoodNeutral:
		return uiStyleMuted.Render("neutral")
	case model.JournalMoodLow:
		return uiStyleWarn.Render("low")
	case model.JournalMoodStressed:
		return uiStyleDanger.Render("stressed")
	default:
		return uiStyleMuted.Render("-")
	}
}

func formatDueStyled(due, dueTime, todayKey string, completed bool) string {
	if strings.TrimSpace(due) == "" {
		return ""
	}
	label := due
	if strings.TrimSpace(dueTime) != "" {
		label += " " + dueTime
	}
	if completed {
		return uiStyleMuted.Render(label)
	}
	if todayKey != "" && due < todayKey {
		return uiStyleDanger.Render(label + " (overdue)")
	}
	if todayKey != "" && due == todayKey {
		return uiStyleWarn.Render(label + " (today)")
	}
	return uiStyleMuted.Render(label)
}
