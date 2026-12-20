package process

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	gprocess "github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

// recordedStart is the start time the scan recorded for the Owner Process
// in these tests.
const recordedStart int64 = 1_700_000_000_000

// fakeProcess is the OS's view of one PID over the course of a kill. Like the
// library, a handle reads the start time when it is opened and keeps it, so
// only a freshly opened handle sees the PID die or change hands. opens[i] is
// what the i-th handle sees; the last entry repeats. Signals reach the PID,
// whichever handle sends them.
type fakeProcess struct {
	opens        []fakeOpen
	terminateErr error
	killErr      error

	opened         int
	terminateCalls int
	killCalls      int
}

// fakeOpen is what one handle sees when it is opened.
type fakeOpen struct {
	startTime int64
	ppid      int32
	openErr   error
	readErr   error
}

var (
	// sameProcess: the PID still belongs to the Owner Process.
	sameProcess = fakeOpen{startTime: recordedStart}
	// reusedPID: the PID now belongs to a process that started later.
	reusedPID = fakeOpen{startTime: recordedStart + 5_000}
	// goneProcess: nothing runs under the PID.
	goneProcess = fakeOpen{openErr: gprocess.ErrorProcessNotRunning}
)

func (f *fakeProcess) open() (managedProcess, error) {
	o := sameProcess
	if len(f.opens) > 0 {
		o = f.opens[min(f.opened, len(f.opens)-1)]
	}
	f.opened++
	if o.openErr != nil {
		return nil, o.openErr
	}
	return &fakeHandle{proc: f, startTime: o.startTime, ppid: o.ppid, readErr: o.readErr}, nil
}

type fakeHandle struct {
	proc      *fakeProcess
	startTime int64
	ppid      int32
	readErr   error
}

func (h *fakeHandle) CreateTimeWithContext(context.Context) (int64, error) {
	return h.startTime, h.readErr
}

func (h *fakeHandle) PpidWithContext(context.Context) (int32, error) {
	return h.ppid, h.readErr
}

func (h *fakeHandle) TerminateWithContext(context.Context) error {
	h.proc.terminateCalls++
	return h.proc.terminateErr
}

func (h *fakeHandle) KillWithContext(context.Context) error {
	h.proc.killCalls++
	return h.proc.killErr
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

	got := svc.Kill(ctx, Target{Owner: listener.OwnerProcess{PID: 99999999, StartTime: listener.StartTimeAt(1)}})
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
	proc := &fakeProcess{}
	useManagedProcess(t, 4242, proc)

	got := NewProcessService().Kill(context.Background(), target(4242))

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
		return (&fakeProcess{}).open()
	}

	got := NewProcessService().Kill(context.Background(), target(4))

	if got.Kind != OutcomeRefused || got.Reason != RefusedSystemProcess {
		t.Fatalf("expected refused as system process, got %+v", got)
	}
	if called {
		t.Fatal("expected PID 4 refusal before process lookup")
	}
}

func TestKillUsesTerminateFirstOnUnix(t *testing.T) {
	stubKillSeams(t, "linux")
	proc := &fakeProcess{opens: []fakeOpen{sameProcess, goneProcess}}
	useManagedProcess(t, 3131, proc)

	got := NewProcessService().Kill(context.Background(), target(3131))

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
	proc := &fakeProcess{}
	useManagedProcess(t, 5151, proc)

	got := NewProcessService().Kill(context.Background(), target(5151))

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

func TestKillPermissionErrorCheckingIdentityAfterSIGTERMFailsWithoutSIGKILL(t *testing.T) {
	denied := fakeOpen{startTime: recordedStart, readErr: syscall.EPERM}
	tests := []struct {
		name         string
		pollInterval time.Duration
	}{
		{"on a grace-period poll", time.Millisecond},
		{"right before SIGKILL", time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, "linux")
			killPollInterval = tt.pollInterval
			proc := &fakeProcess{opens: []fakeOpen{sameProcess, denied}}
			useManagedProcess(t, 6262, proc)

			got := NewProcessService().Kill(context.Background(), target(6262))

			if got.Kind != OutcomeFailed || !errors.Is(got.Err, syscall.EPERM) {
				t.Fatalf("expected failed carrying EPERM, got %+v", got)
			}
			if proc.terminateCalls != 1 || proc.killCalls != 0 {
				t.Fatalf("expected one SIGTERM and no SIGKILL, got %d and %d", proc.terminateCalls, proc.killCalls)
			}
		})
	}
}

