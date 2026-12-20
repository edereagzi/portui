package tui

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/types"
)

func TestHelpOverlayTogglesWithQuestionMark(t *testing.T) {
	m := newLoadedModel(testEntries())

	updated, _ := m.Update(tea.KeyPressMsg{Text: "?"})
	got := updated.(Model)
	if !got.showHelp {
		t.Fatalf("expected showHelp=true after '?', got %v", got.showHelp)
	}

	updated2, _ := got.Update(tea.KeyPressMsg{Text: "?"})
	got2 := updated2.(Model)
	if got2.showHelp {
		t.Fatalf("expected showHelp=false after second '?', got %v", got2.showHelp)
	}
}

func TestHelpOverlayDismissesWithEsc(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.showHelp = true

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := updated.(Model)
	if got.showHelp {
		t.Fatalf("expected showHelp=false after Esc, got %v", got.showHelp)
	}
}

func TestHelpViewContainsKeybindings(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.showHelp = true
	m.width = 100
	m.height = 30

	v := m.View()
	for _, want := range []string{"j / ↓", "x", "q / Ctrl+C"} {
		if !strings.Contains(v.Content, want) {
			t.Fatalf("expected help view to contain %q, got %q", want, v.Content)
		}
	}
}

func TestTerminalTooSmallView(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.width = 40
	m.height = 10

	v := m.View()
	if !strings.Contains(v.Content, "too small") {
		t.Fatalf("expected too small warning, got %q", v.Content)
	}
}

func TestTerminalJustLargeEnough(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.width = 60
	m.height = 15

	v := m.View()
	if strings.Contains(v.Content, "too small") {
		t.Fatalf("expected normal view at minimum size, got %q", v.Content)
	}
}

func TestScanErrorShowsInStatusBar(t *testing.T) {
	m := newLoadedModel(testEntries())
	staleCount := len(m.entries)
	wantErr := errors.New("permission denied")

	updated, _ := m.Update(errMsg{err: wantErr})
	got := updated.(Model)

	if len(got.entries) != staleCount {
		t.Fatalf("expected stale entries to remain, got %d entries", len(got.entries))
	}
	if !errors.Is(got.err, wantErr) {
		t.Fatalf("expected error %v, got %v", wantErr, got.err)
	}

	v := got.View()
	if !strings.Contains(v.Content, "⚠ Scan failed") {
		t.Fatalf("expected warning in status bar, got %q", v.Content)
	}
	if !strings.Contains(v.Content, "Try running with sudo") && !strings.Contains(v.Content, "Administrator") {
		t.Fatalf("expected actionable privilege hint in scan error, got %q", v.Content)
	}
	if !strings.Contains(v.Content, "2 ports") {
		t.Fatalf("expected stale port count to remain visible, got %q", v.Content)
	}
}

func TestEmptyStateHasTipText(t *testing.T) {
	m := newLoadedModel(nil)

	v := m.View()
	if !strings.Contains(v.Content, "No listening TCP ports found.") {
		t.Fatalf("expected empty state message, got %q", v.Content)
	}
	if !strings.Contains(v.Content, "Tip:") {
		t.Fatalf("expected tip text in empty state, got %q", v.Content)
	}
}

func TestStatusBarShowsPortCount(t *testing.T) {
	m := newLoadedModel(testEntries())

	v := m.View()
	if !strings.Contains(v.Content, "2 ports") {
		t.Fatalf("expected port count in status area, got %q", v.Content)
	}
}

func TestFooterHintsTable(t *testing.T) {
	m := newLoadedModel(testEntries())
	hints := m.footerHints()
	for _, want := range []string{"q: quit", "?: help", "x: kill"} {
		if !strings.Contains(hints, want) {
			t.Fatalf("expected table footer to contain %q, got %q", want, hints)
		}
	}
}

func TestFooterHintsSearch(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.state = stateSearch
	hints := m.footerHints()
	if !strings.Contains(hints, "enter: apply filter") {
		t.Fatalf("expected search footer with 'enter: apply filter', got %q", hints)
	}
}

func TestFooterHintsConfirmKill(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.state = stateConfirmKill
	hints := m.footerHints()
	if !strings.Contains(hints, "y: confirm kill") {
		t.Fatalf("expected confirm kill footer, got %q", hints)
	}
}

func TestFooterHintsHelp(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.showHelp = true
	hints := m.footerHints()
	if !strings.Contains(hints, "close help") {
		t.Fatalf("expected help footer with 'close help', got %q", hints)
	}
}

