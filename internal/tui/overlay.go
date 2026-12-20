package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/edereagzi/portui/internal/listener"
)

// killImpactLimit is how many Listeners the Kill Impact overlay lists before
// it ends the list with "+N more".
const killImpactLimit = 10

const mayStayOpen = "may stay open"

// killOverlay is the Kill Impact overlay's state. Its contents come from the
// latest scan when it opens and stay frozen while it is open; the identity
// check covers anything that changes in the meantime.
type killOverlay struct {
	// target is the Listener whose Owner Process the overlay offers to kill.
	target listener.Listener
	// uptime is how long the Owner Process had been running at opening.
	uptime string
	// impact is the Owner Process's Kill Impact.
	impact []listener.ImpactListener
	// running is set once the kill is confirmed, until its outcome arrives.
	running bool
}

// killOverlayOver draws the Kill Impact overlay centered over base, the
// table screen.
func (m Model) killOverlayOver(base string) string {
	if m.kill == nil {
		return base
	}
	box := m.kill.view(m.width, m.height)
	x := max(0, (lipgloss.Width(base)-lipgloss.Width(box))/2)
	y := max(0, (lipgloss.Height(base)-lipgloss.Height(box))/2)
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(base),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}

// view renders the Kill Impact overlay: a header identifying the
// Owner Process, the Listeners it holds, and the prompt (or, once confirmed,
// that the kill is running). With a known width and height the box fits
// inside them; at small heights the list is cut sooner, still ending with
// "+N more".
func (o *killOverlay) view(width, height int) string {
	entry := o.target
	// Border (2) and horizontal padding (4), plus a column of margin each side.
	innerWidth := 0
	if width > 0 {
		innerWidth = max(1, width-8)
	}
	fit := func(s string) string {
		if innerWidth > 0 {
			return truncateStatus(s, innerWidth)
		}
		return s
	}

	user := entry.User
	if user == "" {
		user = "unknown"
	}
	prompt := confirmKillPrompt
	if o.running {
		prompt = "Killing…"
	}

	header := []string{
		ErrorStyle.Render(fit(fmt.Sprintf("Kill %s (PID %d)?", entry.ProcessName, entry.PID))),
		MutedStyle.Render(fit(fmt.Sprintf("user %s · up %s", user, o.uptime))),
	}
	footer := []string{"", fit(prompt)}

	// Rows left for the list: the screen minus the border, header, a blank
	// line, the list title and the footer.
	maxRows := 0
	if height > 0 {
		maxRows = max(2, height-2-len(header)-2-len(footer))
	}

	lines := append([]string{}, header...)
	lines = append(lines, "", fit("Listeners held by this process:"))
	lines = append(lines, impactLines(o.impact, maxRows, innerWidth)...)
	lines = append(lines, footer...)

	return ConfirmDialogStyle.Render(strings.Join(lines, "\n"))
}

// impactLines lists the Kill Impact one Listener per line as bind:port,
// marking the ones another Owner Process also holds. It lists at most
// killImpactLimit Listeners, and when maxRows is positive uses at most
// maxRows lines; whatever is left out is counted in a final "+N more".
func impactLines(impact []listener.ImpactListener, maxRows, innerWidth int) []string {
	if len(impact) == 0 {
		return []string{MutedStyle.Render("  none in the latest scan")}
	}

	limit := killImpactLimit
	if maxRows > 0 && len(impact) > maxRows {
		limit = min(limit, maxRows-1)
	}
	shown := impact
	if len(shown) > limit {
		shown = shown[:limit]
	}

	addrWidth, anyShared := 0, false
	for _, il := range shown {
		addrWidth = max(addrWidth, lipgloss.Width(il.Listener.Address()))
		anyShared = anyShared || il.Shared
	}
	markWidth := 0
	if anyShared {
		markWidth = 2 + len(mayStayOpen)
	}
	if innerWidth > 0 {
		addrWidth = max(1, min(addrWidth, innerWidth-2-markWidth))
	}

	lines := make([]string, 0, len(shown)+1)
	for _, il := range shown {
		addr := truncateStatus(il.Listener.Address(), addrWidth)
		line := "  " + addr
		if il.Shared {
			line += strings.Repeat(" ", addrWidth-lipgloss.Width(addr)+2) + MutedStyle.Render(mayStayOpen)
		}
		lines = append(lines, line)
	}
	if more := len(impact) - len(shown); more > 0 {
		lines = append(lines, MutedStyle.Render(fmt.Sprintf("  +%d more", more)))
	}
	return lines
}