func TestKillNoSuchProcessOnSIGKILLAfterSIGTERMIsKilled(t *testing.T) {
	stubKillSeams(t, "darwin")
	proc := &fakeProcess{killErr: os.ErrProcessDone}
	useManagedProcess(t, 7272, proc)

	got := NewProcessService().Kill(context.Background(), target(7272))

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
			proc := &fakeProcess{terminateErr: tt.signalErr, killErr: tt.signalErr}
			if tt.lookupErr != nil {
				proc.opens = []fakeOpen{{openErr: tt.lookupErr}}
			}
			useManagedProcess(t, 8383, proc)

			got := NewProcessService().Kill(context.Background(), target(8383))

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
	proc := &fakeProcess{killErr: syscall.EPERM}
	useManagedProcess(t, 9494, proc)

	got := NewProcessService().Kill(context.Background(), target(9494))

	if got.Kind != OutcomePermissionDenied {
		t.Fatalf("expected permission denied, got %+v", got)
	}
}

func TestKillCancelledDuringGracePeriodFails(t *testing.T) {
	stubKillSeams(t, "linux")
	killGracePeriod = time.Hour
	proc := &fakeProcess{}
	useManagedProcess(t, 9595, proc)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	got := NewProcessService().Kill(ctx, target(9595))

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
	proc := &fakeProcess{terminateErr: os.ErrProcessDone}
	useManagedProcess(t, 2020, proc)

	got := NewProcessService().Kill(context.Background(), target(2020))

	if got.Kind != OutcomeAlreadyGone || got.PIDReused {
		t.Fatalf("expected already gone without PID reuse, got %+v", got)
	}
	if proc.killCalls != 0 {
		t.Fatalf("expected no SIGKILL for a process that is already gone, got %d", proc.killCalls)
	}
}

func owner(pid int32) listener.OwnerProcess {
	return listener.OwnerProcess{PID: pid, StartTime: listener.StartTimeAt(recordedStart)}
}

// target is a kill aimed at an unprotected Owner Process under pid.
func target(pid int32) Target {
	return Target{Owner: owner(pid), Name: "node"}
}

// stubKillSeams sets the OS and shrinks the grace period for one test.
// portui has no ancestors unless the test calls useProcessTable.
func stubKillSeams(t *testing.T, goos string) {
	t.Helper()
	origReadAncestors := readAncestors
	origSelfPID := selfPID
	origNewManagedProcess := newManagedProcess
	origGOOS := currentGOOS
	origKillGracePeriod := killGracePeriod
	origKillPollInterval := killPollInterval
	t.Cleanup(func() {
		readAncestors = origReadAncestors
		selfPID = origSelfPID
		newManagedProcess = origNewManagedProcess
		currentGOOS = origGOOS
		killGracePeriod = origKillGracePeriod
		killPollInterval = origKillPollInterval
	})
	currentGOOS = goos
	readAncestors = func(context.Context) ancestry { return nil }
	killGracePeriod = 5 * time.Millisecond
	killPollInterval = 1 * time.Millisecond
}

// useManagedProcess makes proc the process behind pid; any other PID fails
// the test.
func useManagedProcess(t *testing.T, pid int32, proc *fakeProcess) {
	t.Helper()
	newManagedProcess = func(got int32) (managedProcess, error) {
		if got != pid {
			t.Errorf("unexpected pid %d", got)
			return nil, fmt.Errorf("unexpected pid %d", got)
		}
		return proc.open()
	}
}