func TestDetailViewShowsProcessInfo(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.state = stateDetail
	m.width = 80
	m.height = 30
	m.detailInfo = &types.ProcessInfo{
		PID:     4321,
		Name:    "postgres",
		Cmdline: "/usr/bin/postgres",
		User:    "postgres",
	}
	entry := testEntries()[1]
	m.selectedEntry = &entry

	v := m.View()
	for _, want := range []string{"Process Detail", "postgres", "4321"} {
		if !strings.Contains(v.Content, want) {
			t.Fatalf("expected detail view to contain %q, got %q", want, v.Content)
		}
	}
}

func TestErrMsgFromLoadingTransitionsToTable(t *testing.T) {
	m := newTestModel()
	if m.state != stateLoading {
		t.Fatalf("expected stateLoading, got %v", m.state)
	}

	updated, _ := m.Update(errMsg{err: errors.New("network error")})
	got := updated.(Model)

	if got.state != stateTable {
		t.Fatalf("expected stateTable after error from loading, got %v", got.state)
	}
}

func manyEntries(n int) []listener.Listener {
	entries := make([]listener.Listener, 0, n)
	for i := 0; i < n; i++ {
		entries = append(entries, listener.Listener{
			Port: uint16(3000 + i), Protocol: "tcp", PID: int32(1000 + i),
			ProcessName: "node", User: "eray", LocalAddr: "127.0.0.1:3000",
		})
	}
	return entries
}

func pressKey(t *testing.T, m Model, msg tea.KeyPressMsg) Model {
	t.Helper()
	updated, _ := m.Update(msg)
	return updated.(Model)
}

func TestNavigationJumpToBottomAndTop(t *testing.T) {
	m := newLoadedModel(manyEntries(40))
	m = pressKey(t, m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if got := m.table.Cursor(); got != 39 {
		t.Fatalf("expected cursor at last row (39) after End, got %d", got)
	}
	m = pressKey(t, m, tea.KeyPressMsg{Code: tea.KeyHome})
	if got := m.table.Cursor(); got != 0 {
		t.Fatalf("expected cursor at first row after Home, got %d", got)
	}
	m = pressKey(t, m, tea.KeyPressMsg{Code: 'g', ShiftedCode: 'G', Mod: tea.ModShift, Text: "G"})
	if got := m.table.Cursor(); got != 39 {
		t.Fatalf("expected cursor at last row (39) after G, got %d", got)
	}
	m = pressKey(t, m, tea.KeyPressMsg{Code: 'g', Text: "g"})
	if got := m.table.Cursor(); got != 0 {
		t.Fatalf("expected cursor at first row after g, got %d", got)
	}
}

func TestNavigationPageDownMovesMoreThanOneRow(t *testing.T) {
	m := newLoadedModel(manyEntries(40))
	m = pressKey(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	if got := m.table.Cursor(); got <= 1 {
		t.Fatalf("expected page down to move several rows, cursor=%d", got)
	}
}

func TestNavigationKeysIgnoredOutsideTable(t *testing.T) {
	m := newLoadedModel(manyEntries(40))
	m.state = stateSearch
	m = pressKey(t, m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if got := m.table.Cursor(); got != 0 {
		t.Fatalf("expected cursor unchanged while searching, got %d", got)
	}
}

func TestStatusBarShowsAutoRefreshIndicator(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.width = 100
	m.height = 30
	v := m.View()
	if !strings.Contains(v.Content, "↻ 3s") {
		t.Fatalf("expected auto-refresh indicator in status bar, got %q", v.Content)
	}
}

var sgrPattern = regexp.MustCompile("\x1b\\[([0-9;]*)m")

func TestStatusBarFollowsTerminalBackground(t *testing.T) {
	bar := renderStatusBar("25 ports", "↻ 3s", 40)

	for _, match := range sgrPattern.FindAllStringSubmatch(bar, -1) {
		if strings.Contains(";"+match[1], ";48;") {
			t.Fatalf("status bar should not set a background color, got SGR %q in %q", match[0], bar)
		}
	}

	want := " 25 ports" + strings.Repeat(" ", 26) + "↻ 3s "
	if got := sgrPattern.ReplaceAllString(bar, ""); got != want {
		t.Fatalf("status bar layout changed:\n got %q\nwant %q", got, want)
	}
}

func TestHelpDoesNotCallDetailAPanel(t *testing.T) {
	m := newLoadedModel(testEntries())
	m.showHelp = true
	m.width = 100
	m.height = 30
	v := m.View()
	if strings.Contains(v.Content, "detail panel") {
		t.Fatalf("help should not describe detail as a panel, got %q", v.Content)
	}
	for _, want := range []string{"g / Home", "G / End", "PgUp", "PgDn"} {
		if !strings.Contains(v.Content, want) {
			t.Fatalf("expected help to mention %q, got %q", want, v.Content)
		}
	}
}
