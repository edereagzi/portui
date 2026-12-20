package scanner

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/types"
)

// stubScanner returns a fixed result and counts how often it was asked to scan.
type stubScanner struct {
	entries []listener.Listener
	err     error
	calls   atomic.Int32
}

func (s *stubScanner) Scan(_ context.Context) ([]listener.Listener, error) {
	s.calls.Add(1)
	return s.entries, s.err
}

// useStrategies swaps the scanner constructors and the OS for the test's duration.
func useStrategies(t *testing.T, os string, primary, lsof *stubScanner) {
	t.Helper()
	origGOOS, origPrimary, origLsof := goos, newGopsutilScanner, newLsofScanner
	t.Cleanup(func() {
		goos, newGopsutilScanner, newLsofScanner = origGOOS, origPrimary, origLsof
	})
	goos = os
	newGopsutilScanner = func() types.PortScanner { return primary }
	newLsofScanner = func() types.PortScanner { return lsof }
}

func TestNewScannerDoesNotScan(t *testing.T) {
	for _, os := range []string{"darwin", "linux", "windows"} {
		t.Run(os, func(t *testing.T) {
			primary := &stubScanner{entries: []listener.Listener{{Port: 3000, PID: 0}}}
			lsof := &stubScanner{entries: []listener.Listener{{Port: 3000, PID: 42}}}
			useStrategies(t, os, primary, lsof)

			_ = NewScanner()

			if n := primary.calls.Load() + lsof.calls.Load(); n != 0 {
				t.Fatalf("NewScanner ran %d scans, want 0", n)
			}
		})
	}
}

var (
	pidZeroListeners = []listener.Listener{{Port: 3000, PID: 0, State: "LISTEN"}}
	ownedListeners   = []listener.Listener{{Port: 3000, PID: 1234, ProcessName: "node", State: "LISTEN"}}
)

func TestScanFallsBackToLsofWhenPrimaryIsUnusable(t *testing.T) {
	cases := map[string]*stubScanner{
		"only pid 0 listeners": {entries: pidZeroListeners},
		"no listeners":         {entries: []listener.Listener{}},
		"error":                {err: errors.New("primary broke")},
	}
	for name, primary := range cases {
		t.Run(name, func(t *testing.T) {
			lsof := &stubScanner{entries: ownedListeners}
			useStrategies(t, "darwin", primary, lsof)

			got, err := NewScanner().Scan(context.Background())

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, ownedListeners) {
				t.Fatalf("got %+v, want lsof listeners %+v", got, ownedListeners)
			}
		})
	}
}

func TestScanTriesTheStrategyThatLastWonFirst(t *testing.T) {
	primary := &stubScanner{entries: pidZeroListeners}
	lsof := &stubScanner{entries: ownedListeners}
	useStrategies(t, "darwin", primary, lsof)
	s := NewScanner()

	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatalf("first scan: %v", err)
	}
	primary.calls.Store(0)

	got, err := s.Scan(context.Background())

	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if !reflect.DeepEqual(got, ownedListeners) {
		t.Fatalf("got %+v, want lsof listeners %+v", got, ownedListeners)
	}
	if n := primary.calls.Load(); n != 0 {
		t.Fatalf("primary scanned %d times after lsof won, want 0", n)
	}
}

func TestScanSwitchesBackWhenThePreferredStrategyBecomesUnusable(t *testing.T) {
	primary := &stubScanner{entries: pidZeroListeners}
	lsof := &stubScanner{entries: ownedListeners}
	useStrategies(t, "darwin", primary, lsof)
	s := NewScanner()
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatalf("first scan: %v", err)
	}

	// lsof is now preferred; make it fail and the primary recover.
	lsof.entries, lsof.err = nil, errors.New("lsof broke")
	primary.entries = ownedListeners

	got, err := s.Scan(context.Background())

	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if !reflect.DeepEqual(got, ownedListeners) {
		t.Fatalf("got %+v, want primary listeners %+v", got, ownedListeners)
	}

	lsof.calls.Store(0)
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatalf("third scan: %v", err)
	}
	if n := lsof.calls.Load(); n != 0 {
		t.Fatalf("lsof scanned %d times after primary won back, want 0", n)
	}
}

