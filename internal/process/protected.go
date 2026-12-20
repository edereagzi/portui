package process

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/edereagzi/portui/internal/listener"
)

// Target is the Owner Process a kill is aimed at, as a scan saw it: its
// identity and the process name the scan reported.
type Target struct {
	Owner listener.OwnerProcess
	// Name is the process name from the scan. Protected Process rules match
	// on it rather than on a fresh read, which on macOS can come back
	// shortened or not at all.
	Name string
}

// TargetOf returns the kill target for the Owner Process holding l.
func TargetOf(l listener.Listener) Target {
	return Target{Owner: l.Owner(), Name: l.ProcessName}
}

// windowsSystemPID is the Windows system process.
const windowsSystemPID = 4

// CheckKill is the one check that decides, before any signal, whether portui
// refuses to kill target: a Protected Process (one of portui's ancestors, a
// Docker port forwarder, the Windows system process), or an Owner Process
// whose start time the scan couldn't read. When refused is true, outcome is
// what Kill returns for target. There is no override.
//
// The first call reads portui's ancestor chain; later calls reuse it.
func (s *GopsutilProcessService) CheckKill(ctx context.Context, target Target) (outcome Outcome, refused bool) {
	owner := target.Owner
	switch {
	case owner.PID <= 0:
		return Failed(fmt.Errorf("invalid PID %d", owner.PID)), true
	case currentGOOS == "windows" && owner.PID == windowsSystemPID:
		return Refused(RefusedSystemProcess), true
	}
	if reason, ok := dockerReason(target.Name); ok {
		return Refused(reason), true
	}
	if !owner.StartTime.Known() {
		return unverifiable(owner), true
	}
	if s.ancestorChain(ctx)[owner] {
		return Refused(RefusedAncestor), true
	}
	return Outcome{}, false
}

// dockerProcesses are Docker's port forwarders, by lowercased name.
var dockerProcesses = map[string]RefusalReason{
	"com.docker.backend": RefusedDockerDesktop,
	"docker-proxy":       RefusedDockerForwarder,
	"rootlesskit":        RefusedRootlessDocker,
}

// dockerReason matches a scanned process name against Docker's port
// forwarders, ignoring case and a Windows .exe suffix.
func dockerReason(name string) (RefusalReason, bool) {
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	reason, ok := dockerProcesses[name]
	return reason, ok
}

// ancestry is portui's ancestor chain, by Owner Process identity.
type ancestry map[listener.OwnerProcess]bool

// readAncestors reads portui's ancestor chain; tests swap it.
var readAncestors = walkAncestors

// selfPID is the PID portui runs under; tests swap it.
var selfPID = func() int32 { return int32(os.Getpid()) }

// ancestorChain returns portui's ancestor chain, reading it on first use.
// Ancestors outlive portui (or are gone), so one read per run is enough.
func (s *GopsutilProcessService) ancestorChain(ctx context.Context) ancestry {
	s.ancestorsOnce.Do(func() {
		s.ancestors = readAncestors(context.WithoutCancel(ctx))
	})
	return s.ancestors
}

// walkAncestors follows portui's parent chain, identifying each parent by PID
// and start time. It stops at the first parent it can't read, at a PID it has
// already seen (a cycle), and at a parent that started after its child: on
// Windows parents aren't re-assigned, so a parent PID may already belong to a
// newer process. On Unix PID 1 is always part of the chain, even when the
// walk can't reach it.
func walkAncestors(ctx context.Context) ancestry {
	chain := ancestry{}
	pid := selfPID()
	seen := map[int32]bool{}
	childStart := int64(-1)
	for pid > 0 && !seen[pid] {
		seen[pid] = true
		p, err := newManagedProcess(pid)
		if err != nil {
			break
		}
		started, err := p.CreateTimeWithContext(ctx)
		if err != nil || (childStart >= 0 && started > childStart) {
			break
		}
		if childStart >= 0 {
			chain[listener.OwnerProcess{PID: pid, StartTime: listener.StartTimeAt(started)}] = true
		}
		parent, err := p.PpidWithContext(ctx)
		if err != nil {
			break
		}
		pid, childStart = parent, started
	}
	if currentGOOS != "windows" {
		if init, ok := readOwner(ctx, 1); ok {
			chain[init] = true
		}
	}
	return chain
}

// readOwner reads the identity of the process running under pid.
func readOwner(ctx context.Context, pid int32) (listener.OwnerProcess, bool) {
	p, err := newManagedProcess(pid)
	if err != nil {
		return listener.OwnerProcess{}, false
	}
	started, err := p.CreateTimeWithContext(ctx)
	if err != nil {
		return listener.OwnerProcess{}, false
	}
	return listener.OwnerProcess{PID: pid, StartTime: listener.StartTimeAt(started)}, true
}
