package plugin

import (
	"net/url"
	"sort"
)

// Registry rassemble les plugins disponibles.
type Registry struct {
	hosters []Hoster
	debrids []Debrid
}

// NewRegistry crée un registre à partir des plugins fournis.
func NewRegistry(hosters []Hoster, debrids []Debrid) *Registry {
	return &Registry{hosters: hosters, debrids: debrids}
}

// Hosters renvoie les transporteurs, dans l'ordre d'inscription.
func (r *Registry) Hosters() []Hoster { return r.hosters }

// Debrids renvoie les transitaires, dans l'ordre d'inscription.
func (r *Registry) Debrids() []Debrid { return r.debrids }

// HosterFor renvoie le transporteur qui reconnaît ce lien, ou nil (lien direct).
func (r *Registry) HosterFor(link string) Hoster {
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	for _, h := range r.hosters {
		if h.Match(u) {
			return h
		}
	}
	return nil
}

// Hoster renvoie un transporteur par son nom.
func (r *Registry) Hoster(name string) Hoster {
	for _, h := range r.hosters {
		if h.Name() == name {
			return h
		}
	}
	return nil
}

// Debrid renvoie un transitaire par son nom.
func (r *Registry) Debrid(name string) Debrid {
	for _, d := range r.debrids {
		if d.Name() == name {
			return d
		}
	}
	return nil
}

// Known indique si un nom de plugin existe, et de quelle sorte.
func (r *Registry) Known(name string) (Kind, bool) {
	if r.Hoster(name) != nil {
		return KindHoster, true
	}
	if r.Debrid(name) != nil {
		return KindDebrid, true
	}
	return "", false
}

// Names renvoie tous les noms de plugins, triés (pour les messages d'erreur).
func (r *Registry) Names() []string {
	var out []string
	for _, h := range r.hosters {
		out = append(out, h.Name())
	}
	for _, d := range r.debrids {
		out = append(out, d.Name())
	}
	sort.Strings(out)
	return out
}
