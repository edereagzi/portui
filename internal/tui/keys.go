package tui

import "charm.land/bubbles/v2/key"

// keyMap defines all keyboard shortcuts for portui.
type keyMap struct {
	Up        key.Binding
	Down      key.Binding
	Enter     key.Binding
	Kill      key.Binding
	Search    key.Binding
	Back      key.Binding
	Confirm   key.Binding
	Cancel    key.Binding
	Quit      key.Binding
	ForceQuit key.Binding
	Help      key.Binding
	Refresh   key.Binding
}

// Keys is the application-wide keymap.
var Keys = keyMap{
	Up: key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "move up"),
	),
	Down: key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "move down"),
	),
	Enter: key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "show process detail"),
	),
	Kill: key.NewBinding(
		key.WithKeys("x"),
		key.WithHelp("x", "kill process"),
	),
	Search: key.NewBinding(
		key.WithKeys("/"),
		key.WithHelp("/", "search/filter"),
	),
	Back: key.NewBinding(
		key.WithKeys("esc"),
		key.WithHelp("esc", "back/cancel"),
	),
	Confirm: key.NewBinding(
		key.WithKeys("y", "Y"),
		key.WithHelp("y/Y", "confirm kill"),
	),
	Cancel: key.NewBinding(
		key.WithKeys("n", "N", "esc"),
		key.WithHelp("n/N/esc", "cancel kill"),
	),
	// Quit only applies on the loading, table and detail screens, so q can be
	// typed into search and is ignored on the kill confirmation.
	Quit: key.NewBinding(
		key.WithKeys("q"),
		key.WithHelp("q/ctrl+c", "quit"),
	),
	// ForceQuit works from every screen.
	ForceQuit: key.NewBinding(
		key.WithKeys("ctrl+c"),
		key.WithHelp("ctrl+c", "quit"),
	),
	Help: key.NewBinding(
		key.WithKeys("?"),
		key.WithHelp("?", "toggle help"),
	),
	Refresh: key.NewBinding(
		key.WithKeys("r"),
		key.WithHelp("r", "refresh"),
	),
}

// ShortHelp returns the condensed help text.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Kill, k.Search, k.Help, k.Quit}
}

// FullHelp returns the complete help text.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Enter},
		{k.Kill, k.Confirm, k.Cancel},
		{k.Search, k.Refresh},
		{k.Help, k.Back, k.Quit},
	}
}
