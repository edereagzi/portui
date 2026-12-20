package listener

import "time"

// UnknownReason says why an Owner Process's start time could not be read.
type UnknownReason uint8

const (
	// UnknownOther is any failure other than a permission error, including a
	// start time that was never read. It is the zero value.
	UnknownOther UnknownReason = iota
	// UnknownPermissionDenied means the OS refused to tell portui the start time.
	UnknownPermissionDenied
)

// StartTime is when an Owner Process started, as read from the OS during a
// scan, or unknown together with the reason it couldn't be read. The zero
// value is unknown (UnknownOther), so a Listener built without a start time
// never passes for a verified Owner Process.
//
// StartTime is comparable: two known start times are == exactly when they
// are the same instant to the millisecond.
type StartTime struct {
	unixMilli int64
	known     bool
	reason    UnknownReason
}

// StartTimeAt returns a known start time, given in milliseconds since the
// Unix epoch (the unit the OS process APIs report).
func StartTimeAt(unixMilli int64) StartTime {
	return StartTime{unixMilli: unixMilli, known: true}
}

// UnknownStartTime returns an unknown start time with the reason it couldn't
// be read.
func UnknownStartTime(reason UnknownReason) StartTime {
	return StartTime{reason: reason}
}

// Known reports whether the start time was read.
func (s StartTime) Known() bool {
	return s.known
}

// UnixMilli returns the start time in milliseconds since the Unix epoch, or
// 0 when it is unknown.
func (s StartTime) UnixMilli() int64 {
	if !s.known {
		return 0
	}
	return s.unixMilli
}

// Time returns the start time, or the zero time.Time when it is unknown.
func (s StartTime) Time() time.Time {
	if !s.known {
		return time.Time{}
	}
	return time.UnixMilli(s.unixMilli)
}

// Reason returns why the start time is unknown. It is meaningless when Known
// is true.
func (s StartTime) Reason() UnknownReason {
	return s.reason
}

// OwnerProcess identifies the process holding a Listener: its PID and its
// start time. A reused PID is a different Owner Process.
//
// OwnerProcess is comparable. == compares PID and start time, which is what
// row identity needs; an action that must be sure it reaches the same
// process (a kill) also needs StartTime.Known.
type OwnerProcess struct {
	PID       int32
	StartTime StartTime
}

// Key identifies a Listener: its Bind Address and port.
type Key struct {
	BindAddress string
	Port        uint16
}

// ID identifies a row: a Listener paired with one Owner Process. It is
// comparable and usable as a map key.
type ID struct {
	Key   Key
	Owner OwnerProcess
}
