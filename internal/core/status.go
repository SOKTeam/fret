// Package core contient le modèle de domaine de Fret : statuts, priorités, numéros de colis.
// Le code utilise les termes techniques anglais ; le lexique Fret n'apparaît que dans l'interface.
package core

import (
	"fmt"
	"slices"
)

// Status est l'état d'un fichier (colis) dans le moteur.
// Correspondance avec l'interface : docs/brand/DIRECTION.md, section « Statuts ».
type Status string

const (
	StatusQueued      Status = "queued"      // À quai
	StatusResolving   Status = "resolving"   // Chez le transitaire
	StatusWaiting     Status = "waiting"     // Retenu en douane
	StatusDownloading Status = "downloading" // En transit
	StatusRetrying    Status = "retrying"    // Avis de passage
	StatusPaused      Status = "paused"      // Bloqué au quai
	StatusVerifying   Status = "verifying"   // Contrôle à réception
	StatusExtracting  Status = "extracting"  // Déballage
	StatusFinished    Status = "finished"    // Livré · déballé
	StatusOffline     Status = "offline"     // Retour expéditeur
	StatusCorrupted   Status = "corrupted"   // Colis endommagé
	StatusDuplicate   Status = "duplicate"   // Déjà en entrepôt
)

// Statuses liste tous les statuts, dans l'ordre du parcours d'un colis.
var Statuses = []Status{
	StatusQueued, StatusResolving, StatusWaiting, StatusDownloading, StatusRetrying, StatusPaused,
	StatusVerifying, StatusExtracting, StatusFinished, StatusOffline, StatusCorrupted, StatusDuplicate,
}

// transitions décrit les passages autorisés. Tout passage absent est refusé.
var transitions = map[Status][]Status{
	StatusQueued:      {StatusResolving, StatusPaused, StatusDuplicate},
	StatusResolving:   {StatusDownloading, StatusWaiting, StatusRetrying, StatusOffline, StatusPaused, StatusQueued, StatusDuplicate},
	StatusWaiting:     {StatusResolving, StatusPaused, StatusQueued},
	StatusDownloading: {StatusVerifying, StatusRetrying, StatusOffline, StatusPaused, StatusQueued},
	StatusRetrying:    {StatusQueued, StatusResolving, StatusOffline, StatusPaused},
	StatusPaused:      {StatusQueued},
	StatusVerifying:   {StatusExtracting, StatusFinished, StatusCorrupted, StatusDuplicate},
	StatusExtracting:  {StatusFinished, StatusCorrupted},
	// États finaux : seul un renvoi manuel (retour au quai) est possible, sauf le déballage d'un livré.
	// Livré : renvoi manuel, ou déballage dès que tous les volumes de l'archive sont arrivés.
	StatusFinished:  {StatusQueued, StatusExtracting},
	StatusOffline:   {StatusQueued},
	StatusCorrupted: {StatusQueued},
	StatusDuplicate: {StatusQueued},
}

// Valid indique si s est un statut connu.
func (s Status) Valid() bool {
	_, ok := transitions[s]
	return ok
}

// CanTransition indique si le passage de s vers next est autorisé.
func (s Status) CanTransition(next Status) bool {
	return slices.Contains(transitions[s], next)
}

// Terminal indique si le colis a fini son parcours (avec ou sans succès).
func (s Status) Terminal() bool {
	switch s {
	case StatusFinished, StatusOffline, StatusCorrupted, StatusDuplicate:
		return true
	}
	return false
}

// Active indique si le colis occupe une porte de quai.
func (s Status) Active() bool {
	switch s {
	case StatusResolving, StatusWaiting, StatusDownloading:
		return true
	}
	return false
}

// TransitionError signale un passage d'état interdit.
type TransitionError struct {
	From, To Status
}

func (e *TransitionError) Error() string {
	return fmt.Sprintf("transition interdite : %s → %s", e.From, e.To)
}

// Transition renvoie une erreur si le passage de from vers to est interdit.
func Transition(from, to Status) error {
	if !from.Valid() || !to.Valid() || !from.CanTransition(to) {
		return &TransitionError{From: from, To: to}
	}
	return nil
}
