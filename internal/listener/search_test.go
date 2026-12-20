package listener

import (
	"fmt"
	"strings"
	"testing"
)

func searchTestEntries() []Listener {
	return []Listener{
		{Port: 3000, Protocol: "tcp", PID: 1001, ProcessName: "node", User: "eray", LocalAddr: "127.0.0.1"},
		{Port: 3001, Protocol: "tcp", PID: 1002, ProcessName: "nodejs", User: "eray", LocalAddr: "127.0.0.1"},
		{Port: 8080, Protocol: "tcp", PID: 1234, ProcessName: "api-server", User: "eray", LocalAddr: "127.0.0.1"},
		{Port: 5432, Protocol: "tcp", PID: 4321, ProcessName: "postgres", User: "postgres", LocalAddr: "0.0.0.0"},
		{Port: 6379, Protocol: "tcp", PID: 9999, ProcessName: "redis-server", User: "redis", LocalAddr: "127.0.0.1"},
		{Port: 80, Protocol: "tcp", PID: 100, ProcessName: "nginx", User: "root", LocalAddr: "0.0.0.0"},
	}
}

func TestSearchFilterByProcessName(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "node")
	if len(results) != 2 {
		t.Fatalf("expected 2 results for 'node', got %d: %+v", len(results), results)
	}
	for _, e := range results {
		if !strings.Contains(strings.ToLower(e.ProcessName), "node") {
			t.Errorf("unexpected entry in results: %+v", e)
		}
	}
}

func TestSearchFilterByPort(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "8080")
	if len(results) != 1 {
		t.Fatalf("expected 1 result for '8080', got %d", len(results))
	}
	if results[0].Port != 8080 {
		t.Errorf("expected port 8080, got %d", results[0].Port)
	}
}

func TestSearchFilterByPortPartial(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "80")
	if len(results) < 2 {
		t.Fatalf("expected at least 2 results for '80' (ports 8080 and 80), got %d", len(results))
	}
	ports := make(map[uint16]bool)
	for _, e := range results {
		ports[e.Port] = true
	}
	if !ports[8080] {
		t.Error("expected port 8080 in results")
	}
	if !ports[80] {
		t.Error("expected port 80 in results")
	}
}

func TestSearchFilterEmpty(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "zzznomatch")
	if len(results) != 0 {
		t.Fatalf("expected 0 results for 'zzznomatch', got %d", len(results))
	}
}

func TestSearchClearRestoresAll(t *testing.T) {
	entries := searchTestEntries()
	ls := entries

	filtered := Search(ls, "node")
	if len(filtered) == len(entries) {
		t.Fatal("filter should have narrowed results")
	}

	all := Search(ls, "")
	if len(all) != len(entries) {
		t.Fatalf("expected %d entries after clearing filter, got %d", len(entries), len(all))
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "NODE")
	if len(results) == 0 {
		t.Fatal("expected results for 'NODE' (case-insensitive), got 0")
	}
	for _, e := range results {
		if !strings.Contains(strings.ToLower(e.ProcessName), "node") {
			t.Errorf("unexpected entry in case-insensitive results: %+v", e)
		}
	}
}

func TestSearchFilterByPIDPrefix(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "12")
	found := false
	for _, e := range results {
		if e.PID == 1234 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected PID 1234 in results for '12', got: %+v", results)
	}
}

func TestFilteredEntriesSortedByPort(t *testing.T) {
	entries := []Listener{
		{Port: 8080, PID: 1, ProcessName: "a", LocalAddr: "127.0.0.1:8080"},
		{Port: 80, PID: 2, ProcessName: "b", LocalAddr: "127.0.0.1:80"},
		{Port: 3000, PID: 3, ProcessName: "c", LocalAddr: "127.0.0.1:3000"},
	}

	result := Search(entries, "")
	for i := 1; i < len(result); i++ {
		if result[i].Port < result[i-1].Port {
			t.Fatalf("entries not sorted by port: %d came after %d", result[i].Port, result[i-1].Port)
		}
	}
}

