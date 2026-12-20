package listener

import "slices"

// ImpactListener is one Listener in an Owner Process's Kill Impact.
type ImpactListener struct {
	Listener Listener
	// Shared reports that another Owner Process also holds the Listener, as
	// the workers of a forking server do, so it may stay open after the kill.
	// It is set only where the scan shows the other holder.
	Shared bool
}

// KillImpact returns every Listener held by owner (matched by identity: PID
// and start time), each once however many descriptors hold it, sorted by
// port, then Bind Address. Listeners another Owner Process also holds are
// marked Shared.
func KillImpact(ls []Listener, owner OwnerProcess) []ImpactListener {
	merged := Merge(ls)

	holders := make(map[Key]int, len(merged))
	for _, l := range merged {
		holders[l.Key()]++
	}

	impact := make([]ImpactListener, 0)
	for _, l := range merged {
		if l.Owner() != owner {
			continue
		}
		impact = append(impact, ImpactListener{Listener: l, Shared: holders[l.Key()] > 1})
	}

	slices.SortStableFunc(impact, func(a, b ImpactListener) int {
		return compareAddress(a.Listener, b.Listener)
	})
	return impact
}
