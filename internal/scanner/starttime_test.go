package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

// stubProcesses swaps the process lookup for the test. procs maps a PID to
// the fake process; a PID missing from procs fails lookup as gone. It
// returns the number of start-time reads per PID.
func stubProcesses(t *testing.T, procs map[int32]*mockProcess) map[int32]*int {
	t.Helper()
	orig := newProcess
	t.Cleanup(func() { newProcess = orig })

	reads := make(map[int32]*int, len(procs))
	for pid, p := range procs {
		n := 0
		reads[pid] = &n
		p.createReads = &n
	}
	newProcess = func(pid int32) (processInfo, error) {
		p, ok := procs[pid]
		if !ok {
			return nil, process.ErrorProcessNotRunning
		}
		return p, nil
	}
	return reads
}

func stubConnections(t *testing.T, conns ...gnet.ConnectionStat) {
	t.Helper()
	orig := connectionsWithContext
	t.Cleanup(func() { connectionsWithContext = orig })
	connectionsWithContext = func(context.Context, string) ([]gnet.ConnectionStat, error) {
		return conns, nil
	}
}

func stubLsof(t *testing.T, output string) {
	t.Helper()
	orig := runLsof
	t.Cleanup(func() { runLsof = orig })
	runLsof = func(context.Context) ([]byte, error) {
		return []byte(output), nil
	}
}

func listen(pid uint32, ip string, port uint32) gnet.ConnectionStat {
	return gnet.ConnectionStat{Status: "LISTEN", Pid: int32(pid), Laddr: gnet.Addr{IP: ip, Port: port}}
}

// scanners runs a test against both scanning strategies, fed the same three
// Listeners: PID 100 on two ports and PID 200 on one.
var scanners = []struct {
	name  string
	setup func(t *testing.T)
	scan  func() ([]listener.Listener, error)
}{
	{
		name: "primary",
		setup: func(t *testing.T) {
			stubConnections(t,
				listen(100, "127.0.0.1", 3000),
				listen(100, "::1", 3001),
				listen(200, "0.0.0.0", 8080),
			)
		},
		scan: func() ([]listener.Listener, error) { return (&GopsutilScanner{}).Scan(context.Background()) },
	},
	{
		name: "lsof",
		setup: func(t *testing.T) {
			stubLsof(t, "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n"+
				"node 100 eray 21u IPv4 0x1 0t0 TCP 127.0.0.1:3000 (LISTEN)\n"+
				"node 100 eray 22u IPv6 0x2 0t0 TCP [::1]:3001 (LISTEN)\n"+
				"nginx 200 root 6u IPv4 0x3 0t0 TCP *:8080 (LISTEN)\n")
		},
		scan: func() ([]listener.Listener, error) { return (&LsofScanner{}).Scan(context.Background()) },
	},
}

func startTimesByPort(t *testing.T, entries []listener.Listener) map[uint16]listener.StartTime {
	t.Helper()
	got := make(map[uint16]listener.StartTime, len(entries))
	for _, e := range entries {
		got[e.Port] = e.StartTime
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 Listeners, got %+v", entries)
	}
	return got
}

func TestScanRecordsStartTimeReadOncePerPID(t *testing.T) {
	for _, sc := range scanners {
		t.Run(sc.name, func(t *testing.T) {
			sc.setup(t)
			reads := stubProcesses(t, map[int32]*mockProcess{
				100: {name: "node", user: "eray", createTime: 1_700_000_000_123},
				200: {name: "nginx", user: "root", createTime: 1_600_000_000_000},
			})

			entries, err := sc.scan()
			if err != nil {
				t.Fatalf("scan failed: %v", err)
			}

			got := startTimesByPort(t, entries)
			want := map[uint16]listener.StartTime{
				3000: listener.StartTimeAt(1_700_000_000_123),
				3001: listener.StartTimeAt(1_700_000_000_123),
				8080: listener.StartTimeAt(1_600_000_000_000),
			}
			for port, st := range want {
				if got[port] != st {
					t.Errorf("port %d: start time %+v, want %+v", port, got[port], st)
				}
			}
			for pid, n := range reads {
				if *n != 1 {
					t.Errorf("PID %d: start time read %d times in one scan, want 1", pid, *n)
				}
			}
		})
	}
}

func TestScanReadsStartTimeAgainOnTheNextScan(t *testing.T) {
	for _, sc := range scanners {
		t.Run(sc.name, func(t *testing.T) {
			sc.setup(t)
			proc := &mockProcess{name: "node", createTime: 1000}
			stubProcesses(t, map[int32]*mockProcess{100: proc, 200: {createTime: 2000}})

			if _, err := sc.scan(); err != nil {
				t.Fatalf("first scan failed: %v", err)
			}
			proc.createTime = 5000 // PID 100 now belongs to a newer process
			entries, err := sc.scan()
			if err != nil {
				t.Fatalf("second scan failed: %v", err)
			}

			if got := startTimesByPort(t, entries)[3000]; got != listener.StartTimeAt(5000) {
				t.Fatalf("second scan start time %+v, want the fresh one", got)
			}
		})
	}
}

func TestScanKeepsListenersWhoseStartTimeIsUnreadable(t *testing.T) {
	cases := []struct {
		name string
		proc *mockProcess // nil: the PID can't be looked up at all
		want listener.StartTime
	}{
		{"library not permitted", &mockProcess{createErr: process.ErrorNotPermitted}, listener.UnknownStartTime(listener.UnknownPermissionDenied)},
		{"EPERM", &mockProcess{createErr: fmt.Errorf("read stat: %w", syscall.EPERM)}, listener.UnknownStartTime(listener.UnknownPermissionDenied)},
		{"EACCES", &mockProcess{createErr: &os.PathError{Op: "open", Path: "/proc/100/stat", Err: syscall.EACCES}}, listener.UnknownStartTime(listener.UnknownPermissionDenied)},
		{"other error", &mockProcess{createErr: errors.New("boom")}, listener.UnknownStartTime(listener.UnknownOther)},
		{"zero start time", &mockProcess{createTime: 0}, listener.UnknownStartTime(listener.UnknownOther)},
		{"process gone", nil, listener.UnknownStartTime(listener.UnknownOther)},
	}
	for _, sc := range scanners {
		for _, tc := range cases {
			t.Run(sc.name+"/"+tc.name, func(t *testing.T) {
				sc.setup(t)
				procs := map[int32]*mockProcess{200: {createTime: 2000}}
				if tc.proc != nil {
					procs[100] = tc.proc
				}
				stubProcesses(t, procs)

				entries, err := sc.scan()
				if err != nil {
					t.Fatalf("scan failed: %v", err)
				}

				got := startTimesByPort(t, entries)
				for _, port := range []uint16{3000, 3001} {
					if got[port] != tc.want {
						t.Errorf("port %d: start time %+v, want %+v", port, got[port], tc.want)
					}
					if got[port].Known() {
						t.Errorf("port %d: start time should be unknown", port)
					}
				}
				if got[8080] != listener.StartTimeAt(2000) {
					t.Errorf("other PID's start time %+v, want it read", got[8080])
				}
			})
		}
	}
}
