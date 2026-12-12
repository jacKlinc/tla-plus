package bank

import (
	"sync"
	"testing"
)

// Two concurrent transfers out of bob's 1 — the behaviour Wire.race.fails.cfg finds every time.
// Every map access is behind the mutex, so -race has nothing to report.
func TestNoOverdraft(t *testing.T) {
	b := New()

	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.Transfer("bob", "alice", 1)
		}()
	}
	wg.Wait()

	if got := b.Balance("bob"); got < 0 {
		t.Fatalf("bob overdrawn: %d", got)
	}
}
