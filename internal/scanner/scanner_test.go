package scanner

import (
	"context"
	"net"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"

	"github.com/edereagzi/portui/internal/listener"
)

type mockProcess struct {
	name       string
	nameErr    error
	user       string
	userErr    error
	createTime int64
	createErr  error
	// createReads counts CreateTime calls; tests share it across handles.
	createReads *int
}

func (m *mockProcess) CreateTime() (int64, error) {
	if m.createReads != nil {
		*m.createReads++
	}
	if m.createErr != nil {
		return 0, m.createErr
	}
	return m.createTime, nil
}

func (m *mockProcess) Name() (string, error) {
	if m.nameErr != nil {
		return "", m.nameErr
	}
	return m.name, nil
}

func (m *mockProcess) Username() (string, error) {
	if m.userErr != nil {
		return "", m.userErr
	}
	return m.user, nil
}

func TestParseLsofOutputWildcardPort(t *testing.T) {
	input := "node\t1234\tuser\t21u\tIPv4\t12345\t0t0\tTCP\t*:3000 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Port != 3000 || entries[0].PID != 1234 || entries[0].ProcessName != "node" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

func TestParseLsofOutputIPv4Localhost(t *testing.T) {
	input := "python3\t5678\tuser\t4u\tIPv4\t23456\t0t0\tTCP\t127.0.0.1:8080 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Port != 8080 || entries[0].PID != 5678 || entries[0].BindAddress != "127.0.0.1" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

func TestParseLsofOutputIPv6(t *testing.T) {
	input := "nginx\t9999\troot\t6u\tIPv6\t34567\t0t0\tTCP\t[::1]:443 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Port != 443 || entries[0].PID != 9999 || entries[0].BindAddress != "::1" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

// lsof prints both the IPv4 and the IPv6 wildcard as *; only the TYPE column
// tells them apart.
func TestParseLsofOutputNormalizesBindAddress(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		wantBind   string
		wantFamily listener.Family
	}{
		{name: "IPv4 wildcard", line: "node 1 eray 21u IPv4 0x1 0t0 TCP *:3000 (LISTEN)", wantBind: "0.0.0.0", wantFamily: listener.IPv4},
		{name: "IPv6 wildcard", line: "node 1 eray 22u IPv6 0x2 0t0 TCP *:3000 (LISTEN)", wantBind: "::", wantFamily: listener.IPv6},
		{name: "IPv4 loopback", line: "node 1 eray 23u IPv4 0x3 0t0 TCP 127.0.0.1:3000 (LISTEN)", wantBind: "127.0.0.1", wantFamily: listener.IPv4},
		{name: "bracketed IPv6 loopback", line: "node 1 eray 24u IPv6 0x4 0t0 TCP [::1]:3000 (LISTEN)", wantBind: "::1", wantFamily: listener.IPv6},
		{name: "bracketed IPv6 wildcard", line: "node 1 eray 25u IPv6 0x5 0t0 TCP [::]:3000 (LISTEN)", wantBind: "::", wantFamily: listener.IPv6},
		{name: "non-canonical IPv6", line: "node 1 eray 26u IPv6 0x6 0t0 TCP [0:0:0:0:0:0:0:1]:3000 (LISTEN)", wantBind: "::1", wantFamily: listener.IPv6},
		// Kept as reported: unmapping it could merge it with an IPv4 socket on 127.0.0.1.
		{name: "IPv4-mapped IPv6", line: "node 1 eray 27u IPv6 0x7 0t0 TCP [::ffff:127.0.0.1]:3000 (LISTEN)", wantBind: "::ffff:127.0.0.1", wantFamily: listener.IPv6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := parseLsofOutput([]byte(tt.line))
			if len(entries) != 1 {
				t.Fatalf("expected 1 entry, got %+v", entries)
			}
			got := entries[0]
			if got.BindAddress != tt.wantBind || got.Family != tt.wantFamily || got.Port != 3000 {
				t.Fatalf("expected %s (%v) port 3000, got %q (%v) port %d", tt.wantBind, tt.wantFamily, got.BindAddress, got.Family, got.Port)
			}
		})
	}
}

func TestParseLsofOutputSkipsHeader(t *testing.T) {
	input := "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME"
	entries := parseLsofOutput([]byte(input))
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries for header row, got %d", len(entries))
	}
}

