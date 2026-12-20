package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/process"
)

type mockScanner struct {
	entries []listener.Listener
	err     error
}

func (m mockScanner) Scan(context.Context) ([]listener.Listener, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.entries, nil
}

type mockProcessService struct{}

func (mockProcessService) GetInfo(ctx context.Context, pid int32) (*process.Info, error) {
	return &process.Info{PID: pid}, nil
}

func (mockProcessService) CheckKill(ctx context.Context, target process.Target) (process.Outcome, bool) {
	return process.Outcome{}, false
}

func (mockProcessService) Kill(ctx context.Context, target process.Target) process.Outcome {
	return process.Killed()
}

type mockProcessServiceInfoErr struct{}

func (mockProcessServiceInfoErr) GetInfo(ctx context.Context, pid int32) (*process.Info, error) {
	return nil, fmt.Errorf("read process %d: %w", pid, process.ErrPermissionDenied)
}

func (mockProcessServiceInfoErr) CheckKill(ctx context.Context, target process.Target) (process.Outcome, bool) {
	return process.Outcome{}, false
}

func (mockProcessServiceInfoErr) Kill(ctx context.Context, target process.Target) process.Outcome {
	return process.Killed()
}

func testEntries() []listener.Listener {
	return []listener.Listener{
		{
			Port:        8080,
			Protocol:    "tcp",
			PID:         1234,
			ProcessName: "api-server",
			User:        "eray",
			BindAddress: "127.0.0.1",
		},
		{
			Port:        5432,
			Protocol:    "tcp",
			PID:         4321,
			ProcessName: "postgres",
			User:        "postgres",
			BindAddress: "0.0.0.0",
		},
	}
}

func newTestModel() Model {
	return New(mockScanner{}, mockProcessService{})
}

func TestModelInitReturnsCommand(t *testing.T) {
	m := New(mockScanner{entries: testEntries()}, mockProcessService{})

	cmd := m.Init()
	if cmd == nil {
		t.Fatal("expected init command to be non-nil")
	}
}

func TestModelUpdateWindowSize(t *testing.T) {
	m := newTestModel()

	updated, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if cmd != nil {
		t.Fatal("expected window size update to return nil command")
	}

	got, ok := updated.(Model)
	if !ok {
		t.Fatal("expected updated model type")
	}

	if got.width != 120 || got.height != 40 {
		t.Fatalf("expected dimensions 120x40, got %dx%d", got.width, got.height)
	}
}

func TestModelPortsLoadedTransitionsToTableState(t *testing.T) {
	m := newTestModel()

	updated, _ := m.Update(portsLoadedMsg{entries: testEntries()})
	got := updated.(Model)

	if got.state != stateTable {
		t.Fatalf("expected state %v, got %v", stateTable, got.state)
	}
}

func TestModelPortsLoadedPopulatesEntriesAndRows(t *testing.T) {
	entries := testEntries()
	m := newTestModel()

	updated, _ := m.Update(portsLoadedMsg{entries: entries})
	got := updated.(Model)

	if len(got.entries) != len(entries) {
		t.Fatalf("expected %d entries, got %d", len(entries), len(got.entries))
	}

	rows := got.table.Rows()
	if len(rows) != len(entries) {
		t.Fatalf("expected %d table rows, got %d", len(entries), len(rows))
	}

	if rows[0][0] != "5432" || rows[0][2] != "postgres" {
		t.Fatalf("unexpected first row (expected sorted by port): %#v", rows[0])
	}
}

func TestModelErrMsgSetsError(t *testing.T) {
	wantErr := errors.New("scan failed")
	m := newTestModel()

	updated, _ := m.Update(errMsg{err: wantErr})
	got := updated.(Model)

	if !errors.Is(got.err, wantErr) {
		t.Fatalf("expected error %v, got %v", wantErr, got.err)
	}
}

func TestModelQuitKeyReturnsQuitCommand(t *testing.T) {
	m := newTestModel()

	_, cmd := m.Update(tea.KeyPressMsg{Text: "q"})
	if cmd == nil {
		t.Fatal("expected quit command")
	}

	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}
}

func TestModelViewReturnsTeaView(t *testing.T) {
	m := newTestModel()

	v := m.View()
	if !strings.Contains(v.Content, "Loading ports...") {
		t.Fatalf("expected loading view content, got %q", v.Content)
	}
}

func TestModelTableViewIncludesStatusBar(t *testing.T) {
	m := newTestModel()
	updated, _ := m.Update(portsLoadedMsg{entries: testEntries()})
	got := updated.(Model)

	v := got.View()
	if !strings.Contains(v.Content, "2 ports") {
		t.Fatalf("expected port count in view, got %q", v.Content)
	}
	if !strings.Contains(v.Content, "q: quit") {
		t.Fatalf("expected footer help in view, got %q", v.Content)
	}
}

func TestModelGetInfoErrorShowsActionableHint(t *testing.T) {
	m := New(mockScanner{}, mockProcessServiceInfoErr{})
	updated, _ := m.Update(portsLoadedMsg{entries: testEntries()})
	m = updated.(Model)

	updated2, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated2.(Model)

	msg := cmd()
	updated3, _ := m.Update(msg)
	got := updated3.(Model)

	if !strings.Contains(got.statusMsg, "Try running with sudo") && !strings.Contains(got.statusMsg, "Administrator") {
		t.Fatalf("expected actionable privilege hint in process info error, got %q", got.statusMsg)
	}
	if !got.statusIsErr {
		t.Fatal("expected statusIsErr to be true")
	}
}

func TestModelDetailGuardForWindowsSystemPIDShowsActionableMessage(t *testing.T) {
	origTuiGOOS := currentTuiGOOS
	origErrGOOS := currentErrorsGOOS
	currentTuiGOOS = "windows"
	currentErrorsGOOS = "windows"
	t.Cleanup(func() {
		currentTuiGOOS = origTuiGOOS
		currentErrorsGOOS = origErrGOOS
	})

	entries := []listener.Listener{{
		Port:        5357,
		Protocol:    "tcp",
		PID:         4,
		ProcessName: "System",
		User:        "NT AUTHORITY",
		BindAddress: "0.0.0.0",
	}}

	m := New(mockScanner{}, mockProcessService{})
	updated, _ := m.Update(portsLoadedMsg{entries: entries})
	m = updated.(Model)

	updated2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got := updated2.(Model)

	if got.state != stateTable {
		t.Fatalf("expected stateTable when detail is guarded, got %v", got.state)
	}
	if !strings.Contains(got.statusMsg, "unavailable") {
		t.Fatalf("expected actionable unavailable message, got %q", got.statusMsg)
	}
	if !got.statusIsErr {
		t.Fatal("expected statusIsErr to be true")
	}
}
