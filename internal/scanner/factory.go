package scanner

import (
	"context"
	"runtime"
	"sync"

	"github.com/edereagzi/portui/internal/types"
)

// goos is the OS NewScanner builds for; tests swap it.
var goos = runtime.GOOS

var newGopsutilScanner = func() types.PortScanner {
	return &GopsutilScanner{}
}

var newLsofScanner = func() types.PortScanner {
	return nil
}

// NewScanner returns the scanner for the current OS. It does no I/O.
func NewScanner() types.PortScanner {
	primary := newGopsutilScanner()
	if goos != "darwin" {
		return primary
	}
	lsof := newLsofScanner()
	if lsof == nil {
		return primary
	}
	return &adaptiveScanner{strategies: [2]types.PortScanner{primary, lsof}}
}

// adaptiveScanner picks between two strategies on every scan. It tries the
// preferred strategy first and falls back to the other one in the same scan
// when the result is unusable; a fallback that works becomes preferred.
type adaptiveScanner struct {
	strategies [2]types.PortScanner

	mu        sync.Mutex
	preferred int
}

func (s *adaptiveScanner) Scan(ctx context.Context) ([]types.PortEntry, error) {
	s.mu.Lock()
	first := s.preferred
	s.mu.Unlock()
	second := 1 - first

	entries, err := s.strategies[first].Scan(ctx)
	if usable(entries, err) {
		return entries, nil
	}

	otherEntries, otherErr := s.strategies[second].Scan(ctx)
	if usable(otherEntries, otherErr) {
		s.mu.Lock()
		s.preferred = second
		s.mu.Unlock()
		return otherEntries, nil
	}

	// Both unusable: the preferred strategy stays, and its result wins unless it errored.
	if err != nil && otherErr == nil {
		return otherEntries, nil
	}
	return entries, err
}

// usable reports whether a scan result has at least one Listener with a known Owner Process.
func usable(entries []types.PortEntry, err error) bool {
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
