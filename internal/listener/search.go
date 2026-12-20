package listener

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Search returns the Listeners matching query, sorted by port, then Bind
// Address, then PID, so rows with equal ports keep a stable order.
//
// An empty query matches everything. A query with no operator token is a
// case-insensitive substring match against port, process name, PID prefix,
// user and Bind Address. A query with at least one operator token
// (port:, proc:, pid:, user:) must match every token.
func Search(ls []Listener, query string) []Listener {
	var result []Listener

	if query == "" {
		result = make([]Listener, len(ls))
		copy(result, ls)
	} else if !hasOperatorToken(query) {
		q := strings.ToLower(query)
		result = make([]Listener, 0)

		for _, l := range ls {
			if matchesPlainToken(l, q) {
				result = append(result, l)
			}
		}
	} else {
		result = make([]Listener, 0)
		tokens := strings.Fields(query)

		for _, l := range ls {
			if matchesAllTokens(l, tokens) {
				result = append(result, l)
			}
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if ah, bh := a.BindAddress, b.BindAddress; ah != bh {
			return ah < bh
		}
		return a.PID < b.PID
	})

	return result
}

func hasOperatorToken(query string) bool {
	for _, token := range strings.Fields(query) {
		field, _, ok := strings.Cut(token, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(field) {
		case "port", "proc", "pid", "user":
			return true
		}
	}
	return false
}

func matchesAllTokens(l Listener, tokens []string) bool {
	for _, token := range tokens {
		if !matchesToken(l, token) {
			return false
		}
	}
	return true
}

func matchesToken(l Listener, token string) bool {
	field, value, ok := strings.Cut(token, ":")
	if ok {
		field = strings.ToLower(strings.TrimSpace(field))
		value = strings.TrimSpace(value)
		switch field {
		case "port":
			port, err := strconv.Atoi(value)
			if err != nil || port < 0 || port > 65535 {
				return false
			}
			return uint16(port) == l.Port
		case "proc":
			if value == "" {
				return false
			}
			return strings.Contains(strings.ToLower(l.ProcessName), strings.ToLower(value))
		case "pid":
			pid, err := strconv.Atoi(value)
			if err != nil || pid < 0 || pid > 2147483647 {
				return false
			}
			return int32(pid) == l.PID
		case "user":
			if value == "" {
				return false
			}
			return strings.Contains(strings.ToLower(l.User), strings.ToLower(value))
		}
	}

	return matchesPlainToken(l, strings.ToLower(token))
}

func matchesPlainToken(l Listener, token string) bool {
	portStr := fmt.Sprintf("%d", l.Port)
	pidStr := fmt.Sprintf("%d", l.PID)
	processLower := strings.ToLower(l.ProcessName)

	return strings.Contains(portStr, token) ||
		strings.Contains(processLower, token) ||
		strings.HasPrefix(pidStr, token) ||
		strings.Contains(strings.ToLower(l.User), token) ||
		strings.Contains(strings.ToLower(l.BindAddress), token)
}