func TestParseLsofOutputWithHeader(t *testing.T) {
	input := "COMMAND     PID   USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n" +
		"node      1234   eray   21u  IPv4 0x1234567890      0t0  TCP  *:3000 (LISTEN)\n" +
		"postgres  4321   pg     5u   IPv4 0x9876543210      0t0  TCP  127.0.0.1:5432 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Port != 3000 || entries[0].PID != 1234 || entries[0].ProcessName != "node" || entries[0].User != "eray" {
		t.Fatalf("unexpected first entry: %+v", entries[0])
	}
	if entries[1].Port != 5432 || entries[1].PID != 4321 || entries[1].BindAddress != "127.0.0.1" {
		t.Fatalf("unexpected second entry: %+v", entries[1])
	}
}

func TestParseLsofOutputExtraColumns(t *testing.T) {
	input := "node\t1234\tuser\t21u\tIPv4\t12345\t0t0\tTCP\textra_field\t*:3000 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry even with extra columns, got %d", len(entries))
	}
	if entries[0].Port != 3000 || entries[0].BindAddress != "0.0.0.0" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

// Captured from `lsof +c 0 -nP -iTCP -sTCP:LISTEN` on macOS: lsof prints a
// space in the COMMAND column as \x20 so the name stays one field.
func TestParseLsofOutputDecodesEscapedCommandName(t *testing.T) {
	input := "COMMAND                             PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n" +
		"GitKraken\\x20Helper\\x20(Renderer) 22066 eray   25u  IPv4 0xe357f1761eda64d7      0t0  TCP 127.0.0.1:58993 (LISTEN)\n" +
		"OrbStack\\x20Helper                22181 eray   96u  IPv6 0x7b81e99db100ec1b      0t0  TCP [::1]:32222 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	want := []listener.Listener{
		{Port: 58993, Protocol: "tcp", PID: 22066, ProcessName: "GitKraken Helper (Renderer)", User: "eray", State: "LISTEN", BindAddress: "127.0.0.1", Family: listener.IPv4},
		{Port: 32222, Protocol: "tcp", PID: 22181, ProcessName: "OrbStack Helper", User: "eray", State: "LISTEN", BindAddress: "::1", Family: listener.IPv6},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("unexpected entries:\n got %+v\nwant %+v", entries, want)
	}
}

func TestParseLsofOutputDecodesEscapedBytesAndKeepsMalformedEscapes(t *testing.T) {
	input := "caf\\xc3\\xa9\\x20app 1234 user 21u IPv4 0x1 0t0 TCP *:3000 (LISTEN)\n" +
		"odd\\xZZname\\x 5678 user 4u IPv4 0x2 0t0 TCP 127.0.0.1:8080 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].ProcessName != "café app" || entries[0].PID != 1234 || entries[0].Port != 3000 {
		t.Fatalf("unexpected first entry: %+v", entries[0])
	}
	if entries[1].ProcessName != `odd\xZZname\x` || entries[1].PID != 5678 || entries[1].Port != 8080 {
		t.Fatalf("unexpected second entry: %+v", entries[1])
	}
}

func TestGopsutilScannerOnlyListen(t *testing.T) {
	origConnections := connectionsWithContext
	origNewProcess := newProcess
	t.Cleanup(func() {
		connectionsWithContext = origConnections
		newProcess = origNewProcess
	})

	connectionsWithContext = func(ctx context.Context, kind string) ([]gnet.ConnectionStat, error) {
		return []gnet.ConnectionStat{
			{Status: "ESTABLISHED", Pid: 2000, Laddr: gnet.Addr{IP: "127.0.0.1", Port: 9999}},
			{Status: "LISTEN", Pid: 1234, Laddr: gnet.Addr{IP: "127.0.0.1", Port: 8080}},
		}, nil
	}
	newProcess = func(pid int32) (processInfo, error) {
		return &mockProcess{name: "svc", user: "eray"}, nil
	}

	s := &GopsutilScanner{}
	entries, err := s.Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 LISTEN entry, got %d", len(entries))
	}
	if entries[0].Port != 8080 || entries[0].State != "LISTEN" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

