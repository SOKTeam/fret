package plugin

import (
	"net/url"
	"sort"
)

// Registry gathers the available plugins.
type Registry struct {
	hosters []Hoster
	debrids []Debrid
}

// NewRegistry creates a registry from the given plugins.
func NewRegistry(hosters []Hoster, debrids []Debrid) *Registry {
	return &Registry{hosters: hosters, debrids: debrids}
}

// Hosters returns the carriers, in registration order.
func (r *Registry) Hosters() []Hoster { return r.hosters }

// Debrids returns the forwarders, in registration order.
func (r *Registry) Debrids() []Debrid { return r.debrids }

// HosterFor returns the carrier that recognises this link, or nil (direct link).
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

// Hoster returns a carrier by name.
func (r *Registry) Hoster(name string) Hoster {
	for _, h := range r.hosters {
		if h.Name() == name {
			return h
		}
	}
	return nil
}

// Debrid returns a forwarder by name.
func (r *Registry) Debrid(name string) Debrid {
	for _, d := range r.debrids {
		if d.Name() == name {
			return d
		}
	}
	return nil
}

// Known reports whether a plugin name exists, and of which kind.
func (r *Registry) Known(name string) (Kind, bool) {
	if r.Hoster(name) != nil {
		return KindHoster, true
	}
	if r.Debrid(name) != nil {
		return KindDebrid, true
	}
	return "", false
}

// Names returns every plugin name, sorted (for error messages).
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

// Credentials returns what an account of this plugin needs ("" for an unknown plugin).
func (r *Registry) Credentials(name string) Credentials {
	if h := r.Hoster(name); h != nil {
		return CredentialsOf(h)
	}
	if d := r.Debrid(name); d != nil {
		return CredentialsOf(d)
	}
	return ""
}
