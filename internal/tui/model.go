package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/process"
	"github.com/edereagzi/portui/internal/scanner"
)

type appState int

const (
	stateLoading appState = iota
	stateTable
	stateDetail
	stateSearch
	stateConfirmKill
)

type Model struct {
	scanner          scanner.Scanner
	processService   process.Service
	entries          []listener.Listener
	filtered         []listener.Listener
	table            table.Model
	state            appState
	width            int
	height           int
	err              error
	filterText       string
	filterInput      textinput.Model
	selectedEntry    *listener.Listener
	killImpact       []listener.ImpactListener
	killUptime       string
	killRunning      bool
	detailInfo       *process.Info
	statusMsg        string
	statusIsErr      bool
	showHelp         bool
	scanInFlight     bool
	refreshNeeded    bool
	detailReqID      int64
	detailPID        int32
	statusGeneration int64
}

func New(scanner scanner.Scanner, processService process.Service) Model {
	ti := textinput.New()
	ti.Placeholder = "Filter..."

	return Model{
		scanner:        scanner,
		processService: processService,
		table:          buildTable(nil, 0, 0),
		state:          stateLoading,
		filterInput:    ti,
		scanInFlight:   true,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(scanPortsCmd(m.scanner), tickCmd())
}

// killCheckTimeout bounds the Protected Process check run when x is pressed,
// so the UI never waits longer than this for it.
const killCheckTimeout = 2 * time.Second

// rebuildTable recomputes the displayed Listeners and the table rows, which
// are kept in the same order, and puts the cursor back on the row it was on
// (by row identity) when that row is still shown.
func (m *Model) rebuildTable() {
	var prevID *listener.ID
	if prev := m.selectedListener(); prev != nil {
		id := prev.ID()
		prevID = &id
	}
	m.filtered = listener.Search(listener.Merge(m.entries), m.filterText)
	m.table = buildTable(m.filtered, m.width, m.height)
	if prevID != nil {
		for i := range m.filtered {
			if m.filtered[i].ID() == *prevID {
				m.table.SetCursor(i)
				break
			}
		}
	}
}

// selectedListener returns the Listener on the row under the cursor, or nil
// when the table is empty.
func (m *Model) selectedListener() *listener.Listener {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.filtered) || i >= len(m.table.Rows()) {
		return nil
	}
	return &m.filtered[i]
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case portsLoadedMsg:
		m.entries = msg.entries
		m.err = nil
		m.scanInFlight = false
		if m.state == stateLoading {
			m.state = stateTable
		}
		m.rebuildTable()
		if m.refreshNeeded {
			m.refreshNeeded = false
			m.scanInFlight = true
			return m, scanPortsCmd(m.scanner)
		}
		return m, nil
	case tickMsg:
		if m.scanInFlight {
			return m, tickCmd()
		}
		m.scanInFlight = true
		return m, tea.Batch(scanPortsCmd(m.scanner), tickCmd())
	case killResultMsg:
		m.statusMsg, m.statusIsErr = formatKillOutcome(msg.entry, msg.outcome)
		m.exitConfirmKill()
		m.statusGeneration++
		cmds := []tea.Cmd{statusClearCmd(m.statusGeneration)}
		if m.scanInFlight {
			m.refreshNeeded = true
		} else {
			m.scanInFlight = true
			cmds = append(cmds, scanPortsCmd(m.scanner))
		}
		return m, tea.Batch(cmds...)
	case statusClearMsg:
		if m.statusGeneration == msg.generation {
			m.statusMsg = ""
			m.statusIsErr = false
		}
		return m, nil
	case processInfoLoadedMsg:
		if m.detailReqID != msg.reqID {
			return m, nil
		}
		if msg.err != nil {
			if m.state == stateDetail && m.detailPID == msg.pid {
				m.statusMsg = formatProcessInfoFailure(m.selectedEntry, msg.err)
				m.statusIsErr = true
				m.state = stateTable
				m.selectedEntry = nil
				m.detailInfo = nil
				m.detailPID = 0
				m.statusGeneration++
				return m, statusClearCmd(m.statusGeneration)
			}
			return m, nil
		}
		if m.state == stateDetail && m.detailPID == msg.pid {
			m.detailInfo = msg.info
		}
		return m, nil
	case errMsg:
		m.err = msg.err
		m.scanInFlight = false
		if m.state == stateLoading {
			m.state = stateTable
		}
		if m.refreshNeeded {
			m.refreshNeeded = false
			m.scanInFlight = true
			return m, scanPortsCmd(m.scanner)
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.rebuildTable()
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

// handleKey routes a key press. ctrl+c quits from every screen. The kill
// confirmation and search take every other key for themselves; the remaining
// screens (loading, table, detail) share the help overlay and q to quit.
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, Keys.ForceQuit) {
		return m, tea.Quit
	}

	switch m.state {
	case stateConfirmKill:
		return m.confirmKillKey(msg)
	case stateSearch:
		return m.searchKey(msg)
	}

	if key.Matches(msg, Keys.Help) {
		m.showHelp = !m.showHelp
		return m, nil
	}
	if m.showHelp {
		if key.Matches(msg, Keys.Back) {
			m.showHelp = false
		}
		return m, nil
	}
	if key.Matches(msg, Keys.Quit) {
		return m, tea.Quit
	}

	switch m.state {
	case stateDetail:
		return m.detailKey(msg)
	case stateTable:
		return m.tableKey(msg)
	}
	return m, nil
}

