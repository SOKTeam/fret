// Package events is the internal bus: the engine publishes, the API (SSE) and other components subscribe.
package events

import (
	"sync"
	"sync/atomic"
	"time"
)

// Event is a message published on the bus.
type Event struct {
	ID   uint64    `json:"id"`
	Type string    `json:"type"` // e.g. "file.updated", "queue.state"
	At   time.Time `json:"at"`
	Data any       `json:"data,omitempty"`
}

// Bus broadcasts every event to every subscriber. It never blocks the publisher:
// a subscriber that is too slow loses events (counted in Dropped) and must resynchronise through the API.
type Bus struct {
	mu      sync.RWMutex
	subs    map[*Subscription]struct{}
	nextID  atomic.Uint64
	dropped atomic.Uint64
	closed  bool
}

// Subscription is a subscription to the bus.
type Subscription struct {
	C    <-chan Event
	c    chan Event
	bus  *Bus
	once sync.Once
}

// New creates an empty bus.
func New() *Bus {
	return &Bus{subs: make(map[*Subscription]struct{})}
}

// Subscribe creates a subscription buffering up to buffer events.
func (b *Bus) Subscribe(buffer int) *Subscription {
	c := make(chan Event, buffer)
	s := &Subscription{C: c, c: c, bus: b}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(c)
		return s
	}
	b.subs[s] = struct{}{}
	return s
}

// Close removes the subscription and closes its channel. Further calls do nothing.
func (s *Subscription) Close() {
	s.once.Do(func() {
		s.bus.mu.Lock()
		defer s.bus.mu.Unlock()
		if _, ok := s.bus.subs[s]; ok {
			delete(s.bus.subs, s)
			close(s.c)
		}
	})
}

// Publish broadcasts an event and returns its id.
func (b *Bus) Publish(typ string, data any) uint64 {
	ev := Event{ID: b.nextID.Add(1), Type: typ, At: time.Now().UTC(), Data: data}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for s := range b.subs {
		select {
		case s.c <- ev:
		default:
			b.dropped.Add(1)
		}
	}
	return ev.ID
}

// Dropped returns the total number of events lost by slow subscribers.
func (b *Bus) Dropped() uint64 { return b.dropped.Load() }

// Close closes every subscription; later publications are no longer delivered.
func (b *Bus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for s := range b.subs {
		close(s.c)
		delete(b.subs, s)
	}
}
