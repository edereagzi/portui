package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	gprocess "github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

type mockManagedProcess struct {
	terminateErr error
	killErr      error
	runningSeq   []bool
	runningErrs  []error
	runningIdx   int

	terminateCalls int
	killCalls      int
}

func (m *mockManagedProcess) TerminateWithContext(ctx context.Context) error {
	m.terminateCalls++
	return m.terminateErr
}

func (m *mockManagedProcess) KillWithContext(ctx context.Context) error {
	m.killCalls++
	return m.killErr
}

func (m *mockManagedProcess) IsRunningWithContext(ctx context.Context) (bool, error) {
	err := error(nil)
	if m.runningIdx < len(m.runningErrs) {
		err = m.runningErrs[m.runningIdx]
	}

	if len(m.runningSeq) == 0 {
		m.runningIdx++
		return false, err
	}
	if m.runningIdx >= len(m.runningSeq) {
		m.runningIdx++
		return m.runningSeq[len(m.runningSeq)-1], err
	}
	v := m.runningSeq[m.runningIdx]
	m.runningIdx++
	return v, err
}

func TestGetInfoCurrentProcess(t *testing.T) {
	svc := NewProcessService()
	ctx := context.Background()

	info, err := svc.GetInfo(ctx, int32(os.Getpid()))
	if err != nil {
		t.Fatalf("GetInfo returned error: %v", err)
	}
	if info == nil {
		t.Fatal("GetInfo returned nil info")
	}
	if info.Name == "" {
		t.Fatal("expected process name to be non-empty")
	}
	if info.MemoryRSS == 0 {
		t.Fatal("expected memory RSS to be non-zero")
	}
}

func TestGetInfoInvalidPID(t *testing.T) {
	svc := NewProcessService()
	ctx := context.Background()

	info, err := svc.GetInfo(ctx, -1)
	if err == nil {
		t.Fatal("expected error for invalid PID")
	}
	if info != nil {
		t.Fatal("expected nil info for invalid PID")
	}
}

func TestGetInfoNonExistentPID(t *testing.T) {
	svc := NewProcessService()
	ctx := context.Background()

	info, err := svc.GetInfo(ctx, 99999999)
	if err == nil {
		t.Fatal("expected error for non-existent PID")
	}
	if info != nil {
		t.Fatal("expected nil info for non-existent PID")
	}
}

func TestKillNonExistent(t *testing.T) {
	svc := NewProcessService()
	ctx := context.Background()

	got := svc.Kill(ctx, listener.OwnerProcess{PID: 99999999, StartTime: listener.StartTimeAt(1)})
	if got.Kind != OutcomeAlreadyGone {
		t.Fatalf("expected already gone for a PID that doesn't exist, got %+v", got)
	}
}

func TestErrorMessagesFriendly(t *testing.T) {
	svc := NewProcessService()
	ctx := context.Background()

	_, err := svc.GetInfo(ctx, -1)
	if err == nil {
		t.Fatal("expected error for invalid PID")
	}

	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "invalid") && !strings.Contains(msg, "not found") && !strings.Contains(msg, "no such process") {
		t.Fatalf("expected user-friendly error message, got %q", err.Error())
	}
}

func TestKillUsesHardKillOnWindows(t *testing.T) {
	stubKillSeams(t, "windows")
	proc := &mockManagedProcess{}
	useManagedProcess(t, 4242, proc)

	got := NewProcessService().Kill(context.Background(), owner(4242))

	if got.Kind != OutcomeKilled {
		t.Fatalf("expected killed, got %+v", got)
	}
	if proc.terminateCalls != 0 {
		t.Fatalf("expected no terminate call on windows, got %d", proc.terminateCalls)
	}
	if proc.killCalls != 1 {
		t.Fatalf("expected exactly one kill call on windows, got %d", proc.killCalls)
	}
}

func TestKillRefusesWindowsSystemProcess(t *testing.T) {
	stubKillSeams(t, "windows")
	called := false
	newManagedProcess = func(pid int32) (managedProcess, error) {
		called = true
		return &mockManagedProcess{}, nil
	}

	got := NewProcessService().Kill(context.Background(), owner(4))

	if got.Kind != OutcomeRefused || got.Reason != RefusedSystemProcess {
		t.Fatalf("expected refused as system process, got %+v", got)
	}
	if called {
		t.Fatal("expected PID 4 refusal before process lookup")
	}
}

