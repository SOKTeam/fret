package core

import (
	"fmt"
	"strconv"
	"strings"
)

// Priority détermine l'ordre de départ des colis au quai.
type Priority string

const (
	PriorityExpress  Priority = "express"  // prochaine porte libre
	PriorityStandard Priority = "standard" // à la suite du quai
	PriorityNight    Priority = "night"    // seulement pendant les horaires de nuit
)

// Valid indique si p est une priorité connue.
func (p Priority) Valid() bool {
	switch p {
	case PriorityExpress, PriorityStandard, PriorityNight:
		return true
	}
	return false
}

// Rank renvoie le rang de départ : plus il est petit, plus le colis part tôt.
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

// ParcelNumber formate l'identifiant d'un fichier en numéro de colis affichable : 42 → « FR-0042 ».
func ParcelNumber(id int64) string {
	return fmt.Sprintf("FR-%04d", id)
}

// ParseParcelNumber fait l'inverse de ParcelNumber. Il accepte aussi un entier nu.
func ParseParcelNumber(s string) (int64, error) {
	s = strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "FR-")
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("numéro de colis invalide : %q", s)
	}
	return id, nil
}
