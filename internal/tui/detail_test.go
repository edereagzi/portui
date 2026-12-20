package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/process"
)

type mockProcessServiceDetail struct {
	info     *process.Info
	infoErr  error
	infoPIDs []int32
}

func (m *mockProcessServiceDetail) GetInfo(ctx context.Context, pid int32) (*process.Info, error) {
	m.infoPIDs = append(m.infoPIDs, pid)
	if m.infoErr != nil {
		return nil, m.infoErr
	}
	if m.info != nil {
		infoCopy := *m.info
		infoCopy.PID = pid
		return &infoCopy, nil
	}
	return &process.Info{PID: pid}, nil
}

func (m *mockProcessServiceDetail) CheckKill(ctx context.Context, target process.Target) (process.Outcome, bool) {
	return process.Outcome{}, false
}

func (m *mockProcessServiceDetail) Kill(ctx context.Context, target process.Target) process.Outcome {
	return process.Killed()
}

func newDetailTestModel(svc process.Service) Model {
	m := New(mockScanner{}, svc)
	updated, _ := m.Update(portsLoadedMsg{entries: testEntries()})
	return updated.(Model)
}

func TestDetailFormatMemoryKB(t *testing.T) {
	if got := formatMemory(512 * 1024); got != "512 KB" {
		t.Fatalf("expected 512 KB, got %q", got)
	}
}

func TestDetailFormatMemoryMB(t *testing.T) {
	if got := formatMemory(1024 * 1024); got != "1.0 MB" {
		t.Fatalf("expected 1.0 MB, got %q", got)
	}
}

func TestDetailFormatMemoryGB(t *testing.T) {
	if got := formatMemory(1024 * 1024 * 1024); got != "1.0 GB" {
		t.Fatalf("expected 1.0 GB, got %q", got)
	}
}

func TestDetailFormatUptimeHours(t *testing.T) {
	started := listener.StartTimeAt(time.Now().Add(-1 * time.Hour).UnixMilli())

	if got := formatUptime(started); got != "1h 0m" {
		t.Fatalf("expected 1h 0m, got %q", got)
	}
}

func TestDetailFormatUptimeDays(t *testing.T) {
	started := listener.StartTimeAt(time.Now().Add(-25 * time.Hour).UnixMilli())

	if got := formatUptime(started); got != "1d 1h" {
		t.Fatalf("expected 1d 1h, got %q", got)
	}
}

func TestDetailShowsAnUnreadStartTimeAsUnknownUptime(t *testing.T) {
	info := &process.Info{PID: 1234, Name: "nginx"}
	entry := &listener.Listener{Port: 80, Protocol: "TCP", BindAddress: "0.0.0.0"}

	got := lineWith(renderDetailPanel(info, entry, 0), "Uptime:")

	if !strings.Contains(got, "unknown") {
		t.Fatalf("expected an unknown uptime, got %q", got)
	}
}

func TestDetailRenderDetailPanel(t *testing.T) {
	info := &process.Info{
		PID:       1234,
		Name:      "nginx",
		Cmdline:   "/usr/sbin/nginx -g daemon off;",
		User:      "www-data",
		MemoryRSS: 45 * 1024 * 1024,
		StartTime: listener.StartTimeAt(time.Now().Add(-2*time.Hour - 15*time.Minute).UnixMilli()),
	}
	entry := &listener.Listener{
		Port:        80,
		Protocol:    "TCP",
		BindAddress: "0.0.0.0",
	}

	got := renderDetailPanel(info, entry, 32)
	for _, want := range []string{"Process Detail", "Name:", "nginx", "Memory:", "45.0 MB", "Port:", "80 (TCP)", "Address:", "0.0.0.0:80"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected detail panel to contain %q, got %q", want, got)
		}
	}
}

