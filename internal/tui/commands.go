package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/process"
	"github.com/edereagzi/portui/internal/scanner"
)

const scanTimeout = 10 * time.Second

type portsLoadedMsg struct {
	entries []listener.Listener
}

type errMsg struct {
	err error
}

type killResultMsg struct {
	entry   listener.Listener
	outcome process.Outcome
}

type processInfoLoadedMsg struct {
	reqID int64
	pid   int32
	info  *process.Info
	err   error
}

func killProcessCmd(svc process.Service, entry listener.Listener) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return killResultMsg{entry: entry, outcome: svc.Kill(ctx, process.TargetOf(entry))}
	}
}

func loadProcessInfoCmd(svc process.Service, reqID int64, pid int32) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		info, err := svc.GetInfo(ctx, pid)
		return processInfoLoadedMsg{reqID: reqID, pid: pid, info: info, err: err}
	}
}

func scanPortsCmd(scanner scanner.Scanner) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), scanTimeout)
		defer cancel()

		entries, err := scanner.Scan(ctx)
		if err != nil {
			return errMsg{err: err}
		}

		return portsLoadedMsg{entries: entries}
	}
}
