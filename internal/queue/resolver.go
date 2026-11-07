package queue

import (
	"context"
	"net/url"
	"strings"
)

// Resolution est le lien direct obtenu pour un colis, avec ses contraintes.
type Resolution struct {
	URL         string
	Filename    string // nom proposé par le transporteur ou le transitaire, "" si inconnu
	Size        int64  // -1 si inconnue
	MaxSegments int    // 0 : pas de limite
	Via         string // transitaire utilisé, "" sinon
	Direct      bool   // lien direct, sans plugin : une page web n'est alors pas un fichier
}

// Resolver transforme le lien d'origine d'un colis en lien téléchargeable (plugins, comptes).
// Ses erreurs sont classées par le paquet plugin (attente imposée, lien mort, mot de passe…).
type Resolver interface {
	Resolve(ctx context.Context, link, password string) (Resolution, error)
	// HosterOf renvoie le nom du transporteur d'un lien (plugin), ou son domaine.
	HosterOf(link string) string
	// SlotLimit renvoie le nombre de portes utilisables en même temps pour ce transporteur (0 : pas de limite).
	SlotLimit(ctx context.Context, hoster string) int
}

// directResolver télécharge les liens tels quels : utilisé quand aucun plugin n'est branché.
type directResolver struct{}

func (directResolver) Resolve(_ context.Context, link, _ string) (Resolution, error) {
	return Resolution{URL: link, Size: -1, Direct: true}, nil
}

func (directResolver) HosterOf(link string) string           { return hostOf(link) }
func (directResolver) SlotLimit(context.Context, string) int { return 0 }

func hostOf(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}
