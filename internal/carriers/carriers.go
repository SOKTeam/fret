// Package carriers choisit, pour chaque lien, qui le transporte : un transitaire agréé, le compte premium
// du transporteur, son mode gratuit, ou un simple lien direct. Il implémente queue.Resolver.
package carriers

import (
	"context"
	"log/slog"
	"net/url"
	"strings"

	"github.com/laidwin/fret/internal/accounts"
	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/queue"
	"github.com/laidwin/fret/internal/transfer"
)

// Resolver est la chaîne de résolution des liens.
type Resolver struct {
	reg    *plugin.Registry
	acc    *accounts.Service
	client *transfer.Client
	log    *slog.Logger
}

// New crée la chaîne de résolution.
func New(reg *plugin.Registry, acc *accounts.Service, client *transfer.Client, log *slog.Logger) *Resolver {
	return &Resolver{reg: reg, acc: acc, client: client, log: log}
}

var _ queue.Resolver = (*Resolver)(nil)

func hostname(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// HosterOf renvoie le nom du transporteur (plugin) d'un lien, ou son domaine.
func (r *Resolver) HosterOf(link string) string {
	if h := r.reg.HosterFor(link); h != nil {
		return h.Name()
	}
	return hostname(link)
}

// SlotLimit applique la limite des comptes gratuits, sauf si un transitaire ou un compte premium couvre le transporteur.
func (r *Resolver) SlotLimit(ctx context.Context, hoster string) int {
	h := r.reg.Hoster(hoster)
	if h == nil || h.FreeSlots() == 0 {
		return 0
	}
	if r.acc.Covered(ctx, h) {
		return 0
	}
	return h.FreeSlots()
}

// Resolve essaie dans l'ordre : transitaires agréés qui prennent l'hébergeur, compte premium du
// transporteur, mode gratuit, lien direct. Un compte refusé ou à court de quota est signalé et sauté.
func (r *Resolver) Resolve(ctx context.Context, link, password string) (queue.Resolution, error) {
	host := hostname(link)
	h := r.reg.HosterFor(link)

	var lastErr error
	for _, u := range r.acc.DebridsFor(ctx, host) {
		d, err := u.Debrid.Unrestrict(ctx, link, password, u.Account)
		if err == nil {
			return toResolution(d, false), nil
		}
		if ctx.Err() != nil {
			return queue.Resolution{}, ctx.Err()
		}
		switch plugin.KindOf(err) {
		case plugin.ErrOffline, plugin.ErrPassword:
			return queue.Resolution{}, err // le transitaire a vu le fichier : inutile d'insister ailleurs
		case plugin.ErrAuth, plugin.ErrQuota:
			r.acc.Report(ctx, u.ID, err)
		}
		r.log.Info("transitaire écarté pour ce colis", "debrid", u.Debrid.Name(), "err", err)
		lastErr = err
	}

	if h != nil {
		if u := r.acc.HosterAccount(ctx, h.Name()); u != nil {
			d, err := h.Resolve(ctx, link, password, &u.Account)
			if err == nil {
				return toResolution(d, false), nil
			}
			k := plugin.KindOf(err)
			if k != plugin.ErrAuth && k != plugin.ErrQuota {
				return queue.Resolution{}, err
			}
			r.acc.Report(ctx, u.ID, err)
			r.log.Info("compte premium écarté, passage en gratuit", "hoster", h.Name(), "err", err)
		}
		d, err := h.Resolve(ctx, link, password, nil)
		if err != nil {
			return queue.Resolution{}, err
		}
		return toResolution(d, false), nil
	}

	// Pas de plugin pour ce lien : un transitaire l'a peut-être refusé pour une raison passagère.
	if lastErr != nil && plugin.KindOf(lastErr) == plugin.ErrTemporary {
		return queue.Resolution{}, lastErr
	}
	return queue.Resolution{URL: link, Size: -1, Direct: true}, nil
}

func toResolution(d plugin.Delivery, direct bool) queue.Resolution {
	return queue.Resolution{
		URL: d.URL, Filename: d.Filename, Size: d.Size, MaxSegments: d.MaxSegments, Via: d.Via, Direct: direct,
	}
}

// CheckResult est la disponibilité d'un lien avant son départ (bordereau).
type CheckResult struct {
	URL    string              `json:"url"`
	Hoster string              `json:"hoster"`
	Name   string              `json:"name"`
	Size   int64               `json:"size"`
	Online plugin.Availability `json:"online"`
	Note   string              `json:"note"`
}

// Check vérifie un lien : page du transporteur s'il a un plugin, sinon sonde HTTP.
func (r *Resolver) Check(ctx context.Context, link string) CheckResult {
	res := CheckResult{URL: link, Hoster: r.HosterOf(link), Size: -1, Online: plugin.Unknown}
	if h := r.reg.HosterFor(link); h != nil {
		info, err := h.Check(ctx, link)
		if err != nil {
			res.Note = err.Error()
			return res
		}
		res.Name, res.Size, res.Online = info.Name, info.Size, info.Online
		return res
	}
	info, err := r.client.Probe(ctx, link)
	switch {
	case err == nil && strings.HasPrefix(strings.ToLower(info.ContentType), "text/html"):
		if len(r.acc.DebridsFor(ctx, hostname(link))) == 0 {
			res.Note = "page web : aucun transporteur ni transitaire pour ce lien"
		}
	case err == nil:
		res.Name, res.Size, res.Online = info.Filename, info.Size, plugin.Online
	case transfer.KindOf(err) == transfer.KindOffline:
		res.Online, res.Note = plugin.Offline, err.Error()
	default:
		res.Note = err.Error()
	}
	return res
}
