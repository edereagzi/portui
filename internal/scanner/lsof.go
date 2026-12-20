package scanner

import (
	"context"
	"os/exec"

	"github.com/edereagzi/portui/internal/listener"
)

// runLsof lists listening TCP sockets with lsof; tests swap it.
var runLsof = func(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "lsof", "+c", "0", "-nP", "-iTCP", "-sTCP:LISTEN").Output()
}

// LsofScanner scans with lsof. It is the macOS fallback strategy.
type LsofScanner struct{}

func (s *LsofScanner) Scan(ctx context.Context) ([]listener.Listener, error) {
	output, err := runLsof(ctx)
	if err != nil {
		return nil, err
	}

	entries := parseLsofOutput(output)
	if entries == nil {
		return []listener.Listener{}, nil
	}

	startTimes := make(map[int32]listener.StartTime)
	for i := range entries {
		pid := entries[i].PID
		st, ok := startTimes[pid]
		if !ok {
			st = startTimeOf(newProcess(pid))
			startTimes[pid] = st
		}
		entries[i].StartTime = st
	}
	return entries, nil
}
