package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// helpKeyColumn is the width of the key column in the help overlay.
const helpKeyColumn = 13

// renderHelpOverlay lists every binding in Keys.FullHelp, so the overlay
// always matches the keys portui handles.
func renderHelpOverlay(width, height int) string {
	var b strings.Builder
	b.WriteString("Keybindings\n\n")
	b.WriteString(padHelpKey("Key") + "Action\n")
	b.WriteString(strings.Repeat("─", 30))
	for _, group := range Keys.FullHelp() {
		for _, binding := range group {
			h := binding.Help()
			b.WriteString("\n" + padHelpKey(h.Key) + h.Desc)
		}
	}

	rendered := HelpStyle.Render(b.String())
	if width > 0 && height > 0 {
		rendered = lipgloss.NewStyle().
			Width(width).
			Height(height).
			Align(lipgloss.Center, lipgloss.Center).
			Render(rendered)
	}
	return rendered
}

func padHelpKey(k string) string {
	return k + strings.Repeat(" ", max(helpKeyColumn-lipgloss.Width(k), 2))
}
