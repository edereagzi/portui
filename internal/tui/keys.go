package tui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
)

// keyMap defines all keyboard shortcuts for portui. Each binding's help is
// what the help overlay and the README key table show, so it names exactly
// the keys the binding handles.
type keyMap struct {
	// Nav is the table's navigation keymap; the table handles these keys.
	Nav     table.KeyMap
	Enter   key.Binding
	Kill    key.Binding
	Confirm key.Binding
	Cancel  key.Binding
	Search  key.Binding
	Refresh key.Binding
	Help    key.Binding
	Back    key.Binding
	// Quit applies on the loading, table and detail screens, where q is not
	// typed into anything.
	Quit key.Binding
	// ForceQuit is the part of Quit that works on every screen, including
	// search and the kill confirmation. Quit's help entry covers it.
	ForceQuit key.Binding
}

// Keys is the application-wide keymap.
var Keys = keyMap{
	Nav: navKeyMap(),
	Enter: key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("Enter", "Show process detail"),
	),
	Kill: key.NewBinding(
		key.WithKeys("x"),
		key.WithHelp("x", "Kill process"),
	),
	Confirm: key.NewBinding(
		key.WithKeys("y", "Y"),
		key.WithHelp("y / Y", "Confirm kill"),
	),
	Cancel: key.NewBinding(
		key.WithKeys("n", "N", "esc"),
		key.WithHelp("n / N / Esc", "Cancel kill"),
	),
	Search: key.NewBinding(
		key.WithKeys("/"),
		key.WithHelp("/", "Search/filter"),
	),
	Refresh: key.NewBinding(
		key.WithKeys("r"),
		key.WithHelp("r", "Refresh"),
	),
	Help: key.NewBinding(
		key.WithKeys("?"),
		key.WithHelp("?", "Toggle help"),
	),
	Back: key.NewBinding(
		key.WithKeys("esc"),
		key.WithHelp("Esc", "Back / close"),
	),
	Quit: key.NewBinding(
		key.WithKeys("q", "ctrl+c"),
		key.WithHelp("q / Ctrl+C", "Quit (Ctrl+C on every screen)"),
	),
	ForceQuit: key.NewBinding(
		key.WithKeys("ctrl+c"),
	),
}

// navKeyMap is the table's default navigation keymap with portui's help text.
func navKeyMap() table.KeyMap {
	nav := table.DefaultKeyMap()
	nav.LineDown.SetHelp("j / ↓", "Move down")
	nav.LineUp.SetHelp("k / ↑", "Move up")
	nav.GotoTop.SetHelp("g / Home", "Jump to top")
	nav.GotoBottom.SetHelp("G / End", "Jump to bottom")
	nav.PageUp.SetHelp("PgUp", "Page up")
	nav.PageDown.SetHelp("PgDn", "Page down")
	return nav
}

// FullHelp lists every binding shown in the help overlay, in display order.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Nav.LineDown, k.Nav.LineUp, k.Nav.GotoTop, k.Nav.GotoBottom, k.Nav.PageUp, k.Nav.PageDown},
		{k.Enter, k.Kill, k.Confirm, k.Cancel},
		{k.Search, k.Refresh, k.Help, k.Back, k.Quit},
	}
}