func TestKillUsesTerminateFirstOnUnix(t *testing.T) {
	stubKillSeams(t, "linux")
	proc := &mockManagedProcess{runningSeq: []bool{false}}
	useManagedProcess(t, 3131, proc)

	got := NewProcessService().Kill(context.Background(), owner(3131))

	if got.Kind != OutcomeKilled {
		t.Fatalf("expected killed, got %+v", got)
	}
	if proc.terminateCalls != 1 {
		t.Fatalf("expected terminate call on unix path, got %d", proc.terminateCalls)
	}
	if proc.killCalls != 0 {
		t.Fatalf("expected no force kill when process exits in grace period, got %d", proc.killCalls)
	}
}

func TestKillForceKillsAfterGracePeriodOnUnix(t *testing.T) {
	stubKillSeams(t, "darwin")
	proc := &mockManagedProcess{runningSeq: []bool{true}}
	useManagedProcess(t, 5151, proc)

	got := NewProcessService().Kill(context.Background(), owner(5151))

	if got.Kind != OutcomeKilled {
		t.Fatalf("expected killed, got %+v", got)
	}
	if proc.terminateCalls != 1 {
		t.Fatalf("expected terminate call on unix path, got %d", proc.terminateCalls)
	}
	if proc.killCalls != 1 {
		t.Fatalf("expected force kill after grace period, got %d", proc.killCalls)
	}
}

func TestKillPermissionErrorWhilePollingIsPermissionDenied(t *testing.T) {
	stubKillSeams(t, "linux")
	killGracePeriod = 50 * time.Millisecond
	proc := &mockManagedProcess{
		runningSeq:  []bool{true},
		runningErrs: []error{syscall.EPERM},
	}
	useManagedProcess(t, 6262, proc)

	got := NewProcessService().Kill(context.Background(), owner(6262))

	if got.Kind != OutcomePermissionDenied || !errors.Is(got.Err, syscall.EPERM) {
		t.Fatalf("expected permission denied carrying EPERM, got %+v", got)
	}
}

func TestKillNoSuchProcessOnSIGKILLAfterSIGTERMIsKilled(t *testing.T) {
	stubKillSeams(t, "darwin")
	proc := &mockManagedProcess{
		killErr:    os.ErrProcessDone,
		runningSeq: []bool{true},
	}
	useManagedProcess(t, 7272, proc)

	got := NewProcessService().Kill(context.Background(), owner(7272))

	if got.Kind != OutcomeKilled {
		t.Fatalf("expected killed when the process vanishes before SIGKILL, got %+v", got)
	}
	if proc.killCalls != 1 {
		t.Fatalf("expected final kill attempt once, got %d", proc.killCalls)
	}
}

func TestKillFirstSignalOutcomes(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name      string
		goos      string
		lookupErr error
		signalErr error
		wantKind  OutcomeKind
		wantErr   error
	}{
		{"lookup finds no process", "linux", gprocess.ErrorProcessNotRunning, nil, OutcomeAlreadyGone, nil},
		{"SIGTERM: process already finished", "linux", nil, os.ErrProcessDone, OutcomeAlreadyGone, nil},
		{"SIGTERM: not permitted", "darwin", nil, syscall.EPERM, OutcomePermissionDenied, syscall.EPERM},
		{"SIGTERM: unexpected error", "linux", nil, boom, OutcomeFailed, boom},
		{"Windows: PID vanished", "windows", nil, syscall.Errno(87), OutcomeAlreadyGone, nil},
		{"Windows: access denied", "windows", nil, os.ErrPermission, OutcomePermissionDenied, os.ErrPermission},
		{"Windows: unexpected error", "windows", nil, boom, OutcomeFailed, boom},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, tt.goos)
			proc := &mockManagedProcess{terminateErr: tt.signalErr, killErr: tt.signalErr}
			newManagedProcess = func(int32) (managedProcess, error) {
				if tt.lookupErr != nil {
					return nil, tt.lookupErr
				}
				return proc, nil
			}

			got := NewProcessService().Kill(context.Background(), owner(8383))

			if got.Kind != tt.wantKind {
				t.Fatalf("expected kind %d, got %+v", tt.wantKind, got)
			}
			if tt.wantErr != nil && !errors.Is(got.Err, tt.wantErr) {
				t.Fatalf("expected outcome to carry %v, got %v", tt.wantErr, got.Err)
			}
			if got.Kind == OutcomeAlreadyGone && got.PIDReused {
				t.Fatal("expected PID reuse flag unset")
			}
		})
	}
}