func TestKillWithUnknownStartTimeSendsNoSignal(t *testing.T) {
	tests := []struct {
		name       string
		goos       string
		reason     listener.UnknownReason
		wantKind   OutcomeKind
		wantReason RefusalReason
	}{
		{"reading it was denied", "linux", listener.UnknownPermissionDenied, OutcomePermissionDenied, 0},
		{"reading it failed otherwise", "linux", listener.UnknownOther, OutcomeRefused, RefusedIdentityUnverifiable},
		{"Windows: reading it was denied", "windows", listener.UnknownPermissionDenied, OutcomePermissionDenied, 0},
		{"Windows: reading it failed otherwise", "windows", listener.UnknownOther, OutcomeRefused, RefusedIdentityUnverifiable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, tt.goos)
			proc := &fakeProcess{}
			useManagedProcess(t, 1212, proc)

			got := NewProcessService().Kill(context.Background(), Target{Owner: listener.OwnerProcess{
				PID:       1212,
				StartTime: listener.UnknownStartTime(tt.reason),
			}})

			if got.Kind != tt.wantKind || got.Reason != tt.wantReason {
				t.Fatalf("expected kind %d reason %d, got %+v", tt.wantKind, tt.wantReason, got)
			}
			if got.Kind == OutcomePermissionDenied && !errors.Is(got.Err, ErrPermissionDenied) {
				t.Fatalf("expected the outcome to carry ErrPermissionDenied, got %v", got.Err)
			}
			if proc.terminateCalls != 0 || proc.killCalls != 0 {
				t.Fatalf("expected no signal, got %d SIGTERM and %d SIGKILL", proc.terminateCalls, proc.killCalls)
			}
		})
	}
}

func TestKillDoesNotSignalAReusedPID(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			stubKillSeams(t, goos)
			proc := &fakeProcess{opens: []fakeOpen{reusedPID}}
			useManagedProcess(t, 1313, proc)

			got := NewProcessService().Kill(context.Background(), target(1313))

			if got.Kind != OutcomeAlreadyGone || !got.PIDReused {
				t.Fatalf("expected already gone with the PID reused, got %+v", got)
			}
			if proc.terminateCalls != 0 || proc.killCalls != 0 {
				t.Fatalf("expected no signal, got %d SIGTERM and %d SIGKILL", proc.terminateCalls, proc.killCalls)
			}
		})
	}
}

func TestKillEndingDuringGracePeriodIsKilledWithoutSIGKILL(t *testing.T) {
	tests := []struct {
		name  string
		later fakeOpen
	}{
		{"PID gone", goneProcess},
		{"PID reused", reusedPID},
		{"start-time read finds the PID gone", fakeOpen{readErr: fs.ErrNotExist}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, "linux")
			killGracePeriod = time.Hour
			// The Owner Process outlives a few polls before it ends.
			proc := &fakeProcess{opens: []fakeOpen{sameProcess, sameProcess, sameProcess, tt.later}}
			useManagedProcess(t, 1414, proc)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			got := NewProcessService().Kill(ctx, target(1414))

			if got.Kind != OutcomeKilled {
				t.Fatalf("expected killed, got %+v", got)
			}
			if proc.terminateCalls != 1 || proc.killCalls != 0 {
				t.Fatalf("expected one SIGTERM and no SIGKILL, got %d and %d", proc.terminateCalls, proc.killCalls)
			}
		})
	}
}

func TestKillChecksIdentityAgainRightBeforeSIGKILL(t *testing.T) {
	tests := []struct {
		name      string
		atSIGKILL fakeOpen
		wantKills int
	}{
		{"still the Owner Process", sameProcess, 1},
		{"PID reused", reusedPID, 0},
		{"PID gone", goneProcess, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, "darwin")
			// The grace period runs out before any poll.
			killPollInterval = time.Hour
			proc := &fakeProcess{opens: []fakeOpen{sameProcess, tt.atSIGKILL}}
			useManagedProcess(t, 1515, proc)

			got := NewProcessService().Kill(context.Background(), target(1515))

			if got.Kind != OutcomeKilled {
				t.Fatalf("expected killed, got %+v", got)
			}
			if proc.killCalls != tt.wantKills {
				t.Fatalf("expected %d SIGKILL, got %d", tt.wantKills, proc.killCalls)
			}
		})
	}
}

