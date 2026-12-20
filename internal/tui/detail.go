package tui

import (
	"fmt"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/process"
)

func formatMemory(bytes uint64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)

	if bytes >= gb {
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(gb))
	}
	if bytes >= mb {
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(mb))
	}
	if bytes == 0 {
		return "0 KB"
	}
	return fmt.Sprintf("%d KB", (bytes+kb-1)/kb)
}

// formatUptime says how long ago started was, or "unknown" when the start
// time couldn't be read.
func formatUptime(started listener.StartTime) string {
	if !started.Known() {
		return "unknown"
	}

	age := time.Since(started.Time())
	if age < 0 {
		age = 0
	}

	if age < time.Hour {
		minutes := int(age / time.Minute)
		seconds := int((age % time.Minute) / time.Second)
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	if age < 24*time.Hour {
		hours := int(age / time.Hour)
		minutes := int((age % time.Hour) / time.Minute)
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}

	days := int(age / (24 * time.Hour))
	hours := int((age % (24 * time.Hour)) / time.Hour)
	return fmt.Sprintf("%dd %dh", days, hours)
}

func renderDetailPanel(info *process.Info, entry *listener.Listener, width int) string {
	if info == nil || entry == nil {
		content := "Process Detail\n\nNo process selected."
		style := DetailPanelStyle
		if width > 0 {
			style = style.Width(width)
		}
		return style.Render(content)
	}

	style := DetailPanelStyle
	if width > 0 {
		style = style.Width(width)
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		"Process Detail",
		fmt.Sprintf("%-8s %s", "Name:", info.Name),
		fmt.Sprintf("%-8s %d", "PID:", info.PID),
		fmt.Sprintf("%-8s %s", "Parent:", formatParentPID(info.ParentPID)),
		fmt.Sprintf("%-8s %s", "Command:", info.Cmdline),
		fmt.Sprintf("%-8s %s", "User:", info.User),
		fmt.Sprintf("%-8s %s", "Memory:", formatMemory(info.MemoryRSS)),
		fmt.Sprintf("%-8s %d (%s)", "Port:", entry.Port, entry.Protocol),
		fmt.Sprintf("%-8s %s", "Address:", entry.Address()),
		fmt.Sprintf("%-8s %s", "Uptime:", formatUptime(info.StartTime)),
	)

	return style.Render(content)
}

func formatParentPID(ppid int32) string {
	if ppid <= 0 {
		return "-"
	}
	return fmt.Sprintf("%d", ppid)
}
