package listener

// Merge collapses exact duplicates: Listeners with the same key (Bind
// Address and port) held by the same Owner Process, as when one process
// holds a Listener through two descriptors. The first one seen is kept and
// the order is otherwise unchanged. Listeners that differ only by Bind
// Address stay apart, so a bind open to every interface is never hidden.
func Merge(ls []Listener) []Listener {
	seen := make(map[ID]struct{}, len(ls))
	result := make([]Listener, 0, len(ls))

	for _, l := range ls {
		id := l.ID()
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, l)
	}

	return result
}
