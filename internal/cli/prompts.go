package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ErrPromptCanceled is returned when the user cancels an interactive prompt (Esc / Ctrl+C).
var ErrPromptCanceled = errors.New("prompt canceled")

type selectOption struct {
	Value       string
	Label       string
	Description string
}

func (a *App) stdinReader() io.Reader {
	if a.Stdin != nil {
		return a.Stdin
	}
	return os.Stdin
}

func isCharDevice(r any) bool {
	f, ok := r.(*os.File)
	if !ok || f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// isInteractive reports whether interactive Bubble Tea prompts can be shown.
func (a *App) isInteractive(g globalOpts) bool {
	if g.jsonOutput {
		return false
	}
	if a.Interactive != nil {
		return *a.Interactive
	}
	return isCharDevice(a.stdinReader()) && isCharDevice(a.Stderr)
}

func (a *App) promptSelect(title string, options []selectOption) (string, error) {
	if len(options) == 0 {
		return "", errors.New("no options provided")
	}
	m := newSelectModel(title, options)
	p := tea.NewProgram(m, tea.WithInput(a.stdinReader()), tea.WithOutput(a.Stderr))
	final, err := p.Run()
	if err != nil {
		return "", err
	}
	sm := final.(selectModel)
	if sm.canceled {
		return "", ErrPromptCanceled
	}
	return sm.options[sm.cursor].Value, nil
}

func (a *App) promptConfirm(title string, defaultYes bool) (bool, error) {
	m := newConfirmModel(title, defaultYes)
	p := tea.NewProgram(m, tea.WithInput(a.stdinReader()), tea.WithOutput(a.Stderr))
	final, err := p.Run()
	if err != nil {
		return false, err
	}
	cm := final.(confirmModel)
	if cm.canceled {
		return false, ErrPromptCanceled
	}
	return cm.yes, nil
}

func (a *App) promptText(title, placeholder, defaultValue string, masked bool) (string, error) {
	m := newTextModel(title, placeholder, defaultValue, masked)
	p := tea.NewProgram(m, tea.WithInput(a.stdinReader()), tea.WithOutput(a.Stderr))
	final, err := p.Run()
	if err != nil {
		return "", err
	}
	tm := final.(textModel)
	if tm.canceled {
		return "", ErrPromptCanceled
	}
	return strings.TrimSpace(tm.input.Value()), nil
}

// --- selectModel ---

type selectModel struct {
	title    string
	options  []selectOption
	cursor   int
	done     bool
	canceled bool
}

func newSelectModel(title string, options []selectOption) selectModel {
	return selectModel{title: title, options: options}
}

func (m selectModel) Init() tea.Cmd { return nil }

func (m selectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.canceled = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			} else {
				m.cursor = len(m.options) - 1
			}
		case "down", "j":
			if m.cursor < len(m.options)-1 {
				m.cursor++
			} else {
				m.cursor = 0
			}
		case "enter":
			m.done = true
			return m, tea.Quit
		default:
			if len(msg.String()) == 1 && msg.String()[0] >= '1' && msg.String()[0] <= '9' {
				idx := int(msg.String()[0] - '1')
				if idx < len(m.options) {
					m.cursor = idx
					m.done = true
					return m, tea.Quit
				}
			}
		}
	}
	return m, nil
}

