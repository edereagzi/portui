package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/process"
	"github.com/edereagzi/portui/internal/scanner"
)

func Run(scanner scanner.Scanner, processService process.Service) error {
	m := New(scanner, processService)
	p := tea.NewProgram(m)
	_, err := p.Run()
	return err
}