func TestScanWhenBothStrategiesAreUnusable(t *testing.T) {
	primaryErr := errors.New("primary broke")
	lsofErr := errors.New("lsof broke")
	lsofPIDZero := []listener.Listener{{Port: 5000, PID: 0, State: "LISTEN"}}

	cases := []struct {
		name        string
		primary     *stubScanner
		lsof        *stubScanner
		wantEntries []listener.Listener
		wantErr     error
	}{
		{
			name:    "both error returns the preferred strategy's error",
			primary: &stubScanner{err: primaryErr},
			lsof:    &stubScanner{err: lsofErr},
			wantErr: primaryErr,
		},
		{
			name:        "only the preferred errors returns the other result",
			primary:     &stubScanner{err: primaryErr},
			lsof:        &stubScanner{entries: lsofPIDZero},
			wantEntries: lsofPIDZero,
		},
		{
			name:        "only the other errors returns the preferred result",
			primary:     &stubScanner{entries: pidZeroListeners},
			lsof:        &stubScanner{err: lsofErr},
			wantEntries: pidZeroListeners,
		},
		{
			name:        "neither errors favors the preferred result",
			primary:     &stubScanner{entries: []listener.Listener{}},
			lsof:        &stubScanner{entries: lsofPIDZero},
			wantEntries: []listener.Listener{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useStrategies(t, "darwin", tc.primary, tc.lsof)

			got, err := NewScanner().Scan(context.Background())

			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && !reflect.DeepEqual(got, tc.wantEntries) {
				t.Fatalf("got %+v, want %+v", got, tc.wantEntries)
			}
		})
	}
}

func TestScanBothErrorReturnsErrorOfTheStrategyThatWonLast(t *testing.T) {
	primary := &stubScanner{entries: pidZeroListeners}
	lsof := &stubScanner{entries: ownedListeners}
	useStrategies(t, "darwin", primary, lsof)
	s := NewScanner()
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatalf("first scan: %v", err)
	}

	lsofErr := errors.New("lsof broke")
	primary.entries, primary.err = nil, errors.New("primary broke")
	lsof.entries, lsof.err = nil, lsofErr

	if _, err := s.Scan(context.Background()); !errors.Is(err, lsofErr) {
		t.Fatalf("err = %v, want lsof's error %v", err, lsofErr)
	}
}

func TestScanKeepsThePreferredStrategyWhenBothAreUnusable(t *testing.T) {
	primary := &stubScanner{entries: pidZeroListeners}
	lsof := &stubScanner{err: errors.New("lsof broke")}
	useStrategies(t, "darwin", primary, lsof)
	s := NewScanner()
	_, _ = s.Scan(context.Background())

	primary.entries = ownedListeners
	lsof.entries, lsof.err = ownedListeners, nil
	lsof.calls.Store(0)

	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if n := lsof.calls.Load(); n != 0 {
		t.Fatalf("lsof scanned %d times, want primary to stay preferred", n)
	}
}

func TestConcurrentScansAreSafe(t *testing.T) {
	primary := &stubScanner{entries: pidZeroListeners}
	lsof := &stubScanner{entries: ownedListeners}
	useStrategies(t, "darwin", primary, lsof)
	s := NewScanner()

	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := s.Scan(context.Background())
			if err != nil || !reflect.DeepEqual(got, ownedListeners) {
				t.Errorf("got %+v, %v; want lsof listeners", got, err)
			}
		}()
	}
	wg.Wait()
}

func TestScanOffMacOSUsesOnlyThePrimaryStrategy(t *testing.T) {
	for _, os := range []string{"linux", "windows"} {
		t.Run(os, func(t *testing.T) {
			primary := &stubScanner{entries: pidZeroListeners}
			lsof := &stubScanner{entries: ownedListeners}
			useStrategies(t, os, primary, lsof)

			got, err := NewScanner().Scan(context.Background())

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, pidZeroListeners) {
				t.Fatalf("got %+v, want primary listeners %+v", got, pidZeroListeners)
			}
			if n := lsof.calls.Load(); n != 0 {
				t.Fatalf("lsof scanned %d times off macOS, want 0", n)
			}
		})
	}
}
