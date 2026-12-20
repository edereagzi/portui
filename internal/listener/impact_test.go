package listener

import (
	"reflect"
	"testing"
)

var (
	nodeStart  = StartTimeAt(1_700_000_000_000)
	nodeOwner  = OwnerProcess{PID: 1001, StartTime: nodeStart}
	otherStart = StartTimeAt(1_700_000_500_000)
)

func impactAddresses(impact []ImpactListener) []string {
	got := make([]string, 0, len(impact))
	for _, il := range impact {
		got = append(got, il.Listener.Address())
	}
	return got
}

func TestKillImpactListsEveryListenerHeldByTheOwnerProcessSortedByPortThenAddress(t *testing.T) {
	ls := []Listener{
		{Port: 3001, PID: 1001, StartTime: nodeStart, BindAddress: "127.0.0.1"},
		{Port: 5432, PID: 4321, StartTime: otherStart, BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "::1"},
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "0.0.0.0"},
	}

	got := impactAddresses(KillImpact(ls, nodeOwner))
	want := []string{"0.0.0.0:3000", "127.0.0.1:3000", "[::1]:3000", "127.0.0.1:3001"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestKillImpactMatchesTheOwnerProcessByIdentityNotPID(t *testing.T) {
	// The same PID with another start time is a different Owner Process.
	ls := []Listener{
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "127.0.0.1"},
		{Port: 4000, PID: 1001, StartTime: otherStart, BindAddress: "127.0.0.1"},
	}

	got := impactAddresses(KillImpact(ls, nodeOwner))
	want := []string{"127.0.0.1:3000"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestKillImpactListsAListenerHeldThroughSeveralDescriptorsOnce(t *testing.T) {
	ls := []Listener{
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "127.0.0.1"},
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "127.0.0.1"},
	}

	got := impactAddresses(KillImpact(ls, nodeOwner))
	want := []string{"127.0.0.1:3000"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestKillImpactMarksListenersAnotherOwnerProcessAlsoHolds(t *testing.T) {
	ls := []Listener{
		{Port: 3000, PID: 1001, StartTime: nodeStart, BindAddress: "0.0.0.0"},
		{Port: 3000, PID: 1002, StartTime: otherStart, BindAddress: "0.0.0.0"},
		{Port: 3001, PID: 1001, StartTime: nodeStart, BindAddress: "0.0.0.0"},
		// Another Owner Process on the same port but another Bind Address is
		// a different Listener, so it doesn't make 3001 shared.
		{Port: 3001, PID: 1002, StartTime: otherStart, BindAddress: "::"},
		// A reused PID is another Owner Process too.
		{Port: 3002, PID: 1001, StartTime: nodeStart, BindAddress: "0.0.0.0"},
		{Port: 3002, PID: 1001, StartTime: otherStart, BindAddress: "0.0.0.0"},
	}

	got := KillImpact(ls, nodeOwner)
	shared := map[string]bool{}
	for _, il := range got {
		shared[il.Listener.Address()] = il.Shared
	}
	want := map[string]bool{"0.0.0.0:3000": true, "0.0.0.0:3001": false, "0.0.0.0:3002": true}
	if !reflect.DeepEqual(shared, want) {
		t.Fatalf("expected shared marks %v, got %v", want, shared)
	}
}

func TestKillImpactIsEmptyWhenTheOwnerProcessHoldsNothing(t *testing.T) {
	ls := []Listener{{Port: 5432, PID: 4321, StartTime: otherStart, BindAddress: "127.0.0.1"}}

	if got := KillImpact(ls, nodeOwner); len(got) != 0 {
		t.Fatalf("expected no Listeners, got %v", got)
	}
}
