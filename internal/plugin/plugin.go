// Package plugin définit les transporteurs (hébergeurs) et transitaires (debrid) de Fret.
// Les plugins sont compilés dans le binaire et inscrits dans un registre au démarrage.
//
// Un plugin ne connaît ni la base ni le quai : il reçoit un lien et, s'il en faut un, un compte
// (clé d'API déjà déchiffrée), et renvoie une Delivery (lien direct) ou une erreur classée.
package plugin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Kind distingue transporteurs et transitaires.
type Kind string

const (
	KindHoster Kind = "hoster" // transporteur : 1fichier…
	KindDebrid Kind = "debrid" // transitaire : AllDebrid, Real-Debrid…
)

// Account est un compte prêt à l'emploi (identifiants déchiffrés).
type Account struct {
	ID     int64
	Plugin string
	APIKey string
}

// AccountStatus est l'état d'un compte vérifié auprès du service.
type AccountStatus struct {
	Premium   bool
	ExpiresAt time.Time // zéro si inconnue ou sans objet
	Username  string
	Detail    string // info complémentaire lisible (quota, points…)
}

// Delivery est le résultat d'une résolution : de quoi télécharger le fichier.
type Delivery struct {
	URL         string // lien direct
	Filename    string // nom proposé, "" si inconnu
	Size        int64  // -1 si inconnue
	MaxSegments int    // 0 : pas de limite imposée ; 1 : un seul flux
	Via         string // nom du transitaire utilisé, "" sinon
}

// FileInfo décrit un fichier distant avant son départ (vérification du bordereau).
type FileInfo struct {
	Name   string
	Size   int64 // -1 si inconnue
	Online Availability
}

// Availability est la disponibilité d'un fichier.
type Availability string

const (
	Online  Availability = "online"
	Offline Availability = "offline"
	Unknown Availability = "unknown"
)

// Hoster est un transporteur : il sait reconnaître ses liens et en tirer un lien direct.
type Hoster interface {
	Name() string          // identifiant stable, ex. « 1fichier »
	Title() string         // nom affiché
	Domains() []string     // domaines reconnus (pour le choix d'un transitaire)
	Match(u *url.URL) bool // ce lien est-il pour moi ?
	FreeSlots() int        // portes de quai utilisables sans compte premium (0 = pas de limite)
	Check(ctx context.Context, link string) (FileInfo, error)
	// Resolve renvoie le lien direct ; acc vaut nil sans compte premium.
	Resolve(ctx context.Context, link, password string, acc *Account) (Delivery, error)
	AccountInfo(ctx context.Context, acc Account) (AccountStatus, error)
}

// Debrid est un transitaire : avec un compte, il transforme le lien d'un transporteur en lien direct.
type Debrid interface {
	Name() string
	Title() string
	// Hosts renvoie les domaines pris en charge (mis en cache par l'appelant).
	Hosts(ctx context.Context, acc Account) ([]string, error)
	Unrestrict(ctx context.Context, link, password string, acc Account) (Delivery, error)
	AccountInfo(ctx context.Context, acc Account) (AccountStatus, error)
}

// ErrorKind classe les erreurs des plugins pour décider de la suite.
type ErrorKind int

const (
	ErrTemporary   ErrorKind = iota // réessayer plus tard (avis de passage)
	ErrOffline                      // lien mort : retour expéditeur
	ErrWait                         // attente imposée par le transporteur : retenu en douane
	ErrAuth                         // compte refusé (clé invalide, bloquée, expirée)
	ErrQuota                        // compte valide mais limite atteinte (trafic, quota du jour)
	ErrUnsupported                  // ce transitaire ne prend pas ce lien en charge
	ErrPassword                     // mot de passe manquant ou faux
	ErrPremium                      // réservé aux comptes premium
	ErrPermanent                    // inutile de réessayer tel quel
)

// Error est une erreur classée de plugin.
type Error struct {
	Kind ErrorKind
	Wait time.Duration // pour ErrWait (et éventuellement ErrTemporary) : délai conseillé
	Msg  string
	Err  error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Msg + " : " + e.Err.Error()
	}
	return e.Msg
}

func (e *Error) Unwrap() error { return e.Err }

// Errorf crée une erreur classée.
func Errorf(kind ErrorKind, format string, args ...any) *Error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}

// WaitFor crée une erreur d'attente imposée.
func WaitFor(d time.Duration, format string, args ...any) *Error {
	return &Error{Kind: ErrWait, Wait: d, Msg: fmt.Sprintf(format, args...)}
}

// KindOf renvoie la classe d'une erreur ; une erreur non classée est temporaire.
func KindOf(err error) ErrorKind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ErrTemporary
}

// WaitOf renvoie l'attente conseillée par une erreur classée.
func WaitOf(err error) time.Duration {
	var e *Error
	if errors.As(err, &e) {
		return e.Wait
	}
	return 0
}

// MatchDomain indique si host est domain ou l'un de ses sous-domaines.
func MatchDomain(host, domain string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	domain = strings.ToLower(domain)
	return host == domain || strings.HasSuffix(host, "."+domain)
}
