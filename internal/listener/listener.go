// Package listener holds the Listener record and the pure logic portui runs
// over a scan: the search query language, merging and Kill Impact. It has no
// UI dependency and does no OS access, so every interface can share it.
package listener

import (
	"cmp"
	"net"
	"strconv"
	"strings"
)

// Listener is a TCP socket in the listening state and the Owner Process that
// holds it, as reported by one scan.
type Listener struct {
	Port        uint16
	Protocol    string
	PID         int32
	ProcessName string
	User        string
	State       string
	// BindAddress is the local host the Listener accepts connections on:
	// a bare host (no port, no brackets) in canonical form, with a wildcard
	// as 0.0.0.0 (IPv4) or :: (IPv6). Scanners normalize it.
	BindAddress string
	// Family is the address family the scan reported for the socket.
	Family Family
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
	return Key{BindAddress: l.BindAddress, Port: l.Port}
}

// ID returns the row identity: the Listener key plus the Owner Process.
func (l Listener) ID() ID {
	return ID{Key: l.Key(), Owner: l.Owner()}
}

// Address returns the Bind Address joined with the port the standard way,
// so an IPv6 Bind Address shows in brackets: 127.0.0.1:3000, [::1]:3000.
func (l Listener) Address() string {
	return net.JoinHostPort(l.BindAddress, strconv.FormatUint(uint64(l.Port), 10))
}

// compareAddress orders Listeners by port, then Bind Address.
func compareAddress(a, b Listener) int {
	return cmp.Or(cmp.Compare(a.Port, b.Port), strings.Compare(a.BindAddress, b.BindAddress))
}

// Family is the address family of a Bind Address.
type Family uint8

const (
	// FamilyUnknown is a family the scan did not report. It is the zero value.
	FamilyUnknown Family = iota
	IPv4
	IPv6
)

// String returns "IPv4", "IPv6" or "unknown".
func (f Family) String() string {
	switch f {
	case IPv4:
		return "IPv4"
	case IPv6:
		return "IPv6"
	default:
		return "unknown"
	}
}
