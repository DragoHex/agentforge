package tui

import (
	"charm.land/lipgloss/v2"
)

var (
	// Amber / Green CRT Phosphor Palette
	ColorAmberPrimary = lipgloss.Color("#ffb000")
	ColorAmberDim     = lipgloss.Color("#7a5400")
	ColorGreenPrimary = lipgloss.Color("#33ff33")
	ColorGreenDim     = lipgloss.Color("#1e401e")
	ColorBgDark       = lipgloss.Color("#0d0f0c")
	ColorWhite        = lipgloss.Color("#ffffff")
	ColorRed          = lipgloss.Color("#ff4444")
	ColorCyan         = lipgloss.Color("#00d7d7")

	HeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAmberPrimary).
			Background(ColorBgDark).
			Padding(0, 1)

	BoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorAmberPrimary).
			Padding(0, 1)

	SelectedTaskStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorWhite).
				Background(ColorAmberDim)

	BadgeRunning = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAmberPrimary)

	BadgeNeedsReview = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorGreenPrimary)

	BadgeFailed = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorRed)

	BadgeSpecReview = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorCyan)

	AgentRunningBadge = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorGreenPrimary)

	AgentIdleBadge = lipgloss.NewStyle().
			Foreground(ColorAmberDim)

	FooterStyle = lipgloss.NewStyle().
			Foreground(ColorAmberDim).
			Padding(0, 1)

	TabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorBgDark).
			Background(ColorAmberPrimary).
			Padding(0, 1)

	TabInactiveStyle = lipgloss.NewStyle().
				Foreground(ColorAmberDim).
				Padding(0, 1)

	DiffAddStyle = lipgloss.NewStyle().
			Foreground(ColorGreenPrimary)

	DiffRemoveStyle = lipgloss.NewStyle().
			Foreground(ColorRed)

	DiffHunkStyle = lipgloss.NewStyle().
			Foreground(ColorCyan)

	StatusAlertStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorGreenPrimary)
)
