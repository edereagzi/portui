package process

import (
	"context"
	"errors"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	gprocess "github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

func TestKillRefusesDockerProcessesByScannedName(t *testing.T) {
	tests := []struct {
		name string
		goos string
		want RefusalReason
	}{
		{"com.docker.backend", "darwin", RefusedDockerDesktop},
		{"com.docker.backend.exe", "windows", RefusedDockerDesktop},
		{"Com.Docker.Backend.EXE", "windows", RefusedDockerDesktop},
		{"docker-proxy", "linux", RefusedDockerForwarder},
		{"rootlesskit", "linux", RefusedRootlessDocker},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubKillSeams(t, tt.goos)
			proc := &fakeProcess{}
			useManagedProcess(t, 2121, proc)

			got := NewProcessService().Kill(context.Background(), Target{Owner: owner(2121), Name: tt.name})

			if got.Kind != OutcomeRefused || got.Reason != tt.want {
				t.Fatalf("expected refused with reason %v, got %+v", tt.want, got)
			}
			if proc.terminateCalls != 0 || proc.killCalls != 0 {
				t.Fatalf("expected no signal, got %d SIGTERM and %d SIGKILL", proc.terminateCalls, proc.killCalls)
			}
		})
	}
}

func TestKillDoesNotRefuseNamesThatOnlyResembleDocker(t *testing.T) {
	for _, name := range []string{"docker", "dockerd-proxy", "com.docker.backend-helper", "node"} {
		t.Run(name, func(t *testing.T) {
			stubKillSeams(t, "linux")
			useManagedProcess(t, 2222, &fakeProcess{opens: []fakeOpen{sameProcess, goneProcess}})

			got := NewProcessService().Kill(context.Background(), Target{Owner: owner(2222), Name: name})

			if got.Kind != OutcomeKilled {
				t.Fatalf("expected killed, got %+v", got)
			}
		})
	}
}

func TestRefusalReasonsUseTheSpecWording(t *testing.T) {
	tests := []struct {
		reason RefusalReason
		want   string
	}{
		{RefusedAncestor, "ancestor of portui"},
		{RefusedDockerDesktop, "stops Docker Desktop and every container"},
		{RefusedDockerForwarder, "the container keeps running but this port stops forwarding"},
		{RefusedRootlessDocker, "stops rootless Docker and every container"},
		{RefusedIdentityUnverifiable, "identity unverifiable"},
		{RefusedSystemProcess, "system process"},
	}
	for _, tt := range tests {
		if got := tt.reason.String(); got != tt.want {
			t.Errorf("reason %d = %q, want %q", tt.reason, got, tt.want)
		}
	}
}

// portuiPID is the PID portui runs under in the ancestor tests.
const portuiPID int32 = 900

// running is a process that keeps the given start time and parent for the
// whole test.
func running(startTime int64, ppid int32) *fakeProcess {
	return &fakeProcess{opens: []fakeOpen{{startTime: startTime, ppid: ppid}}}
}

// useProcessTable makes table the OS's processes, with portui running as
// portuiPID, and has the service read portui's real ancestor chain from it.
// A PID missing from the table is gone.
func useProcessTable(t *testing.T, table map[int32]*fakeProcess) {
	t.Helper()
	readAncestors = walkAncestors
	selfPID = func() int32 { return portuiPID }
	newManagedProcess = func(pid int32) (managedProcess, error) {
		proc, ok := table[pid]
		if !ok {
			return nil, gprocess.ErrorProcessNotRunning
		}
		return proc.open()
	}
}

func checkKill(pid int32, startTime int64) (Outcome, bool) {
	return NewProcessService().CheckKill(context.Background(), Target{
		Owner: listener.OwnerProcess{PID: pid, StartTime: listener.StartTimeAt(startTime)},
		Name:  "sshd",
	})
}

func TestCheckKillRefusesAncestors(t *testing.T) {
	stubKillSeams(t, "linux")
	useProcessTable(t, map[int32]*fakeProcess{
		portuiPID: running(5_000, 800),
		800:       running(4_000, 700), // the shell
		700:       running(3_000, 1),   // sshd
		1:         running(1_000, 0),   // init
	})

	for _, ancestor := range []struct {
		pid   int32
		start int64
	}{{800, 4_000}, {700, 3_000}, {1, 1_000}} {
		got, refused := checkKill(ancestor.pid, ancestor.start)
		if !refused || got.Kind != OutcomeRefused || got.Reason != RefusedAncestor {
			t.Errorf("PID %d: expected refused as ancestor, got %+v (refused %v)", ancestor.pid, got, refused)
		}
	}
}

