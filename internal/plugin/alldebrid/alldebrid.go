// Package alldebrid est le transitaire AllDebrid (https://docs.alldebrid.com, API v4).
package alldebrid

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

// DefaultBaseURL est l'adresse de l'API.
const DefaultBaseURL = "https://api.alldebrid.com"

// Debrid est le transitaire AllDebrid.
type Debrid struct {
	Base string
	Web  *plugin.Web
	// DelayedPoll est l'intervalle d'interrogation des liens différés (5 s minimum selon la doc).
	DelayedPoll time.Duration
	// DelayedMax est l'attente maximale d'un lien différé avant de réessayer plus tard.
	DelayedMax time.Duration
}

// New crée le transitaire.
func New(web *plugin.Web) *Debrid {
	return &Debrid{Base: DefaultBaseURL, Web: web, DelayedPoll: 5 * time.Second, DelayedMax: 3 * time.Minute}
}

func (d *Debrid) Name() string  { return "alldebrid" }
func (d *Debrid) Title() string { return "AllDebrid" }

// envelope est la forme commune des réponses : {"status":"success","data":{…}} ou {"status":"error","error":{…}}.
type envelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (d *Debrid) call(ctx context.Context, method, path string, form url.Values, key string, out any) error {
	resp, err := d.Web.Do(ctx, plugin.Request{Method: method, URL: d.Base + path, Form: form, Bearer: key})
	if err != nil {
		return err
	}
	var env envelope
	if jerr := json.Unmarshal(resp.Body, &env); jerr != nil || env.Status == "" {
		if resp.Status >= 400 {
			return plugin.HTTPStatusError(resp.Status, "AllDebrid")
		}
		return plugin.Errorf(plugin.ErrTemporary, "réponse illisible d'AllDebrid (HTTP %d)", resp.Status)
	}
	if env.Status != "success" {
		if env.Error == nil {
			return plugin.Errorf(plugin.ErrTemporary, "AllDebrid a renvoyé une erreur sans détail")
		}
		return mapError(env.Error.Code, env.Error.Message)
	}
	if out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return plugin.Errorf(plugin.ErrTemporary, "réponse inattendue d'AllDebrid")
		}
	}
	return nil
}

// mapError classe les codes d'erreur documentés.
func mapError(code, msg string) error {
	e := &plugin.Error{Msg: "AllDebrid : " + msg}
	switch code {
	case "AUTH_MISSING_APIKEY", "AUTH_BAD_APIKEY", "AUTH_BLOCKED", "AUTH_USER_BANNED", "ACCOUNT_INVALID", "NO_SERVER":
		e.Kind = plugin.ErrAuth
	case "LINK_HOST_NOT_SUPPORTED", "LINK_NOT_SUPPORTED", "REDIRECTOR_NOT_SUPPORTED", "BAD_LINK":
		e.Kind = plugin.ErrUnsupported
	case "LINK_DOWN":
		e.Kind = plugin.ErrOffline
	case "LINK_PASS_PROTECTED":
		e.Kind = plugin.ErrPassword
	case "MUST_BE_PREMIUM", "FREE_TRIAL_LIMIT_REACHED", "LINK_HOST_LIMIT_REACHED":
		e.Kind = plugin.ErrQuota
	case "LINK_TOO_MANY_DOWNLOADS", "LINK_HOST_FULL":
		e.Kind, e.Wait = plugin.ErrTemporary, 2*time.Minute
	default: // LINK_HOST_UNAVAILABLE, LINK_TEMPORARY_UNAVAILABLE, LINK_ERROR, MAINTENANCE, GENERIC…
		e.Kind = plugin.ErrTemporary
	}
	return e
}

// Hosts renvoie les domaines pris en charge (liste publique).
func (d *Debrid) Hosts(ctx context.Context, _ plugin.Account) ([]string, error) {
	var data struct {
		Hosts []string `json:"hosts"`
	}
	if err := d.call(ctx, "GET", "/v4/hosts/domains", nil, "", &data); err != nil {
		return nil, err
	}
	return data.Hosts, nil
}

type unlockData struct {
	Link     string `json:"link"`
	Filename string `json:"filename"`
	Filesize int64  `json:"filesize"`
	ID       any    `json:"id"`
	Delayed  int64  `json:"delayed"`
	Streams  []struct {
		ID       any   `json:"id"`
		Filesize int64 `json:"filesize"`
	} `json:"streams"`
}

