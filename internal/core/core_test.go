package core

import (
	"errors"
	"testing"
)

func TestHappyPath(t *testing.T) {
	path := []Status{StatusQueued, StatusResolving, StatusDownloading, StatusVerifying, StatusExtracting, StatusFinished}
	for i := 1; i < len(path); i++ {
		if err := Transition(path[i-1], path[i]); err != nil {
			t.Fatalf("normal path refused: %v", err)
		}
	}
}

func TestForbiddenTransitions(t *testing.T) {
	cases := [][2]Status{
		{StatusQueued, StatusFinished},       // no delivery without transport
		{StatusFinished, StatusDownloading},  // a delivered file only leaves again through the queue
		{StatusPaused, StatusDownloading},    // resuming goes back through the queue
		{StatusVerifying, StatusDownloading}, // no return to transit after verification
		{"unknown", StatusQueued},
		{StatusQueued, "unknown"},
	}
	for _, c := range cases {
		err := Transition(c[0], c[1])
		var te *TransitionError
		if !errors.As(err, &te) {
			t.Errorf("%s → %s should have been refused", c[0], c[1])
		}
	}
}

func TestEveryStatusHasRules(t *testing.T) {
	for _, s := range Statuses {
		if !s.Valid() {
			t.Errorf("%s has no transition rules", s)
		}
	}
	if len(Statuses) != len(transitions) {
		t.Errorf("Statuses (%d) and transitions (%d) do not match", len(Statuses), len(transitions))
	}
}

func TestTerminalCanRequeue(t *testing.T) {
	for _, s := range Statuses {
		if s.Terminal() && !s.CanTransition(StatusQueued) {
			t.Errorf("%s is terminal but cannot be sent back to the queue", s)
		}
	}
}

func TestParcelNumber(t *testing.T) {
	if got := ParcelNumber(42); got != "FR-0042" {
		t.Errorf("ParcelNumber(42) = %s", got)
	}
	if got := ParcelNumber(123456); got != "FR-123456" {
		t.Errorf("ParcelNumber(123456) = %s", got)
	}
	for _, in := range []string{"FR-0042", "fr-42", "42"} {
		id, err := ParseParcelNumber(in)
		if err != nil || id != 42 {
			t.Errorf("ParseParcelNumber(%q) = %d, %v", in, id, err)
		}
	}
	for _, in := range []string{"", "FR-", "FR-0", "FR-abc", "-3"} {
		if _, err := ParseParcelNumber(in); err == nil {
			t.Errorf("ParseParcelNumber(%q) should have failed", in)
		}
	}
}

func TestPriority(t *testing.T) {
	if PriorityExpress.Rank() >= PriorityStandard.Rank() || PriorityStandard.Rank() >= PriorityNight.Rank() {
		t.Error("wrong priority order")
	}
	if Priority("urgent").Valid() {
		t.Error("unknown priority accepted")
	}
}
