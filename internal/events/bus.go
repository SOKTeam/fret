// Package events est le bus interne : le moteur publie, l'API (SSE) et les autres composants s'abonnent.
package events

import (
	"sync"
	"sync/atomic"
	"time"
)

// Event est un message publié sur le bus.
type Event struct {
	ID   uint64    `json:"id"`
	Type string    `json:"type"` // ex. « file.status », « queue.state »
	At   time.Time `json:"at"`
	Data any       `json:"data,omitempty"`
}

// Bus diffuse chaque événement à tous les abonnés. Il ne bloque jamais l'émetteur :
// un abonné trop lent perd des événements (compté dans Dropped) et doit se resynchroniser via l'API.
type Bus struct {
	mu      sync.RWMutex
	subs    map[*Subscription]struct{}
	nextID  atomic.Uint64
	dropped atomic.Uint64
	closed  bool
}

// Subscription est un abonnement au bus.
type Subscription struct {
	C    <-chan Event
	c    chan Event
	bus  *Bus
	once sync.Once
}

// New crée un bus vide.
func New() *Bus {
	return &Bus{subs: make(map[*Subscription]struct{})}
}

// Subscribe crée un abonnement avec un tampon de buffer événements.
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

// Close retire l'abonnement et ferme son canal. Appels multiples sans effet.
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

// Publish diffuse un événement et renvoie son identifiant.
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

// Dropped renvoie le nombre total d'événements perdus par des abonnés trop lents.
func (b *Bus) Dropped() uint64 { return b.dropped.Load() }

// Close ferme tous les abonnements ; les publications suivantes ne sont plus diffusées.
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