// confirmKillKey honors only Confirm and Cancel. Every other key, including q,
// enter and ?, is ignored so a stray keystroke can't quit or confirm while the
// user decides. Once confirmed, every key is ignored until the kill's outcome
// arrives, so a second y can't send a second kill.
func (m Model) confirmKillKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.killRunning {
		return m, nil
	}
	switch {
	case key.Matches(msg, Keys.Cancel):
		m.exitConfirmKill()
		return m, nil
	case key.Matches(msg, Keys.Confirm):
		entry := *m.selectedEntry
		m.statusMsg = fmt.Sprintf("Killing %s (PID %d)…", entry.ProcessName, entry.PID)
		m.statusIsErr = false
		m.statusGeneration++
		m.killRunning = true
		return m, killProcessCmd(m.processService, entry)
	}
	return m, nil
}

// searchKey sends every key except esc and enter to the filter, so no letter
// acts as a shortcut while the user types.
func (m Model) searchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, Keys.Back):
		m.closeSearch(true)
		return m, nil
	case key.Matches(msg, Keys.Enter):
		m.closeSearch(false)
		return m, nil
	}
	updatedTI, cmd := m.filterInput.Update(msg)
	m.filterInput = updatedTI
	m.filterText = m.filterInput.Value()
	m.rebuildTable()
	return m, cmd
}

func (m Model) detailKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, Keys.Back) || key.Matches(msg, Keys.Enter) {
		m.leaveDetail()
		return m, nil
	}
	if key.Matches(msg, Keys.Kill) && m.selectedEntry != nil {
		return m.startKill(*m.selectedEntry)
	}
	return m, nil
}

func (m Model) tableKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, Keys.Enter):
		entry := m.selectedListener()
		if entry == nil {
			return m, nil
		}
		if detailsUnavailable(entry) {
			m.statusMsg = formatDetailsUnavailable(entry)
			m.statusIsErr = true
			m.statusGeneration++
			return m, statusClearCmd(m.statusGeneration)
		}
		entryCopy := *entry
		m.selectedEntry = &entryCopy
		m.detailInfo = nil
		m.detailPID = entry.PID
		m.detailReqID++
		m.state = stateDetail
		return m, loadProcessInfoCmd(m.processService, m.detailReqID, entry.PID)
	case key.Matches(msg, Keys.Search):
		m.state = stateSearch
		return m, m.filterInput.Focus()
	case key.Matches(msg, Keys.Kill):
		entry := m.selectedListener()
		if entry == nil {
			return m, nil
		}
		return m.startKill(*entry)
	case key.Matches(msg, Keys.Refresh):
		if m.scanInFlight {
			m.refreshNeeded = true
			return m, nil
		}
		m.scanInFlight = true
		return m, scanPortsCmd(m.scanner)
	}
	// Remaining keys go to the table, which handles its own navigation
	// keymap (j/k, g/G, Home/End, PgUp/PgDn, ctrl+u/d) and ignores the rest.
	updatedTable, cmd := m.table.Update(msg)
	m.table = updatedTable
	return m, cmd
}