func TestDetailEnterKeyTransitionsToDetailState(t *testing.T) {
	info := &process.Info{Name: "api-server", Cmdline: "/usr/bin/api-server"}
	svc := &mockProcessServiceDetail{info: info}
	m := newDetailTestModel(svc)

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got := updated.(Model)

	if got.state != stateDetail {
		t.Fatalf("expected stateDetail, got %v", got.state)
	}
	if got.selectedEntry == nil {
		t.Fatal("expected selectedEntry to be set")
	}

	if cmd == nil {
		t.Fatal("expected async command for GetInfo")
	}

	msg := cmd()
	updated2, _ := got.Update(msg)
	got2 := updated2.(Model)

	if got2.detailInfo == nil {
		t.Fatal("expected detailInfo to be set after processInfoLoadedMsg")
	}
	if len(svc.infoPIDs) != 1 || svc.infoPIDs[0] != 4321 {
		t.Fatalf("expected GetInfo(4321) (first entry sorted by port), got %v", svc.infoPIDs)
	}
}

func TestDetailEnterKeyIgnoresGetInfoError(t *testing.T) {
	svc := &mockProcessServiceDetail{infoErr: errors.New("boom")}
	m := newDetailTestModel(svc)

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got := updated.(Model)

	if got.state != stateDetail {
		t.Fatalf("expected stateDetail while loading, got %v", got.state)
	}

	msg := cmd()
	updated2, _ := got.Update(msg)
	got2 := updated2.(Model)

	if got2.state != stateTable {
		t.Fatalf("expected stateTable on GetInfo error, got %v", got2.state)
	}
	if got2.detailInfo != nil {
		t.Fatal("expected detailInfo to remain nil on GetInfo error")
	}
}

func TestDetailEscKeyReturnsToTable(t *testing.T) {
	svc := &mockProcessServiceDetail{info: &process.Info{Name: "api-server"}}
	m := newDetailTestModel(svc)
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)

	updated2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := updated2.(Model)

	if got.state != stateTable {
		t.Fatalf("expected stateTable, got %v", got.state)
	}
	if got.detailInfo != nil {
		t.Fatal("expected detailInfo to be cleared")
	}
}

func TestDetailEnterKeyReturnsToTable(t *testing.T) {
	svc := &mockProcessServiceDetail{info: &process.Info{Name: "api-server"}}
	m := newDetailTestModel(svc)
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)

	updated2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got := updated2.(Model)

	if got.state != stateTable {
		t.Fatalf("expected stateTable, got %v", got.state)
	}
	if got.detailInfo != nil {
		t.Fatal("expected detailInfo to be cleared")
	}
}

func TestDetailRenderShowsParentPID(t *testing.T) {
	info := &process.Info{PID: 1234, Name: "node", ParentPID: 777}
	entry := &listener.Listener{Port: 3000, Protocol: "tcp", BindAddress: "127.0.0.1"}

	got := renderDetailPanel(info, entry, 60)
	if !strings.Contains(got, "Parent:") || !strings.Contains(got, "777") {
		t.Fatalf("expected parent PID in detail panel, got %q", got)
	}
}

func TestDetailInfoFailureMessages(t *testing.T) {
	origGOOS := currentErrorsGOOS
	currentErrorsGOOS = "darwin"
	t.Cleanup(func() { currentErrorsGOOS = origGOOS })

	tests := []struct {
		name string
		err  error
		want string
	}{
		{"gone", fmt.Errorf("read process 1234: %w", process.ErrGone), "✗ node (PID 1234) is already gone."},
		{"gone as an OS error", os.ErrProcessDone, "✗ node (PID 1234) is already gone."},
		{"permission denied", fmt.Errorf("read process 1234: %w", process.ErrPermissionDenied), "✗ Permission denied reading process info for node (PID 1234). Try running with sudo."},
		{"other", errors.New("boom"), "✗ Failed to read process info for node (PID 1234): boom."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockProcessServiceDetail{infoErr: tt.err}
			m := New(mockScanner{}, svc)
			updated, _ := m.Update(portsLoadedMsg{entries: oneNodeListener()})
			updated, cmd := updated.(Model).Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			updated, _ = updated.(Model).Update(cmd())
			got := updated.(Model)

			if got.statusMsg != tt.want {
				t.Fatalf("status = %q, want %q", got.statusMsg, tt.want)
			}
			if !got.statusIsErr {
				t.Fatal("expected an error status")
			}
			if got.state != stateTable {
				t.Fatalf("expected the table after a failed detail read, got %v", got.state)
			}
		})
	}
}
