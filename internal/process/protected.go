package process

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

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

// IsSystemProcess reports whether pid is the Windows system process on goos.
// portui neither kills it nor shows its details.
func IsSystemProcess(goos string, pid int32) bool {
	return goos == "windows" && pid == windowsSystemPID
}

// initPID is the Unix init process (launchd, systemd), the root of every
// process's ancestor chain. The kernel never hands its PID to another
// process, so the PID alone identifies it.
const initPID = 1

// CheckKill is the one check that decides, before any signal, whether portui
// refuses to kill target: a Protected Process (one of portui's ancestors, a
// Docker port forwarder, the Windows system process), or an Owner Process
// whose start time the scan couldn't read. When refused is true, outcome is
// what Kill returns for target. There is no override.
//
// The first call starts reading portui's ancestor chain (unless WarmUp
// already did); later calls reuse it. CheckKill waits for the chain no
// longer than ctx allows: if ctx ends first, the check fails and is reported
// as refused, so nothing is signaled. PID 1 is refused on Unix without the
// chain.
func (s *GopsutilProcessService) CheckKill(ctx context.Context, target Target) (outcome Outcome, refused bool) {
	owner := target.Owner
	switch {
	case owner.PID <= 0:
		return Failed(fmt.Errorf("invalid PID %d", owner.PID)), true
	case IsSystemProcess(currentGOOS, owner.PID):
		return Refused(RefusedSystemProcess), true
	case currentGOOS != "windows" && owner.PID == initPID:
		return Refused(RefusedAncestor), true
	}
	if reason, ok := dockerReason(target.Name); ok {
		return Refused(reason), true
	}
	if !owner.StartTime.Known() {
		return unverifiable(owner), true
	}
	ancestors, err := s.ancestorChain(ctx)
	if err != nil {
		return Failed(fmt.Errorf("read portui's ancestors: %w", err)), true
	}
	if ancestors[owner] {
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

// ancestorWalkTimeout bounds reading portui's ancestor chain.
const ancestorWalkTimeout = 5 * time.Second

// WarmUp starts reading portui's ancestor chain in the background, so the
// first CheckKill doesn't have to wait for it. It returns at once.
func (s *GopsutilProcessService) WarmUp() {
	s.startAncestorWalk()
}

// startAncestorWalk reads portui's ancestor chain in the background, once per
// service. Ancestors outlive portui (or are gone), so one read per run is
// enough. The read has its own deadline rather than a caller's, so a caller
// giving up doesn't cut the one read short.
func (s *GopsutilProcessService) startAncestorWalk() {
	s.ancestorsOnce.Do(func() {
		read := readAncestors
		s.ancestorsRead = make(chan struct{})
		go func() {
			defer close(s.ancestorsRead)
			ctx, cancel := context.WithTimeout(context.Background(), ancestorWalkTimeout)
			defer cancel()
			s.ancestors = read(ctx)
		}()
	})
}

// ancestorChain returns portui's ancestor chain, waiting for it to be read
// no longer than ctx allows.
func (s *GopsutilProcessService) ancestorChain(ctx context.Context) (ancestry, error) {
	s.startAncestorWalk()
	select {
	case <-s.ancestorsRead:
		return s.ancestors, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// walkAncestors follows portui's parent chain, identifying each parent by PID
// and start time. It stops when ctx ends, at the first parent it can't read,
// at a PID it has already seen (a cycle), and at a parent that started after
// its child: on Windows parents aren't re-assigned, so a parent PID may
// already belong to a newer process. CheckKill refuses PID 1 on Unix by
// itself, so the chain doesn't need to reach it.
func walkAncestors(ctx context.Context) ancestry {
	chain := ancestry{}
	pid := selfPID()
	seen := map[int32]bool{}
	childStart := int64(-1)
	for pid > 0 && !seen[pid] && ctx.Err() == nil {
		seen[pid] = true
		p, started, err := openFresh(ctx, pid)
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
	return chain
}
