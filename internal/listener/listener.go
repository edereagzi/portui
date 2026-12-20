// Package listener holds the Listener record and the pure logic portui runs
// over a scan: the search query language, merging and Kill Impact. It has no
// UI dependency and does no OS access, so every interface can share it.
package listener

import "strings"

// Listener is a TCP socket in the listening state and the Owner Process that
// holds it, as reported by one scan.
type Listener struct {
	Port        uint16
	Protocol    string
	PID         int32
	ProcessName string
	User        string
	State       string
	LocalAddr   string
	// StartTime is when the Owner Process started; together with PID it is
	// the Owner Process's identity.
	StartTime StartTime
}

// Owner returns the identity of the Owner Process holding the Listener.
func (l Listener) Owner() OwnerProcess {
	return OwnerProcess{PID: l.PID, StartTime: l.StartTime}
}

// Key returns the Listener's key: its Bind Address and port.
func (l Listener) Key() Key {
	return Key{BindAddress: l.BindHost(), Port: l.Port}
}

// ID returns the row identity: the Listener key plus the Owner Process.
func (l Listener) ID() ID {
	return ID{Key: l.Key(), Owner: l.Owner()}
}

// BindHost returns the Bind Address of the Listener: the host part of its
// local address, with a `*` wildcard shown as 0.0.0.0.
func (l Listener) BindHost() string {
	addr := strings.TrimSpace(l.LocalAddr)
	if addr == "" {
		return ""
	}

	if strings.HasPrefix(addr, "*:") || addr == "*" {
		return "0.0.0.0"
	}
	if strings.HasPrefix(addr, ":::") {
		return "::"
	}

	if strings.HasPrefix(addr, "[") {
		if end := strings.Index(addr, "]"); end > 1 {
			return addr[1:end]
		}
	}

	if idx := strings.LastIndex(addr, ":"); idx > 0 {
		host := addr[:idx]
		if host == "*" {
			return "0.0.0.0"
		}
		return host
	}

	return addr
}
