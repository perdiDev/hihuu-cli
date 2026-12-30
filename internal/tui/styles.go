package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorPrimary = lipgloss.Color("#8B5CF6") // violet
	colorAccent  = lipgloss.Color("#38BDF8") // sky
	colorSuccess = lipgloss.Color("#10B981") // emerald
	colorWarn    = lipgloss.Color("#F59E0B") // amber
	colorDanger  = lipgloss.Color("#EF4444") // rose
	colorMuted   = lipgloss.Color("#64748B") // slate
	colorText    = lipgloss.Color("#F8FAFC")
	colorSubtle  = lipgloss.Color("#334155")

	styleAppTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)

	styleBadgeClean = lipgloss.NewStyle().
			Foreground(colorSuccess).
			Bold(true)

	styleBadgeDirty = lipgloss.NewStyle().
			Foreground(colorWarn).
			Bold(true)

	stylePanel = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorSubtle).
			Padding(0, 1)

	stylePanelFocused = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorPrimary).
				Padding(0, 1)

	styleSectionTitle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorAccent)

	styleSelectedItem = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorText).
				Background(colorPrimary).
				Padding(0, 1)

	styleNormalItem = lipgloss.NewStyle().
			Padding(0, 1)

	styleMuted = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleSuccess = lipgloss.NewStyle().
			Foreground(colorSuccess).
			Bold(true)

	styleWarn = lipgloss.NewStyle().
			Foreground(colorWarn).
			Bold(true)

	styleDanger = lipgloss.NewStyle().
			Foreground(colorDanger).
			Bold(true)

	styleTimerBig = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(1, 4)

	styleStatusBar = lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorSubtle).
			Padding(0, 1)

	styleHelpBar = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleModal = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 2)
)
