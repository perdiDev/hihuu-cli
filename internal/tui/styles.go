package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorPrimary = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#8B5CF6"} // violet
	colorAccent  = lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"} // sky
	colorSuccess = lipgloss.AdaptiveColor{Light: "#059669", Dark: "#10B981"} // emerald
	colorWarn    = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#F59E0B"} // amber
	colorDanger  = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#EF4444"} // rose
	colorMuted   = lipgloss.AdaptiveColor{Light: "#475569", Dark: "#64748B"} // slate
	colorText    = lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"}
	colorOnFill  = lipgloss.Color("#F8FAFC")
	colorDark    = lipgloss.Color("#0F172A")
	colorSubtle  = lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#334155"}

	styleAppTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorOnFill).
			Background(colorPrimary).
			Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorOnFill).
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
				Foreground(colorOnFill).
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
			Foreground(colorOnFill).
			Background(colorPrimary).
			Padding(1, 4)

	styleStatusBar = lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorSubtle).
			Padding(0, 1)

	styleHelpBar = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleModeNormal = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorOnFill).
			Background(colorPrimary).
			Padding(0, 1)

	styleModeInsert = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDark).
			Background(colorSuccess).
			Padding(0, 1)

	styleModeCommand = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorDark).
				Background(colorWarn).
				Padding(0, 1)

	styleModeSearch = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDark).
			Background(colorAccent).
			Padding(0, 1)

	stylePendingKeys = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorWarn)

	styleModal = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 2)
)
