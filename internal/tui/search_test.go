package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
)

func searchTestEntries() []listener.Listener {
	return []listener.Listener{
		{Port: 3000, Protocol: "tcp", PID: 1001, ProcessName: "node", User: "eray", BindAddress: "127.0.0.1"},
		{Port: 3001, Protocol: "tcp", PID: 1002, ProcessName: "nodejs", User: "eray", BindAddress: "127.0.0.1"},
		{Port: 8080, Protocol: "tcp", PID: 1234, ProcessName: "api-server", User: "eray", BindAddress: "127.0.0.1"},
		{Port: 5432, Protocol: "tcp", PID: 4321, ProcessName: "postgres", User: "postgres", BindAddress: "0.0.0.0"},
		{Port: 6379, Protocol: "tcp", PID: 9999, ProcessName: "redis-server", User: "redis", BindAddress: "127.0.0.1"},
		{Port: 80, Protocol: "tcp", PID: 100, ProcessName: "nginx", User: "root", BindAddress: "0.0.0.0"},
	}
}

func newLoadedModel(entries []listener.Listener) Model {
	m := New(mockScanner{}, mockProcessService{})
	updated, _ := m.Update(portsLoadedMsg{entries: entries})
	return updated.(Model)
}

func TestSearchStateTransition(t *testing.T) {
	m := newLoadedModel(searchTestEntries())

	if m.state != stateTable {
		t.Fatalf("expected stateTable initially, got %v", m.state)
	}

	updated, _ := m.Update(tea.KeyPressMsg{Text: "/"})
	got := updated.(Model)
	if got.state != stateSearch {
		t.Fatalf("expected stateSearch after '/', got %v", got.state)
	}

	updated2, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got2 := updated2.(Model)
	if got2.state != stateTable {
		t.Fatalf("expected stateTable after Esc, got %v", got2.state)
	}
}

func TestSearchViewShowsFilterIndicator(t *testing.T) {
	m := newLoadedModel(searchTestEntries())

	updated, _ := m.Update(tea.KeyPressMsg{Text: "/"})
	got := updated.(Model)

	got.filterText = "node"
	got.table = buildTable(listener.Search(listener.Merge(got.entries), "node"), got.width, got.height)

	v := got.View()
	if !strings.Contains(v.Content, "Filter:") {
		t.Fatalf("expected 'Filter:' in view when search active, got: %q", v.Content)
	}
}

func TestSearchEscClearsFilterText(t *testing.T) {
	m := newLoadedModel(searchTestEntries())

	updated, _ := m.Update(tea.KeyPressMsg{Text: "/"})
	got := updated.(Model)
	got.filterText = "node"

	updated2, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got2 := updated2.(Model)

	if got2.filterText != "" {
		t.Fatalf("expected filterText to be empty after Esc, got %q", got2.filterText)
	}
	if got2.state != stateTable {
		t.Fatalf("expected stateTable after Esc, got %v", got2.state)
	}
}

func TestSearchEnterAppliesFilterAndReturnsToTable(t *testing.T) {
	m := newLoadedModel(searchTestEntries())

	updated, _ := m.Update(tea.KeyPressMsg{Text: "/"})
	got := updated.(Model)
	got.filterText = "node"
	got.filterInput.SetValue("node")

	updated2, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got2 := updated2.(Model)

	if got2.state != stateTable {
		t.Fatalf("expected stateTable after Enter, got %v", got2.state)
	}
	if got2.filterText != "node" {
		t.Fatalf("expected filterText to remain 'node' after Enter, got %q", got2.filterText)
	}
}
