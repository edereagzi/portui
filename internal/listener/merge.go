package listener

import "strings"

type portOwnerKey struct {
	port  uint16
	owner OwnerProcess
}

// Merge collapses Listeners that share a port and Owner Process (PID and
// start time) into one, keeping the first one seen unless a later one has a
// more specific Bind Address.
func Merge(ls []Listener) []Listener {
	seen := make(map[portOwnerKey]int, len(ls))
	result := make([]Listener, 0, len(ls))

	for _, l := range ls {
		key := portOwnerKey{port: l.Port, owner: l.Owner()}
		if idx, exists := seen[key]; exists {
			// Prefer non-wildcard / more specific address
			if isWildcardAddr(result[idx].LocalAddr) && !isWildcardAddr(l.LocalAddr) {
				result[idx] = l
			}
			continue
		}
		seen[key] = len(result)
		result = append(result, l)
	}

	return result
}

func isWildcardAddr(addr string) bool {
	return strings.HasPrefix(addr, "*:") || strings.HasPrefix(addr, "::") || strings.HasPrefix(addr, "0.0.0.0:")
}