func TestKillRefusesAnAncestorWithoutSignaling(t *testing.T) {
	stubKillSeams(t, "darwin")
	sshd := running(3_000, 1)
	useProcessTable(t, map[int32]*fakeProcess{
		portuiPID: running(5_000, 700),
		700:       sshd,
		1:         running(1_000, 0),
	})

	got := NewProcessService().Kill(context.Background(), Target{
		Owner: listener.OwnerProcess{PID: 700, StartTime: listener.StartTimeAt(3_000)},
		Name:  "sshd",
	})

	if got.Kind != OutcomeRefused || got.Reason != RefusedAncestor {
		t.Fatalf("expected refused as ancestor, got %+v", got)
	}
	if sshd.terminateCalls != 0 || sshd.killCalls != 0 {
		t.Fatalf("expected no signal, got %d SIGTERM and %d SIGKILL", sshd.terminateCalls, sshd.killCalls)
	}
}

func TestKillDoesNotRefuseAProcessThatReusedAnAncestorsPID(t *testing.T) {
	stubKillSeams(t, "linux")
	// When portui started, PID 700 was its sshd. That sshd has since exited
	// and an unrelated process now runs under PID 700.
	reused := &fakeProcess{opens: []fakeOpen{
		{startTime: 3_000, ppid: 1},
		{startTime: 9_000, ppid: 1},
		goneProcess,
	}}
	useProcessTable(t, map[int32]*fakeProcess{
		portuiPID: running(5_000, 700),
		700:       reused,
		1:         running(1_000, 0),
	})
	svc := NewProcessService()
	stranger := Target{Owner: listener.OwnerProcess{PID: 700, StartTime: listener.StartTimeAt(9_000)}, Name: "node"}

	if got, refused := svc.CheckKill(context.Background(), stranger); refused {
		t.Fatalf("expected no refusal for a reused ancestor PID, got %+v", got)
	}
	got := svc.Kill(context.Background(), stranger)

	if got.Kind != OutcomeKilled {
		t.Fatalf("expected killed, got %+v", got)
	}
	if reused.terminateCalls != 1 {
		t.Fatalf("expected one SIGTERM, got %d", reused.terminateCalls)
	}
}

func TestAncestorChainAlwaysIncludesPID1OnUnix(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			stubKillSeams(t, goos)
			// Reading the shell is denied, so the walk can't reach PID 1.
			useProcessTable(t, map[int32]*fakeProcess{
				portuiPID: running(5_000, 800),
				800:       {opens: []fakeOpen{{startTime: 4_000, readErr: syscall.EPERM}}},
				1:         running(1_000, 0),
			})

			got, refused := checkKill(1, 1_000)

			if !refused || got.Reason != RefusedAncestor {
				t.Fatalf("expected PID 1 refused as ancestor, got %+v (refused %v)", got, refused)
			}
		})
	}
}

func TestAncestorWalkStopsAtACycle(t *testing.T) {
	stubKillSeams(t, "linux")
	useProcessTable(t, map[int32]*fakeProcess{
		portuiPID: running(5_000, 800),
		800:       running(4_000, 700),
		700:       running(4_000, 800),
		1:         running(1_000, 0),
	})

	for _, pid := range []int32{800, 700} {
		if got, refused := checkKill(pid, 4_000); !refused || got.Reason != RefusedAncestor {
			t.Errorf("PID %d: expected refused as ancestor, got %+v (refused %v)", pid, got, refused)
		}
	}
}

func TestAncestorWalkStopsAtAParentYoungerThanItsChild(t *testing.T) {
	stubKillSeams(t, "windows")
	// Windows doesn't re-parent: portui's launcher exited, and PID 700 now
	// belongs to a process that started after it.
	useProcessTable(t, map[int32]*fakeProcess{
		portuiPID: running(5_000, 800),
		800:       running(4_000, 700),
		700:       running(4_500, 600),
		600:       running(1_000, 0),
	})

	if got, refused := checkKill(800, 4_000); !refused || got.Reason != RefusedAncestor {
		t.Fatalf("expected the real parent refused as ancestor, got %+v (refused %v)", got, refused)
	}
	for _, p := range []struct {
		pid   int32
		start int64
	}{{700, 4_500}, {600, 1_000}} {
		if got, refused := checkKill(p.pid, p.start); refused {
			t.Errorf("PID %d: expected no refusal past a younger parent, got %+v", p.pid, got)
		}
	}
}

