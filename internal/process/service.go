package process

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	gprocess "github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

func init() {
	// On Linux the library derives start times from the boot time, which
	// inside containers it recomputes from uptime on every call, so it
	// drifts. Reading it once per run keeps start times of the same process
	// equal across reads: the start time a scan records and the ones a kill
	// reads before each signal. Anything that reads start times (the
	// scanners too) imports this package, so this runs before any read.
	gprocess.EnableBootTimeCache(true)
}

var killGracePeriod = 3 * time.Second
var killPollInterval = 200 * time.Millisecond
var currentGOOS = runtime.GOOS

// Info holds details about a running process.
type Info struct {
	PID       int32
	Name      string
	Cmdline   string
	User      string
	MemoryRSS uint64
	StartTime listener.StartTime
	ParentPID int32
}

// Service provides process information and management. A GetInfo error can
// be told apart with Classify (or errors.Is with ErrGone and
// ErrPermissionDenied).
type Service interface {
	GetInfo(ctx context.Context, pid int32) (*Info, error)
	// CheckKill reports whether Kill would end without sending a signal
	// because the target is a Protected Process or its identity can't be
	// verified. When refused is true, outcome is what Kill would return.
	CheckKill(ctx context.Context, target Target) (outcome Outcome, refused bool)
	// Kill stops the target's Owner Process and returns exactly one outcome.
	// It runs CheckKill first.
	Kill(ctx context.Context, target Target) Outcome
}

// managedProcess is a handle on one PID. Like the library's, a handle reads
// the start time once and keeps it, so every identity check opens a new one.
type managedProcess interface {
	CreateTimeWithContext(ctx context.Context) (int64, error)
	PpidWithContext(ctx context.Context) (int32, error)
	TerminateWithContext(ctx context.Context) error
	KillWithContext(ctx context.Context) error
}

// newManagedProcess opens a new handle on pid. It fails with an error that
// Classify reports as ClassGone when nothing runs under pid.
var newManagedProcess = func(pid int32) (managedProcess, error) {
	return gprocess.NewProcess(pid)
}

type GopsutilProcessService struct {
	ancestorsOnce sync.Once
	// ancestorsRead is closed once ancestors holds portui's ancestor chain.
	ancestorsRead chan struct{}
	ancestors     ancestry
}

func NewProcessService() *GopsutilProcessService {
	return &GopsutilProcessService{}
}

func (s *GopsutilProcessService) GetInfo(ctx context.Context, pid int32) (*Info, error) {
	if pid <= 0 {
		return nil, fmt.Errorf("invalid PID %d", pid)
	}

	p, err := gprocess.NewProcessWithContext(ctx, pid)
	if err != nil {
		return nil, fmt.Errorf("read process %d: %w", pid, classified(err))
	}

	info := &Info{PID: pid}

	if name, err := p.NameWithContext(ctx); err == nil {
		info.Name = name
	}
	if cmdline, err := p.CmdlineWithContext(ctx); err == nil {
		info.Cmdline = cmdline
	}
	if username, err := p.UsernameWithContext(ctx); err == nil {
		info.User = username
	}
	if memInfo, err := p.MemoryInfoWithContext(ctx); err == nil && memInfo != nil {
		info.MemoryRSS = memInfo.RSS
	}
	if createTime, err := p.CreateTimeWithContext(ctx); err == nil {
		info.StartTime = listener.StartTimeAt(createTime)
	}
	if parentPID, err := p.PpidWithContext(ctx); err == nil {
		info.ParentPID = parentPID
	}

	return info, nil
}

