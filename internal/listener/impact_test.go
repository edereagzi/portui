package listener

import (
	"reflect"
	"testing"
)

func TestKillImpactListsEveryPortHeldByTheOwnerProcessSorted(t *testing.T) {
	ls := []Listener{
		{Port: 3001, PID: 1001, ProcessName: "node", BindAddress: "127.0.0.1"},
		{Port: 5432, PID: 4321, ProcessName: "postgres", BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 1001, ProcessName: "node", BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 1001, ProcessName: "node", BindAddress: "::1"},
	}

	got := KillImpact(ls, 1001)
	want := []uint16{3000, 3001}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestKillImpactIsEmptyWhenTheOwnerProcessHoldsNothing(t *testing.T) {
	ls := []Listener{{Port: 5432, PID: 4321, ProcessName: "postgres"}}

	got := KillImpact(ls, 1001)
	if len(got) != 0 {
		t.Fatalf("expected no ports, got %v", got)
	}
}
