package listener

import "testing"

func TestDeduplicateByPortPID(t *testing.T) {
	entries := []Listener{
		{Port: 3000, PID: 100, ProcessName: "node", LocalAddr: "*:3000"},
		{Port: 3000, PID: 100, ProcessName: "node", LocalAddr: "127.0.0.1:3000"},
		{Port: 5432, PID: 200, ProcessName: "postgres", LocalAddr: "127.0.0.1:5432"},
	}

	deduped := Merge(entries)
	if len(deduped) != 2 {
		t.Fatalf("expected 2 deduplicated entries, got %d", len(deduped))
	}
	if deduped[0].LocalAddr != "127.0.0.1:3000" {
		t.Fatalf("expected specific addr preferred over wildcard, got %q", deduped[0].LocalAddr)
	}
}

func TestMergeKeepsDifferentOwnerProcessesWithTheSamePIDApart(t *testing.T) {
	entries := []Listener{
		{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), LocalAddr: "127.0.0.1:3000"},
		{Port: 3000, PID: 100, StartTime: StartTimeAt(2000), LocalAddr: "127.0.0.1:3000"},
		{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), LocalAddr: "127.0.0.1:3000"},
	}

	merged := Merge(entries)
	if len(merged) != 2 {
		t.Fatalf("expected one row per Owner Process, got %+v", merged)
	}
	if merged[0].StartTime != StartTimeAt(1000) || merged[1].StartTime != StartTimeAt(2000) {
		t.Fatalf("unexpected rows: %+v", merged)
	}
}

func TestDeduplicatePreservesUniqueEntries(t *testing.T) {
	entries := []Listener{
		{Port: 3000, PID: 100, ProcessName: "node", LocalAddr: "127.0.0.1:3000"},
		{Port: 5432, PID: 200, ProcessName: "postgres", LocalAddr: "127.0.0.1:5432"},
	}

	deduped := Merge(entries)
	if len(deduped) != 2 {
		t.Fatalf("expected 2 entries (no duplicates), got %d", len(deduped))
	}
}

func TestIsWildcardAddr(t *testing.T) {
	wildcards := []string{"*:3000", ":::3000", "0.0.0.0:3000"}
	for _, addr := range wildcards {
		if !isWildcardAddr(addr) {
			t.Errorf("expected %q to be wildcard", addr)
		}
	}

	specifics := []string{"127.0.0.1:3000", "192.168.1.1:8080", "10.0.0.1:443"}
	for _, addr := range specifics {
		if isWildcardAddr(addr) {
			t.Errorf("expected %q to NOT be wildcard", addr)
		}
	}
}
