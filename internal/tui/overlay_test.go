package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/edereagzi/portui/internal/listener"
)

// nodeStartedAgo is a start time for an Owner Process that has been running
// for d, plus a margin so the rendered minutes don't depend on test speed.
func nodeStartedAgo(d time.Duration) listener.StartTime {
	return listener.StartTimeAt(time.Now().Add(-d - 30*time.Second).UnixMilli())
}

// overlayEntries has node (PID 1234) holding three Listeners, one of which a
// forked worker (PID 1235) also holds, plus an unrelated postgres.
func overlayEntries() []listener.Listener {
	start := nodeStartedAgo(2*time.Hour + 5*time.Minute)
	worker := listener.StartTimeAt(1_700_000_000_000)
	return []listener.Listener{
		{Port: 3001, Protocol: "tcp", PID: 1234, ProcessName: "node", User: "eray", BindAddress: "127.0.0.1", StartTime: start},
		{Port: 3000, Protocol: "tcp", PID: 1234, ProcessName: "node", User: "eray", BindAddress: "::1", StartTime: start},
		{Port: 3000, Protocol: "tcp", PID: 1234, ProcessName: "node", User: "eray", BindAddress: "127.0.0.1", StartTime: start},
		{Port: 3000, Protocol: "tcp", PID: 1235, ProcessName: "node", User: "eray", BindAddress: "127.0.0.1", StartTime: worker},
		{Port: 5432, Protocol: "tcp", PID: 4321, ProcessName: "postgres", User: "postgres", BindAddress: "127.0.0.1", StartTime: worker},
	}
}

// openOverlay loads entries into a width×height model and presses x on the
// first row.
func openOverlay(t *testing.T, svc *mockProcessServiceKill, entries []listener.Listener, width, height int) Model {
	t.Helper()
	m := New(mockScanner{}, svc)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	updated, _ = updated.(Model).Update(portsLoadedMsg{entries: entries})
	m, _ = press(t, updated.(Model), keyRune('x'))
	if !strings.Contains(viewOf(m), confirmPrompt) {
		t.Fatalf("expected the Kill Impact overlay, got:\n%s", viewOf(m))
	}
	return m
}

// lineWith returns the first view line containing s, or "".
func lineWith(view, s string) string {
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, s) {
			return line
		}
	}
	return ""
}

func TestKillOverlayHeaderIdentifiesTheOwnerProcess(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, overlayEntries(), 120, 40)

	v := viewOf(m)
	for _, want := range []string{"Kill node (PID 1234)?", "user eray", "up 2h 5m"} {
		if !strings.Contains(v, want) {
			t.Fatalf("expected %q in the overlay header, got:\n%s", want, v)
		}
	}
}

func TestKillOverlayListsListenersHeldByThisProcessSortedByPortThenAddress(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, overlayEntries(), 120, 40)

	v := viewOf(m)
	if !strings.Contains(v, "Listeners held by this process") {
		t.Fatalf("expected the list title, got:\n%s", v)
	}
	last := -1
	for _, addr := range []string{"127.0.0.1:3000", "[::1]:3000", "127.0.0.1:3001"} {
		i := strings.Index(v, addr)
		if i < 0 {
			t.Fatalf("expected %s in the overlay, got:\n%s", addr, v)
		}
		if i < last {
			t.Fatalf("expected %s after the Listeners before it, got:\n%s", addr, v)
		}
		last = i
	}
	if strings.Contains(v, "127.0.0.1:5432") {
		t.Fatalf("expected postgres's Listener left out, got:\n%s", v)
	}
	if strings.Count(v, "127.0.0.1:3000") != 1 {
		t.Fatalf("expected the shared Listener listed once, got:\n%s", v)
	}
}

func TestKillOverlayMarksListenersAnotherOwnerProcessAlsoHolds(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, overlayEntries(), 120, 40)

	v := viewOf(m)
	if line := lineWith(v, "127.0.0.1:3000"); !strings.Contains(line, "may stay open") {
		t.Fatalf("expected 127.0.0.1:3000 marked as may stay open, got line %q", line)
	}
	for _, addr := range []string{"[::1]:3000", "127.0.0.1:3001"} {
		if line := lineWith(v, addr); strings.Contains(line, "may stay open") {
			t.Fatalf("expected %s not marked, got line %q", addr, line)
		}
	}
}

// manyListeners returns n Listeners on ports 4000.. held by one node process.
func manyListeners(n int) []listener.Listener {
	start := listener.StartTimeAt(1_700_000_000_000)
	ls := make([]listener.Listener, 0, n)
	for i := range n {
		ls = append(ls, listener.Listener{
			Port: uint16(4000 + i), Protocol: "tcp", PID: 1234, ProcessName: "node",
			User: "eray", BindAddress: "127.0.0.1", StartTime: start,
		})
	}
	return ls
}

func TestKillOverlayCutsTheListAfterTenEntries(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, manyListeners(13), 120, 40)

	v := viewOf(m)
	for i := range 10 {
		if addr := fmt.Sprintf("127.0.0.1:%d", 4000+i); !strings.Contains(v, addr) {
			t.Fatalf("expected %s in the overlay, got:\n%s", addr, v)
		}
	}
	if strings.Contains(v, "127.0.0.1:4010") {
		t.Fatalf("expected the 11th Listener cut, got:\n%s", v)
	}
	if !strings.Contains(v, "+3 more") {
		t.Fatalf("expected +3 more, got:\n%s", v)
	}
}

func TestKillOverlayShowsTenEntriesWithoutCutOff(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, manyListeners(10), 120, 40)

	v := viewOf(m)
	if !strings.Contains(v, "127.0.0.1:4009") || strings.Contains(v, "more") {
		t.Fatalf("expected all ten Listeners and no cut-off, got:\n%s", v)
	}
}

