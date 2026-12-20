package types

import (
	"context"

	"github.com/edereagzi/portui/internal/listener"
)

// ProcessInfo holds details about a running process.
type ProcessInfo struct {
	PID        int32
	Name       string
	Cmdline    string
	User       string
	MemoryRSS  uint64
	CreateTime int64
	ParentPID  int32
}

// PortScanner scans the system for listening TCP ports.
type PortScanner interface {
	Scan(ctx context.Context) ([]listener.Listener, error)
}

// ProcessService provides process information and management.
type ProcessService interface {
	GetInfo(ctx context.Context, pid int32) (*ProcessInfo, error)
	Kill(ctx context.Context, pid int32) error
}
