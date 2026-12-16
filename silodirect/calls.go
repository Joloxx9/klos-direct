package silodirect

import (
	"context"
	"sync"
	"time"
)

// tombstoneLife is how long a Cancel that arrives before its call is remembered. It
// matches the lifetime of a staged route in the core: a cancel that old has no call
// left to meet.
const tombstoneLife = 30 * time.Second

// calls tracks the calls an app can cancel. The wrapper gives each call a positive
// ID, unique per client, and Cancel(id) ends the call that holds it. A Cancel that
// arrives before the call starts is remembered, so the call returns cancelled as soon
// as it starts, whichever thread ran first.
type calls struct {
	mu     sync.Mutex
	now    func() time.Time
	active map[int64]context.CancelFunc
	tombs  map[int64]time.Time // call ID to when its Cancel arrived
}

func newCalls() *calls {
	return &calls{now: time.Now, active: map[int64]context.CancelFunc{}, tombs: map[int64]time.Time{}}
}

// begin starts call id. It returns the context that Cancel ends and the function that
// finishes the call; the caller always runs it. It returns cancelled for a call whose
// Cancel came first, and invalid_argument for an ID that is not positive or that
// another running call holds.
func (c *calls) begin(id int64) (context.Context, func(), error) {
	if id < 1 {
		return nil, nil, invalid("a call ID is positive")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked()
	if _, ok := c.tombs[id]; ok {
		delete(c.tombs, id)
		return nil, nil, errCancelled
	}
	if _, ok := c.active[id]; ok {
		return nil, nil, invalid("a call with this ID is running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.active[id] = cancel
	return ctx, func() {
		c.mu.Lock()
		delete(c.active, id)
		c.mu.Unlock()
		cancel()
	}, nil
}

// cancel ends the running call that holds id, or remembers the cancel for a call that
// has not started. An ID that is not positive is ignored.
func (c *calls) cancel(id int64) {
	if id < 1 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked()
	if cancel, ok := c.active[id]; ok {
		cancel()
		return
	}
	c.tombs[id] = c.now()
}

// sweepLocked forgets the cancels that no call met within tombstoneLife.
func (c *calls) sweepLocked() {
	now := c.now()
	for id, at := range c.tombs {
		if !now.Before(at.Add(tombstoneLife)) {
			delete(c.tombs, id)
		}
	}
}
