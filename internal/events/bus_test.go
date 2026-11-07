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
			t.Errorf("événement inattendu : %+v", ev)
		}
	}
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	b := New()
	s := b.Subscribe(1)
	defer s.Close()
	for range 5 {
		b.Publish("tick", nil) // ne doit pas bloquer
	}
	if b.Dropped() != 4 {
		t.Errorf("Dropped = %d, attendu 4", b.Dropped())
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	b := New()
	s := b.Subscribe(1)
	s.Close()
	s.Close()
	if _, ok := <-s.C; ok {
		t.Error("le canal devrait être fermé")
	}
	b.Close()
	b.Close()
	late := b.Subscribe(1)
	if _, ok := <-late.C; ok {
		t.Error("un abonnement après fermeture du bus doit être fermé")
	}
	late.Close()
	b.Publish("après", nil)
}
