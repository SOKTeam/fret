package core

import (
	"fmt"
	"strconv"
	"strings"
)

// Priority sets the departure order of files in the queue.
type Priority string

const (
	PriorityExpress  Priority = "express"  // next free door
	PriorityStandard Priority = "standard" // next in line
	PriorityNight    Priority = "night"    // only during the night slot
)

// Valid reports whether p is a known priority.
func (p Priority) Valid() bool {
	switch p {
	case PriorityExpress, PriorityStandard, PriorityNight:
		return true
	}
	return false
}

// Rank returns the departure rank: the lower, the sooner the file leaves.
func (p Priority) Rank() int {
	switch p {
	case PriorityExpress:
		return 0
	case PriorityStandard:
		return 1
	default:
		return 2
	}
}

// ParcelNumber formats a file id as a displayable parcel number: 42 → "FR-0042".
func ParcelNumber(id int64) string {
	return fmt.Sprintf("FR-%04d", id)
}

// ParseParcelNumber is the inverse of ParcelNumber. It also accepts a bare integer.
func ParseParcelNumber(s string) (int64, error) {
	s = strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "FR-")
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid parcel number: %q", s)
	}
	return id, nil
}
