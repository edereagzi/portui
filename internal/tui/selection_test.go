package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
)

// sharedPortPIDEntries has two rows that share port 3000 and PID 100. Until
// Listeners that differ only by Bind Address get their own rows, two rows
// sharing a port and PID are two Owner Processes (different start times).
// The second row sorts after the first by Bind Address.
func sharedPortPIDEntries() []listener.Listener {
	return []listener.Listener{
		{Port: 8080, Protocol: "tcp", PID: 200, ProcessName: "api", User: "eray", LocalAddr: "127.0.0.1:8080", StartTime: listener.StartTimeAt(5000)},
		{Port: 3000, Protocol: "tcp", PID: 100, ProcessName: "node", User: "eray", LocalAddr: "192.168.1.5:3000", StartTime: listener.StartTimeAt(2000)},
		{Port: 3000, Protocol: "tcp", PID: 100, ProcessName: "node", User: "eray", LocalAddr: "127.0.0.1:3000", StartTime: listener.StartTimeAt(1000)},
	}
}

func newSelectionTestModel(entries []listener.Listener) Model {
	m := New(mockScanner{}, &mockProcessServiceKill{})
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.(Model).Update(portsLoadedMsg{entries: entries})
	return updated.(Model)
}

func keyDown() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyDown}
}

func TestRowsWithEqualPortsSortByBindAddressThenPID(t *testing.T) {
	m := newSelectionTestModel(sharedPortPIDEntries())

	var got []string
	for _, row := range m.table.Rows() {
		got = append(got, row[0]+" "+row[1]+" "+row[3])
	}
	want := []string{"3000 127.0.0.1 100", "3000 192.168.1.5 100", "8080 127.0.0.1 200"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("row order\n got %v\nwant %v", got, want)
	}
}

func TestDetailOpensForTheRowUnderTheCursorWhenRowsSharePortAndPID(t *testing.T) {
	m := newSelectionTestModel(sharedPortPIDEntries())

	m, cmd := press(t, m, keyDown(), keyEnter())
	if m.state != stateDetail {
		t.Fatalf("expected detail screen, got state %v", m.state)
	}
	updated, _ := m.Update(cmd())
	m = updated.(Model)

	view := viewOf(m)
	if !strings.Contains(view, "192.168.1.5:3000") {
		t.Fatalf("expected detail for the second row (192.168.1.5:3000), got:\n%s", view)
	}
}

func TestKillTargetsTheRowUnderTheCursorWhenRowsSharePortAndPID(t *testing.T) {
	entries := sharedPortPIDEntries()
	m := newSelectionTestModel(entries)

	m, _ = press(t, m, keyDown(), keyRune('x'))
	if m.state != stateConfirmKill {
		t.Fatalf("expected kill confirmation, got state %v", m.state)
	}
	if m.selectedEntry == nil || m.selectedEntry.ID() != entries[1].ID() {
		t.Fatalf("expected kill to target %+v, got %+v", entries[1], m.selectedEntry)
	}
}

func TestCursorStaysOnTheSameRowAcrossRefreshWhenRowsSharePortAndPID(t *testing.T) {
	entries := sharedPortPIDEntries()
	m := newSelectionTestModel(entries)
	m, _ = press(t, m, keyDown())

	// The refreshed scan lists the rows in another order.
	refreshed := []listener.Listener{entries[2], entries[0], entries[1]}
	updated, _ := m.Update(portsLoadedMsg{entries: refreshed})
	m = updated.(Model)

	m, cmd := press(t, m, keyEnter())
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if view := viewOf(m); !strings.Contains(view, "192.168.1.5:3000") {
		t.Fatalf("expected the cursor to stay on 192.168.1.5:3000 after refresh, got:\n%s", view)
	}
}

func TestCursorStaysOnTheSameRowWhenARowAboveAppears(t *testing.T) {
	entries := sharedPortPIDEntries()
	m := newSelectionTestModel(entries)
	m, _ = press(t, m, keyDown())

	newcomer := listener.Listener{Port: 80, Protocol: "tcp", PID: 300, ProcessName: "nginx", LocalAddr: "0.0.0.0:80", StartTime: listener.StartTimeAt(7000)}
	updated, _ := m.Update(portsLoadedMsg{entries: append([]listener.Listener{newcomer}, entries...)})
	m = updated.(Model)

	m, _ = press(t, m, keyRune('x'))
	if m.selectedEntry == nil || m.selectedEntry.ID() != entries[1].ID() {
		t.Fatalf("expected the cursor to follow %+v, got %+v", entries[1], m.selectedEntry)
	}
}
