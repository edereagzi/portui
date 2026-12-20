package scanner

import (
	"github.com/shirou/gopsutil/v4/process"

	"github.com/edereagzi/portui/internal/listener"
	portuiprocess "github.com/edereagzi/portui/internal/process"
)

func init() {
	// On Linux the library derives start times from the boot time, which
	// inside containers it recomputes from uptime on every call, so it
	// drifts. Reading it once per run keeps start times of the same process
	// equal across reads, which Owner Process identity relies on.
	process.EnableBootTimeCache(true)
}

// startTimeOf returns the start time of the process behind handle p, which
// was opened with error openErr. Callers read it once per PID per scan and
// open a new handle every scan: the library caches the start time on its
// handle, so a handle kept across scans would never see a reused PID.
func startTimeOf(p processInfo, openErr error) listener.StartTime {
	if openErr != nil {
		return listener.UnknownStartTime(unknownReason(openErr))
	}
	ms, err := p.CreateTime()
	if err != nil {
		return listener.UnknownStartTime(unknownReason(err))
	}
	if ms <= 0 {
		return listener.UnknownStartTime(listener.UnknownOther)
	}
	return listener.StartTimeAt(ms)
}

func unknownReason(err error) listener.UnknownReason {
	if portuiprocess.Classify(err) == portuiprocess.ClassPermissionDenied {
		return listener.UnknownPermissionDenied
	}
	return listener.UnknownOther
}
