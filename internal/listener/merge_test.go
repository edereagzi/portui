package listener

import (
	"reflect"
	"testing"
)

func TestMergeKeepsListenersThatDifferOnlyByBindAddressApart(t *testing.T) {
	tests := []struct {
		name  string
		binds []string
	}{
		{name: "IPv6 loopback and IPv6 wildcard", binds: []string{"::1", "::"}},
		{name: "IPv4 loopback and IPv6 loopback", binds: []string{"127.0.0.1", "::1"}},
		{name: "IPv4 wildcard and IPv6 wildcard", binds: []string{"0.0.0.0", "::"}},
		{name: "wildcard and loopback", binds: []string{"0.0.0.0", "127.0.0.1"}},
		{name: "loopback and wildcard", binds: []string{"127.0.0.1", "0.0.0.0"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var entries []Listener
			for _, bind := range tt.binds {
				entries = append(entries, Listener{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), BindAddress: bind})
			}

			var got []string
			for _, l := range Merge(entries) {
				got = append(got, l.BindAddress)
			}
			if !reflect.DeepEqual(got, tt.binds) {
				t.Fatalf("expected one row per Bind Address %v, got %v", tt.binds, got)
			}
		})
	}
}

func TestMergeCollapsesExactDuplicates(t *testing.T) {
	// One process holding the same Listener through two descriptors.
	entries := []Listener{
		{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), BindAddress: "0.0.0.0", ProcessName: "node"},
		{Port: 5432, PID: 200, StartTime: StartTimeAt(1000), BindAddress: "127.0.0.1", ProcessName: "postgres"},
		{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), BindAddress: "0.0.0.0", ProcessName: "node"},
	}

	merged := Merge(entries)
	want := []Listener{entries[0], entries[1]}
	if !reflect.DeepEqual(merged, want) {
		t.Fatalf("expected exact duplicates to merge\n got %+v\nwant %+v", merged, want)
	}
}

func TestMergeKeepsDifferentOwnerProcessesWithTheSamePIDApart(t *testing.T) {
	entries := []Listener{
		{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 100, StartTime: StartTimeAt(2000), BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 100, StartTime: StartTimeAt(1000), BindAddress: "127.0.0.1"},
	}

	merged := Merge(entries)
	if len(merged) != 2 {
		t.Fatalf("expected one row per Owner Process, got %+v", merged)
	}
	if merged[0].StartTime != StartTimeAt(1000) || merged[1].StartTime != StartTimeAt(2000) {
		t.Fatalf("unexpected rows: %+v", merged)
	}
}

func TestMergeKeepsDifferentOwnerProcessesOnTheSameListenerApart(t *testing.T) {
	// Forked workers sharing one socket each hold the Listener.
	entries := []Listener{
		{Port: 8000, PID: 100, StartTime: StartTimeAt(1000), BindAddress: "0.0.0.0"},
		{Port: 8000, PID: 101, StartTime: StartTimeAt(1001), BindAddress: "0.0.0.0"},
	}

	if merged := Merge(entries); len(merged) != 2 {
		t.Fatalf("expected one row per Owner Process, got %+v", merged)
	}
}
