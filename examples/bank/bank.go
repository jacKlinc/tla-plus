// The same bank as Wire.tla with Atomic = FALSE: the balance check and the withdrawal
// take the lock separately, so another transfer fits in the gap between them.
package bank

import "sync"

type Bank struct {
	mu   sync.Mutex
	acct map[string]int
}

func New() *Bank {
	return &Bank{acct: map[string]int{"alice": 1, "bob": 1}}
}

func (b *Bank) Transfer(from, to string, amount int) {
	b.mu.Lock()
	enough := b.acct[from] >= amount
	b.mu.Unlock()

	// Wire.tla state 2 to state 3: the other transfer checks here, and also sees enough.
	if !enough {
		return
	}

	b.mu.Lock()
	b.acct[from] -= amount
	b.acct[to] += amount
	b.mu.Unlock()
}

func (b *Bank) Balance(who string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.acct[who]
}
