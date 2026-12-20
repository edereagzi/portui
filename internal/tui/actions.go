package tui

import (
	"fmt"
	"runtime"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/edereagzi/portui/internal/listener"
)

var currentTuiGOOS = runtime.GOOS

func isUnkillableEntry(entry *listener.Listener) bool {
	if entry == nil {
		return true
	}
	if entry.PID <= 0 {
		return true
	}
	if currentTuiGOOS == "windows" && entry.PID == 4 {
		return true
	}
	return false
}

func confirmKillView(entry *listener.Listener, impactPorts []uint16, width int) string {
	if entry == nil {
		return ""
	}
	impact := formatImpactSummary(impactPorts)
	text := fmt.Sprintf("Kill %s (PID %d) on port %d? [y]es / [n]o\n%s", entry.ProcessName, entry.PID, entry.Port, impact)
	rendered := ConfirmDialogStyle.Render(text)
	if width > 0 {
		rendered = lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Render(rendered)
	}
	return rendered
}

func formatImpactSummary(ports []uint16) string {
	count := len(ports)
	if count == 0 {
		return "Affects 0 listening ports"
	}
	if count == 1 {
		return fmt.Sprintf("Affects 1 listening port: %d", ports[0])
	}

	limit := 6
	shown := ports
	if len(shown) > limit {
		shown = shown[:limit]
	}

	parts := make([]string, 0, len(shown))
	for _, p := range shown {
		parts = append(parts, fmt.Sprintf("%d", p))
	}

	more := ""
	if count > limit {
		more = fmt.Sprintf(" (+%d more)", count-limit)
	}

	return fmt.Sprintf("Affects %d listening ports: %s%s", count, strings.Join(parts, ", "), more)
}
