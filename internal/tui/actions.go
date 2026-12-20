package tui

import (
	"runtime"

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

// confirmKillPrompt is the Kill Impact overlay's prompt while it waits for
// the user to decide.
const confirmKillPrompt = "[y]es / [n]o"
