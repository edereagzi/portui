package tui

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
)

// Key-press helpers that mirror what the terminal actually sends.

func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func keyShifted(r rune, upper rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, ShiftedCode: upper, Mod: tea.ModShift, Text: string(upper)}
}

func keyCtrlC() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
}

func keyEsc() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyEscape}
}

func keyEnter() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyEnter}
}

// press feeds keys to the model one by one and returns the final model and
// the command returned by the last key.
func press(t *testing.T, m Model, keys ...tea.KeyPressMsg) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var updated tea.Model
		updated, cmd = m.Update(k)
		m = updated.(Model)
	}
	return m, cmd
}

// isQuit reports whether cmd quits the program.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func viewOf(m Model) string {
	return m.View().Content
}

func keysTestEntries() []listener.Listener {
	return []listener.Listener{
		{Port: 5432, Protocol: "tcp", PID: 4321, ProcessName: "postgres", User: "postgres", BindAddress: "0.0.0.0"},
		{Port: 6333, Protocol: "tcp", PID: 5555, ProcessName: "qdrant", User: "eray", BindAddress: "127.0.0.1"},
		{Port: 8080, Protocol: "tcp", PID: 1234, ProcessName: "api-server", User: "eray", BindAddress: "127.0.0.1"},
	}
}

func newKeysTestModel(svc *mockProcessServiceKill) Model {
	m := New(mockScanner{}, svc)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.(Model).Update(portsLoadedMsg{entries: keysTestEntries()})
	return updated.(Model)
}

func TestSearchTypingQGoesIntoFilterAndDoesNotQuit(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, cmd := press(t, m, keyRune('/'), keyRune('q'))

	if isQuit(cmd) {
		t.Fatal("typing q in search must not quit")
	}
	v := viewOf(m)
	if !strings.Contains(v, "qdrant") {
		t.Fatalf("expected qdrant to match filter %q, got view:\n%s", "q", v)
	}
	if strings.Contains(v, "api-server") {
		t.Fatalf("expected api-server to be filtered out by %q, got view:\n%s", "q", v)
	}
	if !strings.Contains(v, `Filter: "q"`) {
		t.Fatalf("expected filter indicator for %q, got view:\n%s", "q", v)
	}
}

func TestCtrlCQuitsFromSearch(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	_, cmd := press(t, m, keyRune('/'), keyRune('p'), keyCtrlC())

	if !isQuit(cmd) {
		t.Fatal("expected ctrl+c to quit from search")
	}
}

func TestCtrlCQuitsFromKillConfirmation(t *testing.T) {
	svc := &mockProcessServiceKill{}
	m := newKeysTestModel(svc)

	_, cmd := press(t, m, keyRune('x'), keyCtrlC())

	if !isQuit(cmd) {
		t.Fatal("expected ctrl+c to quit from the kill confirmation")
	}
	if len(svc.killedPIDs) != 0 {
		t.Fatalf("expected no kill, got %v", svc.killedPIDs)
	}
}

func TestQQuitsFromLoading(t *testing.T) {
	m := New(mockScanner{}, &mockProcessServiceKill{})
	if !strings.Contains(viewOf(m), "Loading ports...") {
		t.Fatalf("expected loading screen, got:\n%s", viewOf(m))
	}

	_, cmd := press(t, m, keyRune('q'))

	if !isQuit(cmd) {
		t.Fatal("expected q to quit while loading")
	}
}

func TestQQuitsFromTable(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	_, cmd := press(t, m, keyRune('q'))

	if !isQuit(cmd) {
		t.Fatal("expected q to quit from the table")
	}
}

func TestQQuitsFromDetail(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, _ = press(t, m, keyEnter())
	if !strings.Contains(viewOf(m), "Process Detail") {
		t.Fatalf("expected detail screen, got:\n%s", viewOf(m))
	}
	_, cmd := press(t, m, keyRune('q'))

	if !isQuit(cmd) {
		t.Fatal("expected q to quit from the detail screen")
	}
}

const confirmPrompt = "[y]es / [n]o"

