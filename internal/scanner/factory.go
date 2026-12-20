package scanner

import (
	"context"
	"runtime"
	"sync"

	"github.com/edereagzi/portui/internal/listener"
)

// Scanner scans the system for Listeners.
type Scanner interface {
	Scan(ctx context.Context) ([]listener.Listener, error)
}

// goos is the OS NewScanner builds for; tests swap it.
var goos = runtime.GOOS

var newGopsutilScanner = func() Scanner {
	return &GopsutilScanner{}
}

var newLsofScanner = func() Scanner {
	return nil
}

// NewScanner returns the scanner for the current OS. It does no I/O.
func NewScanner() Scanner {
	primary := newGopsutilScanner()
	if goos != "darwin" {
		return primary
	}
	lsof := newLsofScanner()
	if lsof == nil {
		return primary
	}
	return &adaptiveScanner{preferred: primary, fallback: lsof}
}

// adaptiveScanner picks between two strategies on every scan. It tries the
// preferred strategy first and falls back to the other one in the same scan
// when the result is unusable; a fallback that works becomes preferred.
type adaptiveScanner struct {
	mu        sync.Mutex
	preferred Scanner
	fallback  Scanner
}

func (s *adaptiveScanner) Scan(ctx context.Context) ([]listener.Listener, error) {
	s.mu.Lock()
	preferred, fallback := s.preferred, s.fallback
	s.mu.Unlock()

	entries, err := preferred.Scan(ctx)
	if usable(entries, err) {
		return entries, nil
	}

	fallbackEntries, fallbackErr := fallback.Scan(ctx)
	if usable(fallbackEntries, fallbackErr) {
		// Assign rather than toggle, so concurrent scans agree on the outcome.
		s.mu.Lock()
		s.preferred, s.fallback = fallback, preferred
		s.mu.Unlock()
		return fallbackEntries, nil
	}

	// Both unusable: the preferred strategy stays, and its result wins unless it errored.
	if err != nil && fallbackErr == nil {
		return fallbackEntries, nil
	}
	return entries, err
}

// usable reports whether a scan result has at least one Listener with a known Owner Process.
func usable(entries []listener.Listener, err error) bool {
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.PID != 0 {
			return true
		}
	}
	return false
}
