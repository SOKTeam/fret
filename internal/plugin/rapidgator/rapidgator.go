// Package rapidgator is the Rapidgator carrier, with a premium account.
//
// API v2 (https://rapidgator.net/api/v2): login with the account's user name and password
// gives a session token, kept in memory and renewed when Rapidgator forgets it. Free downloads
// require a captcha: they are not supported, the file then waits for an account or a forwarder.
package rapidgator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/sokteam/fret/internal/plugin"
)

const DefaultBaseURL = "https://rapidgator.net"

var domains = []string{"rapidgator.net", "rapidgator.asia", "rg.to"}

var (
	pathRe  = regexp.MustCompile(`^/file/([\w]+)`)
	titleRe = regexp.MustCompile(`<title>Download file ([^<]+)</title>`)
	sizeRe  = regexp.MustCompile(`File size:\s*<strong>([\d.,]+)\s*([KMGT]?B)</strong>`)
	deadRe  = regexp.MustCompile(`>\s*(?:404 File not found|Error 404|File not found)`)
)

// Hoster is the Rapidgator carrier.
type Hoster struct {
	Base string // https://rapidgator.net
	Web  *plugin.Web

	mu     sync.Mutex
	tokens map[string]string // login → session token
}

// New creates the carrier.
func New(web *plugin.Web) *Hoster {
	return &Hoster{Base: DefaultBaseURL, Web: web, tokens: map[string]string{}}
}

func (h *Hoster) Name() string                    { return "rapidgator" }
func (h *Hoster) Title() string                   { return "Rapidgator" }
func (h *Hoster) Domains() []string               { return domains }
func (h *Hoster) FreeSlots() int                  { return 1 }
func (h *Hoster) Credentials() plugin.Credentials { return plugin.CredLoginPassword }

// Match recognises /file/ID links on Rapidgator's domains.
func (h *Hoster) Match(u *url.URL) bool {
	_, ok := fileID(u)
	return ok
}

