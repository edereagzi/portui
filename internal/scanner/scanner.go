package scanner

import (
	"context"
	"syscall"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

type processInfo interface {
	Name() (string, error)
	Username() (string, error)
	// CreateTime is the process start time in milliseconds since the epoch.
	CreateTime() (int64, error)
}

var connectionsWithContext = gnet.ConnectionsWithContext

var newProcess = func(pid int32) (processInfo, error) {
	return process.NewProcess(pid)
}

type GopsutilScanner struct{}

func (s *GopsutilScanner) Scan(ctx context.Context) ([]listener.Listener, error) {
	conns, err := connectionsWithContext(ctx, "tcp")
	if err != nil {
		return nil, err
	}

	entries := make([]listener.Listener, 0, len(conns))
	procCache := make(map[int32]procMeta)

	for _, conn := range conns {
		if conn.Status != "LISTEN" {
			continue
		}
		if conn.Laddr.Port > 65535 {
			continue
		}

		bind, family := bindAddress(conn.Laddr.IP, connFamily(conn.Family))
		entry := listener.Listener{
			Port:        uint16(conn.Laddr.Port),
			Protocol:    "tcp",
			PID:         int32(conn.Pid),
			State:       conn.Status,
			BindAddress: bind,
			Family:      family,
		}

		if entry.PID > 0 {
			meta, ok := procCache[entry.PID]
			if !ok {
				meta = readProcMeta(entry.PID)
				procCache[entry.PID] = meta
			}
			entry.ProcessName = meta.name
			entry.User = meta.user
			entry.StartTime = meta.startTime
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

type procMeta struct {
	name      string
	user      string
	startTime listener.StartTime
}

func readProcMeta(pid int32) procMeta {
	p, err := newProcess(pid)
	meta := procMeta{startTime: startTimeOf(p, err)}
	if err != nil {
		return meta
	}
	if name, nameErr := p.Name(); nameErr == nil {
		meta.name = name
	}
	if user, userErr := p.Username(); userErr == nil {
		meta.user = user
	}
	return meta
}

// connFamily reads the library's family field, which on macOS it fills from
// lsof's TYPE column.
func connFamily(family uint32) listener.Family {
	switch family {
	case syscall.AF_INET:
		return listener.IPv4
	case syscall.AF_INET6:
		return listener.IPv6
	default:
		return listener.FamilyUnknown
	}
}