func (m selectModel) View() string {
	if m.done {
		opt := m.options[m.cursor]
		return uiStyleSuccess.Render("✓") + " " + uiStyleTitle.Render(m.title) + " " + uiStyleAccentInline(opt.Label) + "\n"
	}
	if m.canceled {
		return uiStyleMuted.Render("Canceled.") + "\n"
	}
	lines := make([]string, 0, len(m.options)+3)
	lines = append(lines, uiStyleSection.Render("? ")+uiStyleTitle.Render(m.title))
	for i, opt := range m.options {
		prefix := "  "
		labelStyle := uiStyleValue
		if i == m.cursor {
			prefix = lipgloss.NewStyle().Bold(true).Foreground(uiPrimary).Render("▸ ")
			labelStyle = lipgloss.NewStyle().Bold(true).Foreground(uiText)
		}
		line := fmt.Sprintf("%s%s", prefix, labelStyle.Render(opt.Label))
		if strings.TrimSpace(opt.Description) != "" {
			line += " " + uiStyleMuted.Render("— "+opt.Description)
		}
		lines = append(lines, line)
	}
	lines = append(lines, uiStyleMuted.Render("  ↑/↓ move • enter select • esc cancel"))
	return strings.Join(lines, "\n") + "\n"
}

func uiStyleAccentInline(s string) string {
	return lipgloss.NewStyle().Foreground(uiAccent).Bold(true).Render(s)
}

// --- confirmModel ---

type confirmModel struct {
	title    string
	yes      bool
	done     bool
	canceled bool
}

func newConfirmModel(title string, defaultYes bool) confirmModel {
	return confirmModel{title: title, yes: defaultYes}
}

func (m confirmModel) Init() tea.Cmd { return nil }

func (m confirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.canceled = true
			return m, tea.Quit
		case "y", "Y":
			m.yes = true
			m.done = true
			return m, tea.Quit
		case "n", "N":
			m.yes = false
			m.done = true
			return m, tea.Quit
		case "left", "right", "h", "l", "tab":
			m.yes = !m.yes
		case "enter":
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m confirmModel) View() string {
	if m.done {
		ans := "No"
		if m.yes {
			ans = "Yes"
		}
		return uiStyleSuccess.Render("✓") + " " + uiStyleTitle.Render(m.title) + " " + uiStyleAccentInline(ans) + "\n"
	}
	if m.canceled {
		return uiStyleMuted.Render("Canceled.") + "\n"
	}
	active := lipgloss.NewStyle().Bold(true).Foreground(uiText).Background(uiPrimary).Padding(0, 1)
	inactive := lipgloss.NewStyle().Foreground(uiMuted).Padding(0, 1)
	yesBtn := inactive.Render("Yes")
	noBtn := inactive.Render("No")
	if m.yes {
		yesBtn = active.Render("Yes")
	} else {
		noBtn = active.Render("No")
	}
	return uiStyleSection.Render("? ") + uiStyleTitle.Render(m.title) + "\n  " +
		yesBtn + "  " + noBtn + "\n" +
		uiStyleMuted.Render("  ←/→ toggle • y/n • enter confirm • esc cancel") + "\n"
}

// --- textModel ---

type textModel struct {
	title    string
	input    textinput.Model
	done     bool
	canceled bool
}

func newTextModel(title, placeholder, defaultValue string, masked bool) textModel {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.SetValue(defaultValue)
	ti.Focus()
	ti.Prompt = lipgloss.NewStyle().Bold(true).Foreground(uiPrimary).Render("▸ ")
	ti.CharLimit = 2048
	ti.Width = 48
	if masked {
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '•'
	}
	return textModel{title: title, input: ti}
}

func (m textModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m textModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.canceled = true
			return m, tea.Quit
		case "enter":
			m.done = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m textModel) View() string {
	if m.done {
		val := m.input.Value()
		if m.input.EchoMode == textinput.EchoPassword && val != "" {
			val = strings.Repeat("•", min(len(val), 12))
		}
		if val == "" {
			val = "(empty)"
		}
		return uiStyleSuccess.Render("✓") + " " + uiStyleTitle.Render(m.title) + " " + uiStyleAccentInline(val) + "\n"
	}
	if m.canceled {
		return uiStyleMuted.Render("Canceled.") + "\n"
	}
	return uiStyleSection.Render("? ") + uiStyleTitle.Render(m.title) + "\n  " +
		m.input.View() + "\n" +
		uiStyleMuted.Render("  enter submit • esc cancel") + "\n"
}