func TestKillOverlayFitsTheMinimumTerminalAndStillCountsTheRest(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, manyListeners(13), 60, 15)

	v := viewOf(m)
	box := overlayBoxOf(t, v)
	if h := box.bottom - box.top + 1; h > 15 {
		t.Fatalf("expected the overlay to fit 15 rows, got %d:\n%s", h, v)
	}
	if box.width > 60 {
		t.Fatalf("expected the overlay to fit 60 columns, got %d:\n%s", box.width, v)
	}
	shown := 0
	for i := range 13 {
		if strings.Contains(v, fmt.Sprintf("127.0.0.1:%d", 4000+i)) {
			shown++
		}
	}
	if shown == 0 || !strings.Contains(v, fmt.Sprintf("+%d more", 13-shown)) {
		t.Fatalf("expected some Listeners and +%d more, got:\n%s", 13-shown, v)
	}
	for _, want := range []string{"Kill node (PID 1234)?", confirmPrompt} {
		if !strings.Contains(v, want) {
			t.Fatalf("expected %q at the minimum size, got:\n%s", want, v)
		}
	}
}

// overlayBox is where the overlay's border sits in a rendered view.
type overlayBox struct {
	top, bottom, left, width int
}

func overlayBoxOf(t *testing.T, view string) overlayBox {
	t.Helper()
	box := overlayBox{top: -1, bottom: -1}
	for i, line := range strings.Split(stripANSI(view), "\n") {
		if j := strings.Index(line, "╭"); j >= 0 && box.top < 0 {
			end := strings.Index(line, "╮")
			box.top = i
			box.left = lipgloss.Width(line[:j])
			box.width = lipgloss.Width(line[j:end]) + 1
		}
		if strings.Contains(line, "╰") {
			box.bottom = i
		}
	}
	if box.top < 0 || box.bottom < 0 {
		t.Fatalf("expected a bordered overlay, got:\n%s", view)
	}
	return box
}

func TestKillOverlayIsCenteredOverTheTable(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, overlayEntries(), 120, 40)

	v := viewOf(m)
	box := overlayBoxOf(t, v)
	if right := 120 - box.left - box.width; abs(right-box.left) > 1 {
		t.Fatalf("expected the overlay centered horizontally, got %d columns left and %d right", box.left, right)
	}
	if below := 40 - 1 - box.bottom; abs(below-box.top) > 1 {
		t.Fatalf("expected the overlay centered vertically, got %d rows above and %d below", box.top, below)
	}
	if !strings.HasPrefix(stripANSI(v), "portui") || !strings.Contains(stripANSI(v), "postgres") {
		t.Fatalf("expected the table screen behind the overlay, got:\n%s", v)
	}
}

func TestKillOverlayContentsStayFrozenAcrossARefresh(t *testing.T) {
	m := openOverlay(t, &mockProcessServiceKill{}, overlayEntries(), 120, 40)

	// The refreshed scan drops 3001 and the worker, and adds 4000.
	refreshed := overlayEntries()[1:3]
	added := refreshed[0]
	added.Port, added.BindAddress = 4000, "127.0.0.1"
	refreshed = append(refreshed, added)
	updated, _ := m.Update(portsLoadedMsg{entries: refreshed})
	m = updated.(Model)

	v := viewOf(m)
	if !strings.Contains(v, "127.0.0.1:3001") || strings.Contains(v, "127.0.0.1:4000") {
		t.Fatalf("expected the list frozen as opened, got:\n%s", v)
	}
	if line := lineWith(v, "127.0.0.1:3000"); !strings.Contains(line, "may stay open") {
		t.Fatalf("expected the may-stay-open mark frozen as opened, got line %q", line)
	}
}

func TestSecondConfirmWhileTheKillRunsSendsNoSecondKill(t *testing.T) {
	for _, second := range []tea.KeyPressMsg{keyRune('y'), keyShifted('y', 'Y')} {
		svc := &mockProcessServiceKill{}
		m := openOverlay(t, svc, overlayEntries(), 120, 40)

		m, first := press(t, m, keyRune('y'))
		if !strings.Contains(viewOf(m), "Killing…") {
			t.Fatalf("expected the overlay to show the kill running, got:\n%s", viewOf(m))
		}
		if strings.Contains(viewOf(m), confirmPrompt) {
			t.Fatalf("expected no confirm prompt while the kill runs, got:\n%s", viewOf(m))
		}
		m, again := press(t, m, second)
		for _, cmd := range []tea.Cmd{first, again} {
			if cmd != nil {
				cmd()
			}
		}
		if len(svc.killedPIDs) != 1 {
			t.Fatalf("expected exactly one kill, got %v", svc.killedPIDs)
		}
		_ = m
	}
}

func TestKillOverlayIgnoresCancelWhileTheKillRuns(t *testing.T) {
	svc := &mockProcessServiceKill{}
	m := openOverlay(t, svc, overlayEntries(), 120, 40)

	m, first := press(t, m, keyRune('y'))
	m, _ = press(t, m, keyRune('n'), keyRune('x'), keyRune('y'))
	if !strings.Contains(viewOf(m), "Killing…") {
		t.Fatalf("expected the kill still shown as running, got:\n%s", viewOf(m))
	}

	updated, _ := m.Update(first())
	m = updated.(Model)
	if v := viewOf(m); strings.Contains(v, "Killing…") || !strings.Contains(v, "✓ Killed node (PID 1234)") {
		t.Fatalf("expected the overlay closed with the outcome, got:\n%s", v)
	}
	if len(svc.killedPIDs) != 1 {
		t.Fatalf("expected exactly one kill, got %v", svc.killedPIDs)
	}
}

func stripANSI(s string) string {
	return ansi.Strip(s)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
