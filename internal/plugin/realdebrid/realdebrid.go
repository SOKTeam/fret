// Package realdebrid est le transitaire Real-Debrid (https://api.real-debrid.com, REST 1.0).
package realdebrid

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

// DefaultBaseURL est l'adresse de l'API.
const DefaultBaseURL = "https://api.real-debrid.com/rest/1.0"

// Debrid est le transitaire Real-Debrid.
type Debrid struct {
	Base string
	Web  *plugin.Web
}

// New crée le transitaire.
func New(web *plugin.Web) *Debrid { return &Debrid{Base: DefaultBaseURL, Web: web} }

func (d *Debrid) Name() string  { return "realdebrid" }
func (d *Debrid) Title() string { return "Real-Debrid" }

type apiError struct {
	Error string `json:"error"`
	Code  *int   `json:"error_code"`
}

func (d *Debrid) call(ctx context.Context, method, path string, form url.Values, key string, out any) error {
	resp, err := d.Web.Do(ctx, plugin.Request{Method: method, URL: d.Base + path, Form: form, Bearer: key})
	if err != nil {
		return err
	}
	if resp.Status >= 400 {
		var e apiError
		if json.Unmarshal(resp.Body, &e) == nil && e.Code != nil {
			return mapError(*e.Code, e.Error)
		}
		if resp.Status == http.StatusForbidden {
			return plugin.Errorf(plugin.ErrAuth, "Real-Debrid refuse l'accès (compte bloqué ou non premium)")
		}
		return plugin.HTTPStatusError(resp.Status, "Real-Debrid")
	}
	if out != nil {
		return resp.DecodeJSON(out)
	}
	return nil
}

// mapError classe les codes numériques documentés.
func mapError(code int, msg string) error {
	e := &plugin.Error{Msg: fmt.Sprintf("Real-Debrid : %s (code %d)", msg, code)}
	switch code {
	case 8, 9, 10, 11, 12, 14, 15, 22:
		e.Kind = plugin.ErrAuth // jeton, accès refusé, compte bloqué, IP refusée…
	case 16, 28, 37:
		e.Kind = plugin.ErrUnsupported
	case 24, 35:
		e.Kind = plugin.ErrOffline // fichier indisponible ou retiré
	case 13:
		e.Kind = plugin.ErrPassword
	case 18, 20, 21, 23, 36:
		e.Kind = plugin.ErrQuota // limite de l'hébergeur, trafic épuisé, usage équitable…
	case 5, 34:
		e.Kind, e.Wait = plugin.ErrTemporary, time.Minute
	default: // maintenance, hébergeur indisponible, service indisponible, erreur interne…
		e.Kind = plugin.ErrTemporary
	}
	return e
}

// Hosts renvoie les domaines pris en charge (liste publique).
func (d *Debrid) Hosts(ctx context.Context, _ plugin.Account) ([]string, error) {
	var hosts []string
	if err := d.call(ctx, "GET", "/hosts/domains", nil, "", &hosts); err != nil {
		return nil, err
	}
	return hosts, nil
}

// Unrestrict débride un lien.
func (d *Debrid) Unrestrict(ctx context.Context, link, password string, acc plugin.Account) (plugin.Delivery, error) {
	form := url.Values{"link": {link}}
	if password != "" {
		form.Set("password", password)
	}
	var u struct {
		Filename string `json:"filename"`
		Filesize int64  `json:"filesize"`
		Download string `json:"download"`
		Chunks   int    `json:"chunks"`
	}
	if err := d.call(ctx, "POST", "/unrestrict/link", form, acc.APIKey, &u); err != nil {
		return plugin.Delivery{}, err
	}
	if u.Download == "" {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "Real-Debrid n'a pas fourni de lien")
	}
	out := plugin.Delivery{URL: u.Download, Filename: u.Filename, Size: -1, Via: d.Title()}
	if u.Filesize > 0 {
		out.Size = u.Filesize
	}
	if u.Chunks > 0 {
		out.MaxSegments = u.Chunks
	}
	return out, nil
}

// AccountInfo vérifie le jeton et renvoie l'état du compte.
func (d *Debrid) AccountInfo(ctx context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	var u struct {
		Username   string `json:"username"`
		Type       string `json:"type"`
		Points     int64  `json:"points"`
		Expiration string `json:"expiration"`
	}
	if err := d.call(ctx, "GET", "/user", nil, acc.APIKey, &u); err != nil {
		return plugin.AccountStatus{}, err
	}
	st := plugin.AccountStatus{Premium: u.Type == "premium", Username: u.Username}
	if t, err := time.Parse(time.RFC3339, u.Expiration); err == nil {
		st.ExpiresAt = t.UTC()
	}
	if u.Points > 0 {
		st.Detail = fmt.Sprintf("%d points de fidélité", u.Points)
	}
	return st, nil
}