func TestKillConfirmationIgnoresQAndEnterAndOtherKeys(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{"q", keyRune('q')},
		{"enter", keyEnter()},
		{"x", keyRune('x')},
		{"a", keyRune('a')},
		{"?", keyRune('?')},
		{"/", keyRune('/')},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockProcessServiceKill{}
			m := newKeysTestModel(svc)
			m, _ = press(t, m, keyRune('x'))
			before := viewOf(m)
			if !strings.Contains(before, confirmPrompt) {
				t.Fatalf("expected kill confirmation, got:\n%s", before)
			}

			m, cmd := press(t, m, tc.key)

			if cmd != nil {
				msg := cmd()
				if _, ok := msg.(tea.QuitMsg); ok {
					t.Fatalf("%s on the kill confirmation must not quit", tc.name)
				}
				t.Fatalf("%s on the kill confirmation must do nothing, got command returning %T", tc.name, msg)
			}
			if len(svc.killedPIDs) != 0 {
				t.Fatalf("%s on the kill confirmation must not kill, got %v", tc.name, svc.killedPIDs)
			}
			if after := viewOf(m); after != before {
				t.Fatalf("%s on the kill confirmation must leave the dialog unchanged, got:\n%s", tc.name, after)
			}
		})
	}
}

func TestKillConfirmationConfirmKeysIssueKill(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{"y", keyRune('y')},
		{"Y", keyShifted('y', 'Y')},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockProcessServiceKill{}
			m := newKeysTestModel(svc)
			// Table is sorted by port, so the cursor starts on postgres (5432).
			m, _ = press(t, m, keyRune('x'))

			m, cmd := press(t, m, tc.key)
			if cmd == nil {
				t.Fatalf("expected %s to issue a kill command", tc.name)
			}
			if _, ok := cmd().(killResultMsg); !ok {
				t.Fatalf("expected %s to issue a kill, got command returning %T", tc.name, cmd())
			}
			if len(svc.killedPIDs) != 1 || svc.killedPIDs[0] != 4321 {
				t.Fatalf("expected PID 4321 to be killed, got %v", svc.killedPIDs)
			}
			if !strings.Contains(viewOf(m), "Killing postgres (PID 4321)") {
				t.Fatalf("expected pending kill status, got:\n%s", viewOf(m))
			}
		})
	}
}

func TestKillConfirmationCancelKeysReturnToTable(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{"n", keyRune('n')},
		{"N", keyShifted('n', 'N')},
		{"esc", keyEsc()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockProcessServiceKill{}
			m := newKeysTestModel(svc)
			m, _ = press(t, m, keyRune('x'))

			m, cmd := press(t, m, tc.key)

			if cmd != nil {
				t.Fatalf("expected %s to cancel without a command, got command returning %T", tc.name, cmd())
			}
			if len(svc.killedPIDs) != 0 {
				t.Fatalf("expected no kill after %s, got %v", tc.name, svc.killedPIDs)
			}
			v := viewOf(m)
			if strings.Contains(v, confirmPrompt) {
				t.Fatalf("expected confirmation to close after %s, got:\n%s", tc.name, v)
			}
			if !strings.Contains(v, "3 ports") || !strings.Contains(v, "x: kill") {
				t.Fatalf("expected table after %s, got:\n%s", tc.name, v)
			}
		})
	}
}

func TestSearchSendsEveryPrintableKeyToFilter(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, cmd := press(t, m, keyRune('/'), keyRune('q'), keyRune('?'), keyRune('x'), keyRune('r'), keyRune('/'), keyShifted('y', 'Y'))

	if isQuit(cmd) {
		t.Fatal("typing in search must not quit")
	}
	v := viewOf(m)
	if want := `Filter: "q?xr/Y"`; !strings.Contains(v, want) {
		t.Fatalf("expected %s in view, got:\n%s", want, v)
	}
	if strings.Contains(v, "Keybindings") {
		t.Fatalf("expected ? in search not to open help, got:\n%s", v)
	}
}

func TestSearchEnterKeepsFilterAndEscClearsIt(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, _ = press(t, m, keyRune('/'), keyRune('q'), keyEnter())
	v := viewOf(m)
	if !strings.Contains(v, `Filter: "q"`) || strings.Contains(v, "api-server") {
		t.Fatalf("expected enter to keep filter %q, got:\n%s", "q", v)
	}
	if !strings.Contains(v, "x: kill") {
		t.Fatalf("expected enter to return to the table, got:\n%s", v)
	}

	m, _ = press(t, m, keyRune('/'), keyEsc())
	v = viewOf(m)
	if strings.Contains(v, "Filter:") || !strings.Contains(v, "api-server") || !strings.Contains(v, "3 ports") {
		t.Fatalf("expected esc to clear the filter and show every Listener, got:\n%s", v)
	}
}