func TestSearchSortsEqualPortsByBindAddressThenPID(t *testing.T) {
	entries := []Listener{
		{Port: 3000, PID: 30, LocalAddr: "127.0.0.1:3000"},
		{Port: 80, PID: 9, LocalAddr: "0.0.0.0:80"},
		{Port: 3000, PID: 20, LocalAddr: "0.0.0.0:3000"},
		{Port: 3000, PID: 10, LocalAddr: "127.0.0.1:3000"},
		{Port: 3000, PID: 40, LocalAddr: "0.0.0.0:3000"},
	}

	for _, query := range []string{"", "0"} {
		var got []string
		for _, l := range Search(entries, query) {
			got = append(got, fmt.Sprintf("%d %s %d", l.Port, l.BindHost(), l.PID))
		}
		want := []string{
			"80 0.0.0.0 9",
			"3000 0.0.0.0 20",
			"3000 0.0.0.0 40",
			"3000 127.0.0.1 10",
			"3000 127.0.0.1 30",
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("query %q: order\n got %v\nwant %v", query, got, want)
		}
	}
}

func TestSearchOperatorPort(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "port:3000")
	if len(results) != 1 {
		t.Fatalf("expected 1 result for port:3000, got %d", len(results))
	}
	if results[0].Port != 3000 {
		t.Fatalf("expected port 3000, got %d", results[0].Port)
	}
}

func TestSearchOperatorProc(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "proc:node")
	if len(results) != 2 {
		t.Fatalf("expected 2 results for proc:node, got %d", len(results))
	}
	for _, e := range results {
		if !strings.Contains(strings.ToLower(e.ProcessName), "node") {
			t.Fatalf("unexpected process in proc filter: %+v", e)
		}
	}
}

func TestSearchOperatorPID(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "pid:1234")
	if len(results) != 1 {
		t.Fatalf("expected 1 result for pid:1234, got %d", len(results))
	}
	if results[0].PID != 1234 {
		t.Fatalf("expected PID 1234, got %d", results[0].PID)
	}
}

func TestSearchOperatorUser(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "user:postgres")
	if len(results) != 1 {
		t.Fatalf("expected 1 result for user:postgres, got %d", len(results))
	}
	if results[0].User != "postgres" {
		t.Fatalf("expected user postgres, got %q", results[0].User)
	}
}

func TestSearchOperatorAndLogic(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "proc:node user:eray port:3000")
	if len(results) != 1 {
		t.Fatalf("expected 1 result for AND query, got %d", len(results))
	}
	if results[0].Port != 3000 || results[0].PID != 1001 {
		t.Fatalf("unexpected result for AND query: %+v", results[0])
	}
}

func TestSearchPlainTextFallbackUnchanged(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "node")
	if len(results) != 2 {
		t.Fatalf("expected plain-text behavior to remain unchanged for 'node', got %d", len(results))
	}
}

func TestSearchOperatorPortRejectsNegativeValue(t *testing.T) {
	entries := []Listener{
		{Port: 65535, Protocol: "tcp", PID: 4242, ProcessName: "edge", User: "eray", LocalAddr: "127.0.0.1"},
	}
	ls := entries

	results := Search(ls, "port:-1")
	if len(results) != 0 {
		t.Fatalf("expected 0 results for invalid port:-1, got %d", len(results))
	}
}

func TestSearchOperatorPortRejectsOutOfRangeValue(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "port:70000")
	if len(results) != 0 {
		t.Fatalf("expected 0 results for invalid port:70000, got %d", len(results))
	}
}

func TestSearchOperatorPIDRejectsOutOfRangeValue(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "pid:2147483648")
	if len(results) != 0 {
		t.Fatalf("expected 0 results for invalid pid:2147483648, got %d", len(results))
	}
}

func TestSearchOperatorProcRejectsEmptyValue(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "proc:")
	if len(results) != 0 {
		t.Fatalf("expected 0 results for invalid proc:, got %d", len(results))
	}
}

func TestSearchOperatorUserRejectsEmptyValue(t *testing.T) {
	ls := searchTestEntries()

	results := Search(ls, "user:")
	if len(results) != 0 {
		t.Fatalf("expected 0 results for invalid user:, got %d", len(results))
	}
}

func TestSearchPlainMatchesBindAddress(t *testing.T) {
	entries := []Listener{
		{Port: 3000, PID: 1, ProcessName: "node", User: "eray", LocalAddr: "127.0.0.1:3000"},
		{Port: 5432, PID: 2, ProcessName: "postgres", User: "postgres", LocalAddr: "0.0.0.0:5432"},
	}
	results := Search(entries, "127.0.0.1")
	if len(results) != 1 || results[0].Port != 3000 {
		t.Fatalf("expected only the 127.0.0.1 listener, got %+v", results)
	}
}

func TestSearchPlainMatchesUser(t *testing.T) {
	results := Search(searchTestEntries(), "root")
	if len(results) != 1 || results[0].ProcessName != "nginx" {
		t.Fatalf("expected only root-owned nginx, got %+v", results)
	}
}
