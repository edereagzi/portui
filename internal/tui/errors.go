package tui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/process"
)

var currentErrorsGOOS = runtime.GOOS

func elevatedPrivilegesHint() string {
	if currentErrorsGOOS == "windows" {
		return "Try running as Administrator."
	}
	return "Try running with sudo."
}

// isPermissionDeniedMessage recognizes a permission error in a scan error's
// text. Scan errors aren't typed yet; process errors go through
// process.Classify instead.
func isPermissionDeniedMessage(msg string) bool {
	return strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "not permitted") ||
		strings.Contains(msg, "access is denied")
}

func formatScanStatus(err error, staleCount int) string {
	if err == nil {
		return fmt.Sprintf("%d ports", staleCount)
	}

	msg := strings.ToLower(err.Error())
	switch {
	case isPermissionDeniedMessage(msg):
		return fmt.Sprintf("⚠ Scan failed (permission denied) — %d ports (stale). %s", staleCount, elevatedPrivilegesHint())
	case strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "timeout"):
		return fmt.Sprintf("⚠ Scan timed out — %d ports (stale). Press r to retry.", staleCount)
	case strings.Contains(msg, "executable file not found") && strings.Contains(msg, "lsof"):
		return fmt.Sprintf("⚠ Scan failed (lsof not found) — %d ports (stale). Install lsof and retry.", staleCount)
	default:
		return fmt.Sprintf("⚠ Scan failed — %d ports (stale). Press r to retry.", staleCount)
	}
}

// formatKillOutcome turns the outcome of killing entry's Owner Process into
// a status message, and reports whether it is an error.
func formatKillOutcome(entry listener.Listener, outcome process.Outcome) (string, bool) {
	who := fmt.Sprintf("%s (PID %d)", entry.ProcessName, entry.PID)
	switch outcome.Kind {
	case process.OutcomeKilled:
		return fmt.Sprintf("✓ Killed %s", who), false
	case process.OutcomeAlreadyGone:
		if outcome.PIDReused {
			return fmt.Sprintf("✗ PID %d now belongs to another process; nothing was killed", entry.PID), true
		}
		return fmt.Sprintf("%s was already gone; nothing was killed", who), false
	case process.OutcomePermissionDenied:
		return fmt.Sprintf("✗ Permission denied killing %s. %s", who, elevatedPrivilegesHint()), true
	case process.OutcomeRefused:
		return fmt.Sprintf("✗ Refused to kill %s: %s.", who, outcome.Reason), true
	default:
		return fmt.Sprintf("✗ Kill failed for %s: %v. Try again with r then x.", who, outcome.Err), true
	}
}

// formatProcessInfoFailure describes a failed read of entry's process
// details, classified the same way as kills.
func formatProcessInfoFailure(entry *listener.Listener, err error) string {
	who := "the process"
	if entry != nil {
		who = fmt.Sprintf("%s (PID %d)", entry.ProcessName, entry.PID)
	}
	switch process.Classify(err) {
	case process.ClassGone:
		return fmt.Sprintf("✗ %s is already gone.", who)
	case process.ClassPermissionDenied:
		return fmt.Sprintf("✗ Permission denied reading process info for %s. %s", who, elevatedPrivilegesHint())
	default:
		return fmt.Sprintf("✗ Failed to read process info for %s: %s.", who, err)
	}
}

func formatUnkillableEntryInfo(entry *listener.Listener) string {
	if entry == nil {
		return "✗ Process details are not available for this entry."
	}
	if currentErrorsGOOS == "windows" && (entry.PID == 0 || entry.PID == 4) {
		return fmt.Sprintf("✗ Process details unavailable on Windows for PID %d listener.", entry.PID)
	}
	if entry.PID <= 0 {
		return fmt.Sprintf("✗ Process details unavailable for PID %d.", entry.PID)
	}
	return "✗ Process details are not available for this entry."
}