func TestAncestorChainIsReadOncePerService(t *testing.T) {
	stubKillSeams(t, "linux")
	shell := running(4_000, 1)
	useProcessTable(t, map[int32]*fakeProcess{
		portuiPID: running(5_000, 800),
		800:       shell,
		1:         running(1_000, 0),
	})
	svc := NewProcessService()
	shellTarget := Target{Owner: listener.OwnerProcess{PID: 800, StartTime: listener.StartTimeAt(4_000)}}

	for range 3 {
		if _, refused := svc.CheckKill(context.Background(), shellTarget); !refused {
			t.Fatal("expected the shell refused as ancestor")
		}
	}
	if shell.opened != 1 {
		t.Fatalf("expected the chain read once, but the shell was opened %d times", shell.opened)
	}
}

func TestCheckKillRefusesTheRealParentProcess(t *testing.T) {
	ppid := int32(os.Getppid())
	parent, err := gprocess.NewProcess(ppid)
	if err != nil {
		t.Skipf("can't open parent process: %v", err)
	}
	started, err := parent.CreateTime()
	if err != nil {
		t.Skipf("can't read parent start time: %v", err)
	}

	got, refused := NewProcessService().CheckKill(context.Background(), Target{
		Owner: listener.OwnerProcess{PID: ppid, StartTime: listener.StartTimeAt(started)},
		Name:  "go",
	})

	if !refused || got.Reason != RefusedAncestor {
		t.Fatalf("expected the parent refused as ancestor, got %+v (refused %v)", got, refused)
	}
}

// blockAncestorWalk makes reading portui's ancestor chain hang until the
// returned release is called; the chain it then returns holds shell. The
// test releases it on cleanup and waits for the walk to finish.
func blockAncestorWalk(t *testing.T, svc *GopsutilProcessService, shell listener.OwnerProcess) (release func()) {
	t.Helper()
	unblock := make(chan struct{})
	readAncestors = func(context.Context) ancestry {
		<-unblock
		return ancestry{shell: true}
	}
	var once sync.Once
	release = func() { once.Do(func() { close(unblock) }) }
	t.Cleanup(func() {
		release()
		// Waiting for the chain orders the walk before the seams are restored.
		svc.CheckKill(context.Background(), Target{Owner: owner(4242)})
	})
	return release
}

func TestCheckKillDoesNotWaitPastItsContextForTheAncestorChain(t *testing.T) {
	stubKillSeams(t, "linux")
	svc := NewProcessService()
	shell := listener.OwnerProcess{PID: 800, StartTime: listener.StartTimeAt(4_000)}
	release := blockAncestorWalk(t, svc, shell)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	began := time.Now()
	got, refused := svc.CheckKill(ctx, Target{Owner: shell, Name: "bash"})

	if took := time.Since(began); took > time.Second {
		t.Fatalf("expected CheckKill to give up with its context, took %v", took)
	}
	if !refused || got.Kind != OutcomeFailed || !errors.Is(got.Err, context.DeadlineExceeded) {
		t.Fatalf("expected a failed check carrying the deadline, got %+v (refused %v)", got, refused)
	}

	// Once the walk finishes, later checks use the chain it read.
	release()
	if got, refused := svc.CheckKill(context.Background(), Target{Owner: shell, Name: "bash"}); !refused || got.Reason != RefusedAncestor {
		t.Fatalf("expected the shell refused as ancestor, got %+v (refused %v)", got, refused)
	}
}

func TestCheckKillRefusesPID1OnUnixWithoutTheAncestorChain(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			stubKillSeams(t, goos)
			svc := NewProcessService()
			blockAncestorWalk(t, svc, owner(800))

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			got, refused := svc.CheckKill(ctx, Target{Owner: owner(1), Name: "systemd"})

			if !refused || got.Kind != OutcomeRefused || got.Reason != RefusedAncestor {
				t.Fatalf("expected PID 1 refused as ancestor, got %+v (refused %v)", got, refused)
			}
		})
	}
}

func TestWarmUpReadsTheAncestorChainInTheBackground(t *testing.T) {
	stubKillSeams(t, "linux")
	shell := listener.OwnerProcess{PID: 800, StartTime: listener.StartTimeAt(4_000)}
	walked := make(chan struct{})
	readAncestors = func(context.Context) ancestry {
		close(walked)
		return ancestry{shell: true}
	}
	svc := NewProcessService()

	svc.WarmUp()

	select {
	case <-walked:
	case <-time.After(5 * time.Second):
		t.Fatal("expected WarmUp to read the ancestor chain")
	}
	if got, refused := svc.CheckKill(context.Background(), Target{Owner: shell, Name: "bash"}); !refused || got.Reason != RefusedAncestor {
		t.Fatalf("expected the shell refused as ancestor, got %+v (refused %v)", got, refused)
	}
}
