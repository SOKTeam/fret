package events

import "testing"

func TestPublishReachesAllSubscribers(t *testing.T) {
	b := New()
	a, c := b.Subscribe(4), b.Subscribe(4)
	defer a.Close()
	defer c.Close()

	b.Publish("file.status", map[string]string{"status": "queued"})
	for _, s := range []*Subscription{a, c} {
		ev := <-s.C
		if ev.Type != "file.status" || ev.ID != 1 {
			t.Errorf("unexpected event: %+v", ev)
		}
	}
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	b := New()
	s := b.Subscribe(1)
	defer s.Close()
	for range 5 {
		b.Publish("tick", nil) // must not block
	}
	if b.Dropped() != 4 {
		t.Errorf("Dropped = %d, want 4", b.Dropped())
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	b := New()
	s := b.Subscribe(1)
	s.Close()
	s.Close()
	if _, ok := <-s.C; ok {
		t.Error("the channel should be closed")
	}
	b.Close()
	b.Close()
	late := b.Subscribe(1)
	if _, ok := <-late.C; ok {
		t.Error("a subscription made after the bus is closed must be closed")
	}
	late.Close()
	b.Publish("after", nil)
}
