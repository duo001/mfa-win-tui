package tui

import "github.com/charmbracelet/lipgloss"

var (
	colAccent = lipgloss.AdaptiveColor{Light: "#5B3FD1", Dark: "#A78BFA"}
	colGreen  = lipgloss.AdaptiveColor{Light: "#0B7A3B", Dark: "#4ADE80"}
	colYellow = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#FACC15"}
	colRed    = lipgloss.AdaptiveColor{Light: "#C62828", Dark: "#F87171"}
	colMuted  = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#8B93A1"}
	colBorder = lipgloss.AdaptiveColor{Light: "#C7CBD1", Dark: "#3F3F46"}
	colText   = lipgloss.AdaptiveColor{Light: "#1F2937", Dark: "#E5E7EB"}

	styleTitle      = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleLogo       = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleMuted      = lipgloss.NewStyle().Foreground(colMuted)
	styleText       = lipgloss.NewStyle().Foreground(colText)
	styleBold       = lipgloss.NewStyle().Bold(true)
	styleKey        = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleOK         = lipgloss.NewStyle().Bold(true).Foreground(colGreen)
	styleErr        = lipgloss.NewStyle().Bold(true).Foreground(colRed)
	styleWarn       = lipgloss.NewStyle().Bold(true).Foreground(colYellow)
	styleCard       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).Padding(1, 2)
	styleBox        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(1, 2)
	styleSelected   = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleBanner     = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleRule       = lipgloss.NewStyle().Foreground(colBorder)
	styleCodeGreen  = lipgloss.NewStyle().Bold(true).Foreground(colGreen)
	styleCodeYellow = lipgloss.NewStyle().Bold(true).Foreground(colYellow)
	styleCodeRed    = lipgloss.NewStyle().Bold(true).Foreground(colRed)
	styleCodeMuted  = lipgloss.NewStyle().Foreground(colMuted)
)