func TestKillStartTimeReadFailingBeforeFirstSignal(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name     string
		goos     string
		readErr  error
		wantKind OutcomeKind
	}{
		{"Linux: PID vanished", "linux", fs.ErrNotExist, OutcomeAlreadyGone},
		{"macOS: PID vanished", "darwin", syscall.EIO, OutcomeAlreadyGone},
		{"Windows: PID vanished", "windows", syscall.Errno(87), OutcomeAlreadyGone},
		{"not permitted", "linux", syscall.EACCES, OutcomePermissionDenied},
		{"unexpected error", "linux", boom, OutcomeFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, tt.goos)
			proc := &fakeProcess{opens: []fakeOpen{{readErr: tt.readErr}}}
			useManagedProcess(t, 1616, proc)

			got := NewProcessService().Kill(context.Background(), target(1616))

			if got.Kind != tt.wantKind || got.PIDReused {
				t.Fatalf("expected kind %d without PID reuse, got %+v", tt.wantKind, got)
			}
			if got.Kind != OutcomeAlreadyGone && !errors.Is(got.Err, tt.readErr) {
				t.Fatalf("expected the outcome to carry %v, got %v", tt.readErr, got.Err)
			}
			if proc.terminateCalls != 0 || proc.killCalls != 0 {
				t.Fatalf("expected no signal, got %d SIGTERM and %d SIGKILL", proc.terminateCalls, proc.killCalls)
			}
		})
	}
}

func TestKillDoesNotSignalAGonePIDOnWindows(t *testing.T) {
	stubKillSeams(t, "windows")
	proc := &fakeProcess{opens: []fakeOpen{goneProcess}}
	useManagedProcess(t, 1717, proc)

	got := NewProcessService().Kill(context.Background(), target(1717))

	if got.Kind != OutcomeAlreadyGone || got.PIDReused {
		t.Fatalf("expected already gone without PID reuse, got %+v", got)
	}
	if proc.killCalls != 0 {
		t.Fatalf("expected no termination, got %d", proc.killCalls)
	}
}

// startChild starts a long-running child process, reaps it when it exits, and
// returns it with the start time a scan would record for it.
func startChild(t *testing.T) (listener.OwnerProcess, <-chan struct{}) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a Unix sleep command")
	}
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})

	pid := int32(cmd.Process.Pid)
	p, err := gprocess.NewProcess(pid)
	if err != nil {
		t.Fatalf("open child: %v", err)
	}
	started, err := p.CreateTime()
	if err != nil {
		t.Fatalf("read child start time: %v", err)
	}
	return listener.OwnerProcess{PID: pid, StartTime: listener.StartTimeAt(started)}, exited
}

func TestKillRealProcess(t *testing.T) {
	child, exited := startChild(t)

	got := NewProcessService().Kill(context.Background(), Target{Owner: child})

	if got.Kind != OutcomeKilled {
		t.Fatalf("expected killed, got %+v", got)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("expected the child to exit")
	}
}

func TestKillRealProcessWithAnotherStartTimeLeavesItRunning(t *testing.T) {
	child, exited := startChild(t)
	stale := listener.OwnerProcess{PID: child.PID, StartTime: listener.StartTimeAt(child.StartTime.UnixMilli() - 60_000)}

	got := NewProcessService().Kill(context.Background(), Target{Owner: stale})

	if got.Kind != OutcomeAlreadyGone || !got.PIDReused {
		t.Fatalf("expected already gone with the PID reused, got %+v", got)
	}
	select {
	case <-exited:
		t.Fatal("expected the child to keep running")
	case <-time.After(100 * time.Millisecond):
	}
}
