package process

import (
	"context"
	"fmt"
	"runtime"
	"time"

	gprocess "github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

var killGracePeriod = 3 * time.Second
var killPollInterval = 200 * time.Millisecond
var currentGOOS = runtime.GOOS

// Info holds details about a running process.
type Info struct {
	PID        int32
	Name       string
	Cmdline    string
	User       string
	MemoryRSS  uint64
	CreateTime int64
	ParentPID  int32
}

// Service provides process information and management. A GetInfo error can
// be told apart with Classify (or errors.Is with ErrGone and
// ErrPermissionDenied).
type Service interface {
	GetInfo(ctx context.Context, pid int32) (*Info, error)
	// Kill stops the Owner Process and returns exactly one outcome.
	Kill(ctx context.Context, owner listener.OwnerProcess) Outcome
}

type managedProcess interface {
	TerminateWithContext(ctx context.Context) error
	KillWithContext(ctx context.Context) error
	IsRunningWithContext(ctx context.Context) (bool, error)
}

var newManagedProcess = func(pid int32) (managedProcess, error) {
	return gprocess.NewProcess(pid)
}

type GopsutilProcessService struct{}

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
		info.CreateTime = createTime
	}
	if parentPID, err := p.PpidWithContext(ctx); err == nil {
		info.ParentPID = parentPID
	}

	return info, nil
}

// Kill stops the Owner Process and reports how that ended. On Unix it sends
// SIGTERM, waits up to the grace period for the process to exit, then sends
// SIGKILL; on Windows it terminates the process at once.
func (s *GopsutilProcessService) Kill(ctx context.Context, owner listener.OwnerProcess) Outcome {
	pid := owner.PID
	if pid <= 0 {
		return Failed(fmt.Errorf("invalid PID %d", pid))
	}
	if currentGOOS == "windows" && pid == 4 {
		return Refused(RefusedSystemProcess)
	}

	p, err := newManagedProcess(pid)
	if err != nil {
		return firstSignalFailure(err)
	}

	if currentGOOS == "windows" {
		if err := p.KillWithContext(ctx); err != nil {
			return firstSignalFailure(err)
		}
		return Killed()
	}

	if err := p.TerminateWithContext(ctx); err != nil {
		return firstSignalFailure(err)
	}

	deadline := time.After(killGracePeriod)
	ticker := time.NewTicker(killPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return Failed(ctx.Err())
		case <-deadline:
			running, err := p.IsRunningWithContext(ctx)
			if err != nil {
				return afterTerminateFailure(err)
			}
			if running {
				if err := p.KillWithContext(ctx); err != nil {
					return afterTerminateFailure(err)
				}
			}
			return Killed()
		case <-ticker.C:
			running, err := p.IsRunningWithContext(ctx)
			if err != nil {
				return afterTerminateFailure(err)
			}
			if !running {
				return Killed()
			}
		}
	}
}

// firstSignalFailure turns an error met before the process was signaled into
// an outcome: a process gone by then was already gone.
func firstSignalFailure(err error) Outcome {
	switch Classify(err) {
	case ClassGone:
		return AlreadyGone(false)
	case ClassPermissionDenied:
		return PermissionDenied(err)
	default:
		return Failed(err)
	}
}

// afterTerminateFailure turns an error met after SIGTERM succeeded into an
// outcome: a process gone by then was killed.
func afterTerminateFailure(err error) Outcome {
	switch Classify(err) {
	case ClassGone:
		return Killed()
	case ClassPermissionDenied:
		return PermissionDenied(err)
	default:
		return Failed(err)
	}
}