func fileID(u *url.URL) (string, bool) {
	ok := false
	for _, d := range domains {
		ok = ok || plugin.MatchDomain(u.Hostname(), d)
	}
	if !ok {
		return "", false
	}
	m := pathRe.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func parse(link string) (string, error) {
	u, err := url.Parse(link)
	if err == nil {
		if id, ok := fileID(u); ok {
			return id, nil
		}
	}
	return "", plugin.Errorf(plugin.ErrPermanent, "invalid Rapidgator link")
}

// envelope is the API's answer: {"response": …, "status": 200, "details": "…"}.
type envelope struct {
	Response json.RawMessage `json:"response"`
	Status   int             `json:"status"`
	Details  string          `json:"details"`
}

var errSession = plugin.Errorf(plugin.ErrAuth, "Rapidgator: session expired")

// api calls a method; the HTTP and API statuses are classified.
func (h *Hoster) api(ctx context.Context, method string, q url.Values, out any) error {
	resp, err := h.Web.Do(ctx, plugin.Request{URL: h.Base + "/api/v2/" + method + "?" + q.Encode()})
	if err != nil {
		return err
	}
	var e envelope
	if err := resp.DecodeJSON(&e); err != nil {
		if resp.Status >= 400 {
			return plugin.HTTPStatusError(resp.Status, "Rapidgator")
		}
		return err
	}
	status := e.Status
	if status == 0 {
		status = resp.Status
	}
	low := strings.ToLower(e.Details)
	switch {
	case status == http.StatusOK:
		return json.Unmarshal(e.Response, out)
	case status == http.StatusUnauthorized && method != "user/login",
		strings.Contains(low, "session") && (strings.Contains(low, "exist") || strings.Contains(low, "expired")):
		return errSession
	case status == http.StatusNotFound || strings.Contains(low, "not found"):
		return plugin.Errorf(plugin.ErrOffline, "Rapidgator: file not found")
	case status == http.StatusUnauthorized || strings.Contains(low, "password") || strings.Contains(low, "login"):
		return plugin.Errorf(plugin.ErrAuth, "Rapidgator refuses the login: %s", e.Details)
	case strings.Contains(low, "traffic") || strings.Contains(low, "limit") || strings.Contains(low, "exceeded"):
		return plugin.Errorf(plugin.ErrQuota, "Rapidgator: %s", e.Details)
	case status == http.StatusLocked || status == http.StatusTooManyRequests:
		return &plugin.Error{Kind: plugin.ErrTemporary, Wait: time.Minute, Msg: "Rapidgator asks to slow down: " + e.Details}
	}
	return plugin.Errorf(plugin.ErrTemporary, "Rapidgator: %s (status %d)", e.Details, status)
}

type user struct {
	Email     string `json:"email"`
	IsPremium bool   `json:"is_premium"`
	PremEnd   int64  `json:"premium_end_time"`
	Traffic   struct {
		Total json.Number `json:"total"`
		Left  json.Number `json:"left"`
	} `json:"traffic"`
}

// login opens a session (or reuses the known one).
func (h *Hoster) login(ctx context.Context, acc plugin.Account, fresh bool) (string, *user, error) {
	h.mu.Lock()
	tok := h.tokens[acc.Login]
	h.mu.Unlock()
	if tok != "" && !fresh {
		return tok, nil, nil
	}
	var r struct {
		Token string `json:"token"`
		User  user   `json:"user"`
	}
	if err := h.api(ctx, "user/login", url.Values{"login": {acc.Login}, "password": {acc.APIKey}}, &r); err != nil {
		return "", nil, err
	}
	if r.Token == "" {
		return "", nil, plugin.Errorf(plugin.ErrAuth, "Rapidgator did not open a session")
	}
	h.mu.Lock()
	h.tokens[acc.Login] = r.Token
	h.mu.Unlock()
	return r.Token, &r.User, nil
}

// withSession calls fn with a token, logging in again once if the session was forgotten.
func (h *Hoster) withSession(ctx context.Context, acc plugin.Account, fn func(token string) error) error {
	tok, _, err := h.login(ctx, acc, false)
	if err != nil {
		return err
	}
	if err = fn(tok); err != errSession { //nolint:errorlint // sentinel returned as is by api
		return err
	}
	if tok, _, err = h.login(ctx, acc, true); err != nil {
		return err
	}
	return fn(tok)
}

// Check reads the file page (no account needed).
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	id, err := parse(link)
	if err != nil {
		return plugin.FileInfo{}, err
	}
	resp, err := h.Web.Do(ctx, plugin.Request{URL: h.Base + "/file/" + id, Header: http.Header{"Cookie": {"lang=en"}}})
	if err != nil {
		return plugin.FileInfo{}, err
	}
	page := string(resp.Body)
	if resp.Status == http.StatusNotFound || deadRe.MatchString(page) {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if resp.Status >= 400 {
		return plugin.FileInfo{}, plugin.HTTPStatusError(resp.Status, "Rapidgator")
	}
	info := plugin.FileInfo{Size: -1, Online: plugin.Unknown}
	if m := titleRe.FindStringSubmatch(page); m != nil {
		info.Name, info.Online = plugin.Text(m[1]), plugin.Online
	}
	if m := sizeRe.FindStringSubmatch(page); m != nil {
		info.Size = plugin.ParseSize(m[1], m[2])
	}
	return info, nil
}

// Resolve asks the API for the download link of a premium account.
func (h *Hoster) Resolve(ctx context.Context, link, _ string, acc *plugin.Account) (plugin.Delivery, error) {
	id, err := parse(link)
	if err != nil {
		return plugin.Delivery{}, err
	}
	if acc == nil {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrPremium, "Rapidgator: free downloads require a captcha, not supported")
	}
	var d plugin.Delivery
	err = h.withSession(ctx, *acc, func(tok string) error {
		var info struct {
			File struct {
				Name string      `json:"name"`
				Size json.Number `json:"size"`
			} `json:"file"`
		}
		if err := h.api(ctx, "file/info", url.Values{"file_id": {id}, "token": {tok}}, &info); err != nil {
			return err
		}
		var dl struct {
			URL string `json:"download_url"`
		}
		if err := h.api(ctx, "file/download", url.Values{"file_id": {id}, "token": {tok}}, &dl); err != nil {
			return err
		}
		if dl.URL == "" {
			return plugin.Errorf(plugin.ErrTemporary, "Rapidgator did not return a link")
		}
		size, err := info.File.Size.Int64()
		if err != nil {
			size = -1
		}
		d = plugin.Delivery{URL: dl.URL, Filename: info.File.Name, Size: size}
		return nil
	})
	return d, err
}

// AccountInfo logs in and reads the subscription.
func (h *Hoster) AccountInfo(ctx context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	_, u, err := h.login(ctx, acc, true)
	if err != nil {
		return plugin.AccountStatus{}, err
	}
	st := plugin.AccountStatus{Premium: u.IsPremium, Username: u.Email}
	if u.PremEnd > 0 {
		st.ExpiresAt = time.Unix(u.PremEnd, 0)
	}
	if left, err := u.Traffic.Left.Int64(); err == nil && u.Traffic.Left != "" {
		st.Detail = fmt.Sprintf("Traffic left: %.1f GB", float64(left)/(1<<30))
	}
	return st, nil
}

var _ plugin.Hoster = (*Hoster)(nil)