// Kill stops the Owner Process and reports how that ended. It refuses, with no
// override, whatever CheckKill refuses. On Unix it sends SIGTERM, waits up to
// the grace period for the process to exit, then sends SIGKILL; on Windows it
// terminates the process at once.
//
// Before every signal, and on every poll during the grace period, Kill checks
// that the PID still has the recorded start time, read fresh from the OS. A
// PID that is gone or belongs to another process is never signaled. An Owner
// Process with an unknown start time is not signaled at all.
func (s *GopsutilProcessService) Kill(ctx context.Context, target Target) Outcome {
	if outcome, refused := s.CheckKill(ctx, target); refused {
		return outcome
	}
	owner := target.Owner

	p, err := openOwner(ctx, owner)
	if err != nil {
		return beforeFirstSignal(err)
	}

	if currentGOOS == "windows" {
		if err := p.KillWithContext(ctx); err != nil {
			return beforeFirstSignal(err)
		}
		return Killed()
	}

	if err := p.TerminateWithContext(ctx); err != nil {
		return beforeFirstSignal(err)
	}

	deadline := time.After(killGracePeriod)
	ticker := time.NewTicker(killPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return Failed(ctx.Err())
		case <-deadline:
			p, err := openOwner(ctx, owner)
			if err != nil {
				return afterTerminate(err)
			}
			if err := p.KillWithContext(ctx); err != nil {
				if ended, _ := ownerEnded(err); ended {
					return Killed()
				}
				return signalFailed(err)
			}
			return Killed()
		case <-ticker.C:
			if _, err := openOwner(ctx, owner); err != nil {
				return afterTerminate(err)
			}
		}
	}
}

// errPIDReused means the PID now belongs to a process other than the Owner
// Process.
var errPIDReused = errors.New("PID belongs to another process")

// openOwner opens a new handle on the Owner Process's PID and checks that the
// PID still has the recorded start time. It fails with errPIDReused when the
// start time differs, and with an error Classify reports as ClassGone when
// the PID is gone.
func openOwner(ctx context.Context, owner listener.OwnerProcess) (managedProcess, error) {
	p, started, err := openFresh(ctx, owner.PID)
	if err != nil {
		return nil, err
	}
	if started != owner.StartTime.UnixMilli() {
		return nil, errPIDReused
	}
	return p, nil
}

// openFresh opens a new handle on pid and reads the start time through it.
// Every identity check goes through here and never reuses an earlier handle:
// the library caches the start time on the handle, so an old handle would
// never notice the PID changing hands.
func openFresh(ctx context.Context, pid int32) (managedProcess, int64, error) {
	p, err := newManagedProcess(pid)
	if err != nil {
		return nil, 0, err
	}
	started, err := p.CreateTimeWithContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	return p, started, nil
}

// unverifiable is the outcome of a kill whose recorded start time is
// unknown: without it portui can't tell the Owner Process from a stranger
// that reused its PID, so it sends no signal.
func unverifiable(owner listener.OwnerProcess) Outcome {
	if owner.StartTime.Reason() == listener.UnknownPermissionDenied {
		return PermissionDenied(fmt.Errorf("read start time of PID %d: %w", owner.PID, ErrPermissionDenied))
	}
	return Refused(RefusedIdentityUnverifiable)
}

// ownerEnded reports whether err means the Owner Process no longer runs
// under its PID: the PID is gone or, with pidReused, belongs to another
// process.
func ownerEnded(err error) (ended, pidReused bool) {
	if errors.Is(err, errPIDReused) {
		return true, true
	}
	return Classify(err) == ClassGone, false
}

// signalFailed is the outcome of a signal the OS rejected for a reason other
// than the process being gone.
func signalFailed(err error) Outcome {
	if Classify(err) == ClassPermissionDenied {
		return PermissionDenied(err)
	}
	return Failed(err)
}

// beforeFirstSignal turns an error met before the process was signaled into
// an outcome: a process gone by then was already gone, and nothing was sent
// to a PID that changed hands.
func beforeFirstSignal(err error) Outcome {
	if ended, pidReused := ownerEnded(err); ended {
		return AlreadyGone(pidReused)
	}
	return signalFailed(err)
}

// afterTerminate turns an error from an identity check after SIGTERM
// succeeded into an outcome. A process gone by then, or whose PID changed
// hands, was killed. Any other error, permission denied included, is a
// failure: SIGTERM was just allowed, so retrying with more privileges isn't
// the fix, and no SIGKILL goes to a PID whose identity can't be checked.
func afterTerminate(err error) Outcome {
	if ended, _ := ownerEnded(err); ended {
		return Killed()
	}
	return Failed(err)
}
