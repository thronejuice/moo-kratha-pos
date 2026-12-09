package realtime

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// tickets are single-use, short-lived passes to open a WebSocket. A browser cannot set an Authorization header
// on a WebSocket, and a long-lived token in the URL would end up in logs; a ticket that works once, for 30
// seconds, is harmless if it leaks. They live in memory: a restart only means clients ask for a new one.
type tickets struct {
	ttl time.Duration
	now func() time.Time

	mu sync.Mutex
	m  map[string]ticket
}

type ticket struct {
	id      *Identity
	expires time.Time
}

func newTickets(ttl time.Duration, now func() time.Time) *tickets {
	return &tickets{ttl: ttl, now: now, m: make(map[string]ticket)}
}

func (t *tickets) issue(id *Identity) (string, time.Time, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", time.Time{}, fmt.Errorf("make ticket: %w", err)
	}
	tok := hex.EncodeToString(b[:])
	now := t.now()
	exp := now.Add(t.ttl)
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.m { // drop expired ones; the map stays tiny
		if !v.expires.After(now) {
			delete(t.m, k)
		}
	}
	t.m[tok] = ticket{id: id, expires: exp}
	return tok, exp, nil
}

// redeem returns the identity the ticket was issued for and removes it, so it cannot be used twice.
func (t *tickets) redeem(tok string) (*Identity, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.m[tok]
	if !ok {
		return nil, false
	}
	delete(t.m, tok)
	if !v.expires.After(t.now()) {
		return nil, false
	}
	return v.id, true
}
