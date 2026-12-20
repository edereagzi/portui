package scanner

import (
	"context"
	"strconv"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
)

type processInfo interface {
	Name() (string, error)
	Username() (string, error)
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

		entry := listener.Listener{
			Port:      uint16(conn.Laddr.Port),
			Protocol:  "tcp",
			PID:       int32(conn.Pid),
			State:     conn.Status,
			LocalAddr: localAddr(conn.Laddr),
		}

		if entry.PID > 0 {
			if meta, ok := procCache[entry.PID]; ok {
				entry.ProcessName = meta.name
				entry.User = meta.user
			} else {
				meta := procMeta{}
				p, procErr := newProcess(entry.PID)
				if procErr == nil {
					if processName, nameErr := p.Name(); nameErr == nil {
						entry.ProcessName = processName
						meta.name = processName
					}
					if username, userErr := p.Username(); userErr == nil {
						entry.User = username
						meta.user = username
					}
				}
				procCache[entry.PID] = meta
			}
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

type procMeta struct {
	name string
	user string
}

func localAddr(addr gnet.Addr) string {
	ip := addr.IP
	if ip == "" {
		ip = "*"
	}
	return ip + ":" + strconv.FormatUint(uint64(addr.Port), 10)
}