func TestHelpOverlayListsConfirmCancelAndBothQuitKeys(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, _ = press(t, m, keyRune('?'))
	v := viewOf(m)

	for _, want := range []string{
		"Keybindings",
		"y / Y        Confirm kill",
		"n / N / Esc  Cancel kill",
		"q / Ctrl+C   Quit",
	} {
		if !strings.Contains(v, want) {
			t.Fatalf("expected help overlay to contain %q, got:\n%s", want, v)
		}
	}
}

// fullHelpRows flattens Keys.FullHelp into "key → action" pairs in display order.
func fullHelpRows() [][2]string {
	var rows [][2]string
	for _, group := range Keys.FullHelp() {
		for _, b := range group {
			h := b.Help()
			rows = append(rows, [2]string{h.Key, h.Desc})
		}
	}
	return rows
}

func TestFullHelpListsConfirmCancelAndBothQuitKeys(t *testing.T) {
	var entries []string
	for _, row := range fullHelpRows() {
		entries = append(entries, row[0]+" "+row[1])
	}
	all := strings.Join(entries, "\n")

	for _, want := range []string{"y / Y Confirm kill", "n / N / Esc Cancel kill", "q / Ctrl+C Quit"} {
		if !strings.Contains(all, want) {
			t.Fatalf("expected full help to contain %q, got:\n%s", want, all)
		}
	}
}

// helpKeyName maps a key as written in help ("Ctrl+C", "↓", "PgDn") to the
// key name bubbletea reports for it.
func helpKeyName(label string) string {
	switch label {
	case "↑":
		return "up"
	case "↓":
		return "down"
	case "PgDn":
		return "pgdown"
	}
	if len([]rune(label)) == 1 {
		return label
	}
	return strings.ToLower(label)
}

func TestFullHelpAdvertisesOnlyKeysTheBindingHandles(t *testing.T) {
	for _, group := range Keys.FullHelp() {
		for _, b := range group {
			h := b.Help()
			for _, label := range strings.Split(h.Key, " / ") {
				name := helpKeyName(label)
				if !slices.Contains(b.Keys(), name) {
					t.Errorf("help %q for %q advertises %q, but the binding only handles %v", h.Key, h.Desc, label, b.Keys())
				}
			}
		}
	}
}

func TestHelpOverlayListsEveryFullHelpEntry(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, _ = press(t, m, keyRune('?'))
	v := viewOf(m)

	for _, row := range fullHelpRows() {
		if !regexp.MustCompile(regexp.QuoteMeta(row[0]) + ` +` + regexp.QuoteMeta(row[1])).MatchString(v) {
			t.Errorf("expected help overlay to list %q → %q, got:\n%s", row[0], row[1], v)
		}
	}
}

func TestReadmeKeyTableMatchesFullHelp(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout with core.autocrlf has CRLF line endings.
	text := strings.ReplaceAll(string(readme), "\r\n", "\n")
	_, section, ok := strings.Cut(text, "## Keybindings\n")
	if !ok {
		t.Fatal("README has no Keybindings section")
	}
	var got [][2]string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "## ") {
			break
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if !strings.HasPrefix(line, "|") || len(cells) != 2 || strings.HasPrefix(strings.TrimSpace(cells[0]), "---") || strings.TrimSpace(cells[0]) == "Key" {
			continue
		}
		got = append(got, [2]string{strings.TrimSpace(cells[0]), strings.TrimSpace(cells[1])})
	}

	if want := fullHelpRows(); !slices.Equal(got, want) {
		t.Fatalf("README key table drifted from the keymap help.\nREADME: %q\nkeymap: %q", got, want)
	}
}

func TestSearchFooterOnlyAdvertisesCtrlCForQuit(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, _ = press(t, m, keyRune('/'))
	v := viewOf(m)

	if strings.Contains(v, "q: quit") {
		t.Fatalf("search footer must not advertise q: quit, got:\n%s", v)
	}
	if !strings.Contains(v, "ctrl+c: quit") {
		t.Fatalf("expected search footer to advertise ctrl+c: quit, got:\n%s", v)
	}
}

func TestHelpOverlaySwallowsQButCtrlCQuits(t *testing.T) {
	m := newKeysTestModel(&mockProcessServiceKill{})

	m, cmd := press(t, m, keyRune('?'), keyRune('q'))
	if isQuit(cmd) {
		t.Fatal("q on the help overlay must be swallowed, as before")
	}
	if !strings.Contains(viewOf(m), "Keybindings") {
		t.Fatalf("expected help overlay to stay open, got:\n%s", viewOf(m))
	}

	_, cmd = press(t, m, keyCtrlC())
	if !isQuit(cmd) {
		t.Fatal("expected ctrl+c to quit from the help overlay")
	}
}
