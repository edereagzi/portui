package scanner

import (
	"context"
	"net"
	"os"
	"reflect"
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
	if entries[0].Port != 8080 || entries[0].PID != 5678 || entries[0].LocalAddr != "127.0.0.1:8080" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

func TestParseLsofOutputIPv6(t *testing.T) {
	input := "nginx\t9999\troot\t6u\tIPv6\t34567\t0t0\tTCP\t[::1]:443 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Port != 443 || entries[0].PID != 9999 || entries[0].LocalAddr != "[::1]:443" {
		t.Fatalf("unexpected entry: %+v", entries[0])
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
	if entries[1].Port != 5432 || entries[1].PID != 4321 || entries[1].LocalAddr != "127.0.0.1:5432" {
		t.Fatalf("unexpected second entry: %+v", entries[1])
	}
}

func TestParseLsofOutputExtraColumns(t *testing.T) {
	input := "node\t1234\tuser\t21u\tIPv4\t12345\t0t0\tTCP\textra_field\t*:3000 (LISTEN)"
	entries := parseLsofOutput([]byte(input))

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry even with extra columns, got %d", len(entries))
	}
	if entries[0].Port != 3000 || entries[0].LocalAddr != "*:3000" {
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
		{Port: 58993, Protocol: "tcp", PID: 22066, ProcessName: "GitKraken Helper (Renderer)", User: "eray", State: "LISTEN", LocalAddr: "127.0.0.1:58993"},
		{Port: 32222, Protocol: "tcp", PID: 22181, ProcessName: "OrbStack Helper", User: "eray", State: "LISTEN", LocalAddr: "[::1]:32222"},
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
