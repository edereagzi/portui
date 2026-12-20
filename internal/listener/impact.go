package listener

import "sort"

// KillImpact returns the ports of every Listener held by the Owner Process
// with the given PID, each port once, sorted ascending.
func KillImpact(ls []Listener, pid int32) []uint16 {
	seen := make(map[uint16]struct{})
	ports := make([]uint16, 0)
	for _, l := range ls {
		if l.PID != pid {
			continue
		}
		if _, ok := seen[l.Port]; ok {
			continue
		}
		seen[l.Port] = struct{}{}
		ports = append(ports, l.Port)
	}
	sort.Slice(ports, func(i, j int) bool {
		return ports[i] < ports[j]
	})
	return ports
}