func TestKillSIGKILLNotPermittedIsPermissionDenied(t *testing.T) {
	stubKillSeams(t, "linux")
	proc := &mockManagedProcess{killErr: syscall.EPERM, runningSeq: []bool{true}}
	useManagedProcess(t, 9494, proc)

	got := NewProcessService().Kill(context.Background(), owner(9494))

	if got.Kind != OutcomePermissionDenied {
		t.Fatalf("expected permission denied, got %+v", got)
	}
}

func TestKillCancelledDuringGracePeriodFails(t *testing.T) {
	stubKillSeams(t, "linux")
	killGracePeriod = time.Hour
	proc := &mockManagedProcess{runningSeq: []bool{true}}
	useManagedProcess(t, 9595, proc)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	got := NewProcessService().Kill(ctx, owner(9595))

	if got.Kind != OutcomeFailed || !errors.Is(got.Err, context.DeadlineExceeded) {
		t.Fatalf("expected failed with the context error, got %+v", got)
	}
	if proc.killCalls != 0 {
		t.Fatalf("expected no SIGKILL after cancellation, got %d", proc.killCalls)
	}
}

func TestGetInfoNonExistentPIDIsGone(t *testing.T) {
	_, err := NewProcessService().GetInfo(context.Background(), 99999999)
	if err == nil {
		t.Fatal("expected error for non-existent PID")
	}
	if Classify(err) != ClassGone || !errors.Is(err, ErrGone) {
		t.Fatalf("expected the error to be classified as gone, got %v", err)
	}
}

func TestKillProcessGoneAtFirstSignalIsAlreadyGone(t *testing.T) {
	stubKillSeams(t, "linux")
	proc := &mockManagedProcess{terminateErr: os.ErrProcessDone}
	useManagedProcess(t, 2020, proc)

	got := NewProcessService().Kill(context.Background(), owner(2020))

	if got.Kind != OutcomeAlreadyGone || got.PIDReused {
		t.Fatalf("expected already gone without PID reuse, got %+v", got)
	}
	if proc.killCalls != 0 {
		t.Fatalf("expected no SIGKILL for a process that is already gone, got %d", proc.killCalls)
	}
}

func owner(pid int32) listener.OwnerProcess {
	return listener.OwnerProcess{PID: pid, StartTime: listener.StartTimeAt(1_700_000_000_000)}
}

// stubKillSeams sets the OS and shrinks the grace period for one test.
func stubKillSeams(t *testing.T, goos string) {
	t.Helper()
	origNewManagedProcess := newManagedProcess
	origGOOS := currentGOOS
	origKillGracePeriod := killGracePeriod
	origKillPollInterval := killPollInterval
	t.Cleanup(func() {
		newManagedProcess = origNewManagedProcess
		currentGOOS = origGOOS
		killGracePeriod = origKillGracePeriod
		killPollInterval = origKillPollInterval
	})
	currentGOOS = goos
	killGracePeriod = 5 * time.Millisecond
	killPollInterval = 1 * time.Millisecond
}

// useManagedProcess makes proc the process behind pid; any other PID fails
// the test.
func useManagedProcess(t *testing.T, pid int32, proc managedProcess) {
	t.Helper()
	newManagedProcess = func(got int32) (managedProcess, error) {
		if got != pid {
			t.Errorf("unexpected pid %d", got)
			return nil, fmt.Errorf("unexpected pid %d", got)
		}
		return proc, nil
	}
}