// startKill opens the Kill Impact overlay for entry's Owner Process, unless
// the row has no known Owner Process or the process layer refuses the kill
// up front (a Protected Process, or an identity it can't verify). A refusal
// shows in the table's status line.
func (m Model) startKill(entry listener.Listener) (tea.Model, tea.Cmd) {
	if entry.PID <= 0 {
		return m.showStatusError("✗ Kill not available for this entry on current OS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), killCheckTimeout)
	defer cancel()
	if outcome, refused := m.processService.CheckKill(ctx, process.TargetOf(entry)); refused {
		msg, _ := formatKillOutcome(entry, outcome)
		return m.showStatusError(msg)
	}
	// The overlay's contents come from the latest scan and stay frozen
	// while it is open; the identity check covers anything that changes.
	m.selectedEntry = &entry
	m.killImpact = listener.KillImpact(m.entries, entry.Owner())
	m.killUptime = "unknown"
	if entry.StartTime.Known() {
		m.killUptime = formatUptime(entry.StartTime.UnixMilli())
	}
	m.killRunning = false
	m.state = stateConfirmKill
	return m, nil
}

// leaveDetail closes the process detail screen and returns to the table.
func (m *Model) leaveDetail() {
	m.state = stateTable
	m.detailInfo = nil
}

// showStatusError shows msg as an error in the status line until it clears.
// The detail screen has no status line, so from there it returns to the
// table first.
func (m Model) showStatusError(msg string) (tea.Model, tea.Cmd) {
	if m.state == stateDetail {
		m.leaveDetail()
	}
	m.statusMsg = msg
	m.statusIsErr = true
	m.statusGeneration++
	return m, statusClearCmd(m.statusGeneration)
}

// exitConfirmKill closes the Kill Impact overlay and returns to the table.
func (m *Model) exitConfirmKill() {
	m.selectedEntry = nil
	m.killImpact = nil
	m.killUptime = ""
	m.killRunning = false
	m.state = stateTable
}

// closeSearch leaves search for the table. With clear it also drops the
// filter; without it the filter stays applied.
func (m *Model) closeSearch(clear bool) {
	m.state = stateTable
	m.filterInput.Blur()
	if clear {
		m.filterText = ""
		m.filterInput.SetValue("")
		m.rebuildTable()
	}
}

func (m Model) View() tea.View {
	if m.width > 0 && m.height > 0 && (m.width < 60 || m.height < 15) {
		view := tea.NewView(EmptyStateStyle.Render("Terminal too small. Minimum: 60×15"))
		view.AltScreen = true
		return view
	}

	var content string
	switch m.state {
	case stateTable, stateSearch:
		content = m.renderTableView(m.width)
	case stateConfirmKill:
		content = m.killOverlayOver(m.renderTableView(m.width))
	case stateDetail:
		content = m.detailView()
	default:
		content = m.loadingView()
	}

	if m.showHelp {
		content = m.helpOverlayView()
	}

	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m Model) helpOverlayView() string {
	header := AppTitle
	helpDialog := renderHelpOverlay(0, 0)
	footer := MutedStyle.Render(m.footerHints())
	return lipgloss.JoinVertical(lipgloss.Left, header, helpDialog, footer)
}

func (m Model) detailView() string {
	header := AppTitle
	detail := renderDetailPanel(m.detailInfo, m.selectedEntry, m.width)
	footer := MutedStyle.Render(m.footerHints())

	top := lipgloss.JoinVertical(lipgloss.Left, header, detail)

	if m.height > 0 {
		gap := m.height - lipgloss.Height(top) - lipgloss.Height(footer)
		if gap > 0 {
			top += strings.Repeat("\n", gap)
		}
	}

	return lipgloss.JoinVertical(lipgloss.Left, top, footer)
}

func (m Model) loadingView() string {
	content := EmptyStateStyle.Render("Loading ports...")
	if m.err != nil {
		content = lipgloss.JoinVertical(lipgloss.Left, content, ErrorStyle.Render(fmt.Sprintf("error: %v", m.err)))
	}

	if m.width <= 0 || m.height <= 0 {
		return content
	}

	return lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(content)
}

func (m Model) renderTableView(width int) string {
	body := m.table.View()
	if len(m.filtered) == 0 && m.filterText != "" {
		body = EmptyStateStyle.Render("No matching ports.")
	} else if len(m.entries) == 0 {
		body = EmptyStateStyle.Render("No listening TCP ports found.\nTip: Start a server and it will appear here.")
	}

	renderWidth := width
	if renderWidth <= 0 {
		renderWidth = m.width
	}

	header := AppTitle
	statusBar := renderStatusBar(m.statusLeft(), m.statusRight(), renderWidth)
	footer := MutedStyle.Render(m.footerHints())

	topParts := []string{header}
	if m.state == stateSearch {
		topParts = append(topParts, SearchInputStyle.Render(m.filterInput.View()))
	}
	topParts = append(topParts, body)

	top := lipgloss.JoinVertical(lipgloss.Left, topParts...)
	bottom := lipgloss.JoinVertical(lipgloss.Left, statusBar, footer)

	if m.height > 0 {
		gap := m.height - lipgloss.Height(top) - lipgloss.Height(bottom)
		if gap > 0 {
			top += strings.Repeat("\n", gap)
		}
	}

	view := lipgloss.JoinVertical(lipgloss.Left, top, bottom)
	if width > 0 {
		return lipgloss.NewStyle().Width(width).Render(view)
	}
	return view
}

func (m Model) footerHints() string {
	if m.showHelp {
		return "?/esc: close help"
	}
	switch m.state {
	case stateSearch:
		return "enter: apply filter  |  esc: clear & close  |  ctrl+c: quit"
	case stateConfirmKill:
		if m.killRunning {
			return "killing…  |  ctrl+c: quit"
		}
		return "y: confirm kill  |  n/esc: cancel"
	case stateDetail:
		return "x: kill  |  esc: back  |  ?: help  |  q: quit"
	default:
		return "↑/↓: navigate  |  enter: detail  |  x: kill  |  /: search  |  ?: help  |  q: quit"
	}
}

func (m Model) statusLeft() string {
	if m.err != nil {
		return ErrorStyle.Render(formatScanStatus(m.err, len(m.entries)))
	}
	if m.statusMsg != "" {
		style := SuccessStyle
		if m.statusIsErr {
			style = ErrorStyle
		}
		return style.Render(m.statusMsg)
	}
	if m.filterText != "" {
		return fmt.Sprintf("Filter: %q (%d of %d)", m.filterText, len(m.filtered), len(m.entries))
	}
	return fmt.Sprintf("%d ports", len(m.filtered))
}

// statusRight signals that the list is live and refreshes on its own.
func (m Model) statusRight() string {
	return fmt.Sprintf("↻ %ds", int(refreshInterval.Seconds()))
}

func renderStatusBar(left, right string, width int) string {
	if width <= 0 {
		content := strings.TrimSpace(strings.Join([]string{left, right}, " "))
		return StatusBarStyle.Render(content)
	}

	innerWidth := width - 2
	if innerWidth < 1 {
		innerWidth = width
	}

	rightWidth := lipgloss.Width(right)
	leftLimit := innerWidth - rightWidth - 1
	if leftLimit < 0 {
		leftLimit = 0
	}
	left = truncateStatus(left, leftLimit)

	gap := innerWidth - lipgloss.Width(left) - rightWidth
	if gap < 1 {
		gap = 1
	}

	return StatusBarStyle.Width(width).Render(left + strings.Repeat(" ", gap) + right)
}

func truncateStatus(s string, maxWidth int) string {
	if maxWidth <= 0 || lipgloss.Width(s) <= maxWidth {
		return s
	}

	if maxWidth == 1 {
		return "…"
	}

	runes := []rune(s)
	for len(runes) > 0 {
		candidate := string(runes) + "…"
		if lipgloss.Width(candidate) <= maxWidth {
			return candidate
		}
		runes = runes[:len(runes)-1]
	}

	return "…"
}