func TestGopsutilScannerNormalizesBindAddress(t *testing.T) {
	origConnections := connectionsWithContext
	origNewProcess := newProcess
	t.Cleanup(func() {
		connectionsWithContext = origConnections
		newProcess = origNewProcess
	})

	tests := []struct {
		name       string
		ip         string
		family     uint32
		wantBind   string
		wantFamily listener.Family
	}{
		// On macOS the library parses lsof, which prints both wildcards as *.
		{name: "macOS IPv4 wildcard", ip: "*", family: syscall.AF_INET, wantBind: "0.0.0.0", wantFamily: listener.IPv4},
		{name: "macOS IPv6 wildcard", ip: "*", family: syscall.AF_INET6, wantBind: "::", wantFamily: listener.IPv6},
		{name: "empty IPv4 host", ip: "", family: syscall.AF_INET, wantBind: "0.0.0.0", wantFamily: listener.IPv4},
		{name: "IPv4 wildcard", ip: "0.0.0.0", family: syscall.AF_INET, wantBind: "0.0.0.0", wantFamily: listener.IPv4},
		{name: "IPv6 wildcard", ip: "::", family: syscall.AF_INET6, wantBind: "::", wantFamily: listener.IPv6},
		{name: "unbracketed IPv6 loopback", ip: "::1", family: syscall.AF_INET6, wantBind: "::1", wantFamily: listener.IPv6},
		{name: "bracketed IPv6 loopback", ip: "[::1]", family: syscall.AF_INET6, wantBind: "::1", wantFamily: listener.IPv6},
		{name: "IPv4 loopback", ip: "127.0.0.1", family: syscall.AF_INET, wantBind: "127.0.0.1", wantFamily: listener.IPv4},
		// On Linux and Windows the library already prints an IPv4-mapped
		// bind on an IPv6 socket as plain IPv4.
		{name: "IPv4 on an IPv6 socket", ip: "127.0.0.1", family: syscall.AF_INET6, wantBind: "127.0.0.1", wantFamily: listener.IPv6},
	}

	newProcess = func(pid int32) (processInfo, error) {
		return &mockProcess{name: "svc", user: "eray"}, nil
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connectionsWithContext = func(ctx context.Context, kind string) ([]gnet.ConnectionStat, error) {
				return []gnet.ConnectionStat{
					{Status: "LISTEN", Pid: 1234, Family: tt.family, Laddr: gnet.Addr{IP: tt.ip, Port: 3000}},
				}, nil
			}

			entries, err := (&GopsutilScanner{}).Scan(context.Background())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(entries) != 1 {
				t.Fatalf("expected 1 entry, got %+v", entries)
			}
			got := entries[0]
			if got.BindAddress != tt.wantBind || got.Family != tt.wantFamily || got.Port != 3000 {
				t.Fatalf("expected %s (%v) port 3000, got %q (%v) port %d", tt.wantBind, tt.wantFamily, got.BindAddress, got.Family, got.Port)
			}
		})
	}
}

func TestGopsutilScannerIntegrationFindsRealListener(t *testing.T) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("failed to create listener: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	port := ln.Addr().(*net.TCPAddr).Port

	time.Sleep(100 * time.Millisecond)

	entries, err := (&GopsutilScanner{}).Scan(context.Background())
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}

	found := false
	for _, entry := range entries {
		if int(entry.Port) == port {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected to find listener on port %d", port)
	}
}

func TestGopsutilScannerReturnsEmptySliceNotNil(t *testing.T) {
	origConnections := connectionsWithContext
	t.Cleanup(func() { connectionsWithContext = origConnections })

	connectionsWithContext = func(ctx context.Context, kind string) ([]gnet.ConnectionStat, error) {
		return []gnet.ConnectionStat{}, nil
	}

	entries, err := (&GopsutilScanner{}).Scan(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entries == nil {
		t.Fatalf("expected empty slice, got nil")
	}
	if len(entries) != 0 {
		t.Fatalf("expected empty slice length, got %d", len(entries))
	}
}

func TestGopsutilScannerIntegrationStartTimeIsStableAcrossScans(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to create listener: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	port := uint16(ln.Addr().(*net.TCPAddr).Port)

	startTime := func() listener.StartTime {
		t.Helper()
		entries, err := (&GopsutilScanner{}).Scan(context.Background())
		if err != nil {
			t.Fatalf("scan failed: %v", err)
		}
		for _, entry := range entries {
			if entry.Port == port && entry.PID == int32(os.Getpid()) {
				return entry.StartTime
			}
		}
		t.Skipf("scan did not attribute port %d to this process", port)
		return listener.StartTime{}
	}

	first := startTime()
	time.Sleep(50 * time.Millisecond)
	second := startTime()

	if !first.Known() {
		t.Fatalf("expected this process's start time to be known, got %+v", first)
	}
	if first != second {
		t.Fatalf("start time changed between scans: %v then %v", first.Time(), second.Time())
	}
}