// Unrestrict débride un lien : lien direct immédiat, différé (à attendre) ou choix de qualité.
func (d *Debrid) Unrestrict(ctx context.Context, link, password string, acc plugin.Account) (plugin.Delivery, error) {
	form := url.Values{"link": {link}}
	if password != "" {
		form.Set("password", password)
	}
	var u unlockData
	if err := d.call(ctx, "POST", "/v4/link/unlock", form, acc.APIKey, &u); err != nil {
		return plugin.Delivery{}, err
	}
	out := plugin.Delivery{URL: u.Link, Filename: u.Filename, Size: sizeOr(u.Filesize), Via: d.Title()}

	// Plusieurs qualités (vidéo) : on prend la plus lourde.
	if len(u.Streams) > 1 {
		best := u.Streams[0]
		for _, s := range u.Streams[1:] {
			if s.Filesize > best.Filesize {
				best = s
			}
		}
		var st struct {
			Link     string `json:"link"`
			Filename string `json:"filename"`
			Filesize int64  `json:"filesize"`
			Delayed  int64  `json:"delayed"`
		}
		f := url.Values{"id": {fmt.Sprint(u.ID)}, "stream": {fmt.Sprint(best.ID)}}
		if err := d.call(ctx, "POST", "/v4/link/streaming", f, acc.APIKey, &st); err != nil {
			return plugin.Delivery{}, err
		}
		out.URL, out.Filename, out.Size, u.Delayed = st.Link, st.Filename, sizeOr(st.Filesize), st.Delayed
	}

	if u.Delayed != 0 {
		link, err := d.waitDelayed(ctx, u.Delayed, acc.APIKey)
		if err != nil {
			return plugin.Delivery{}, err
		}
		out.URL = link
	}
	if out.URL == "" {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "AllDebrid n'a pas fourni de lien")
	}
	return out, nil
}

// waitDelayed attend qu'un lien différé soit prêt (statut 2) ; abandon après DelayedMax.
func (d *Debrid) waitDelayed(ctx context.Context, id int64, key string) (string, error) {
	deadline := time.Now().Add(d.DelayedMax)
	for {
		var st struct {
			Status   int    `json:"status"`
			TimeLeft int64  `json:"time_left"`
			Link     string `json:"link"`
		}
		if err := d.call(ctx, "POST", "/v4/link/delayed", url.Values{"id": {strconv.FormatInt(id, 10)}}, key, &st); err != nil {
			return "", err
		}
		switch st.Status {
		case 2:
			return st.Link, nil
		case 3:
			return "", plugin.Errorf(plugin.ErrTemporary, "AllDebrid n'a pas pu préparer le lien")
		}
		if time.Now().After(deadline) {
			return "", &plugin.Error{Kind: plugin.ErrTemporary, Wait: time.Duration(st.TimeLeft) * time.Second, Msg: "AllDebrid prépare encore le lien"}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(d.DelayedPoll):
		}
	}
}

// AccountInfo vérifie la clé et renvoie l'état du compte.
func (d *Debrid) AccountInfo(ctx context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	var data struct {
		User struct {
			Username       string          `json:"username"`
			IsPremium      bool            `json:"isPremium"`
			IsTrial        bool            `json:"isTrial"`
			PremiumUntil   json.RawMessage `json:"premiumUntil"` // entier ou chaîne selon les versions
			FidelityPoints int64           `json:"fidelityPoints"`
		} `json:"user"`
	}
	if err := d.call(ctx, "GET", "/v4/user", nil, acc.APIKey, &data); err != nil {
		return plugin.AccountStatus{}, err
	}
	u := data.User
	st := plugin.AccountStatus{Premium: u.IsPremium, Username: u.Username}
	if ts, err := strconv.ParseInt(strings.Trim(string(u.PremiumUntil), `"`), 10, 64); err == nil && ts > 0 {
		st.ExpiresAt = time.Unix(ts, 0).UTC()
	}
	switch {
	case u.IsTrial:
		st.Detail = "Essai gratuit"
	case u.FidelityPoints > 0:
		st.Detail = fmt.Sprintf("%d points de fidélité", u.FidelityPoints)
	}
	return st, nil
}

func sizeOr(n int64) int64 {
	if n <= 0 {
		return -1
	}
	return n
}
