// Package wetransfer is the WeTransfer carrier.
//
// A transfer link (wetransfer.com/downloads/ID/[RECIPIENT/]HASH, or its we.tl short form) is
// downloaded whole: WeTransfer's API (api/v4, as used by its site and by transferwee) gives
// the name and weight ("prepare-download"), then a direct link to the file, or to a zip archive
// when the transfer holds several files ("download", intent entire_transfer).
package wetransfer

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

const DefaultBaseURL = "https://wetransfer.com"

var domains = []string{"wetransfer.com", "we.tl"}

var (
	pathRe  = regexp.MustCompile(`^/downloads/([0-9a-f]{20,})/(?:([0-9a-f]{20,})/)?([0-9a-f]{6,})/?$`)
	shortRe = regexp.MustCompile(`^/[\w-]{6,}$`)
	csrfRe  = regexp.MustCompile(`name="csrf-token" content="([^"]+)"`)
)

// Hoster is the WeTransfer carrier.
type Hoster struct {
	Base string // https://wetransfer.com (site and API)
	Web  *plugin.Web
}

// New creates the carrier.
func New(web *plugin.Web) *Hoster { return &Hoster{Base: DefaultBaseURL, Web: web} }

func (h *Hoster) Name() string                    { return "wetransfer" }
func (h *Hoster) Title() string                   { return "WeTransfer" }
func (h *Hoster) Domains() []string               { return domains }
func (h *Hoster) FreeSlots() int                  { return 0 }
func (h *Hoster) Credentials() plugin.Credentials { return plugin.CredNone }

// Match recognises transfer links and we.tl short links.
func (h *Hoster) Match(u *url.URL) bool {
	switch {
	case plugin.MatchDomain(u.Hostname(), "wetransfer.com"):
		return pathRe.MatchString(u.Path)
	case strings.EqualFold(u.Hostname(), "we.tl"):
		return shortRe.MatchString(u.Path)
	}
	return false
}

type transfer struct {
	id, recipient, hash string
}

// session is a browser-like session: cookies, and the CSRF token of the site if it has one.
type session struct {
	client *http.Client
	header http.Header
}

func (h *Hoster) session(ctx context.Context) *session {
	jar, _ := cookiejar.New(nil)
	s := &session{
		client: &http.Client{Jar: jar, Timeout: 30 * time.Second},
		header: http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Accept": {"application/json"}},
	}
	if resp, err := h.Web.Do(ctx, plugin.Request{URL: h.Base + "/", Client: s.client}); err == nil {
		if m := csrfRe.FindSubmatch(resp.Body); m != nil {
			s.header.Set("X-CSRF-Token", string(m[1]))
		}
	}
	return s
}

// parse reads a transfer link; a short link is followed to its full form first.
func (h *Hoster) parse(ctx context.Context, s *session, link string) (transfer, error) {
	u, err := url.Parse(link)
	if err != nil {
		return transfer{}, plugin.Errorf(plugin.ErrPermanent, "invalid WeTransfer link")
	}
	if strings.EqualFold(u.Hostname(), "we.tl") {
		resp, err := h.Web.Do(ctx, plugin.Request{URL: link, Client: s.client})
		if err != nil {
			return transfer{}, err
		}
		if resp.Status == http.StatusNotFound {
			return transfer{}, plugin.Errorf(plugin.ErrOffline, "WeTransfer: this short link does not exist")
		}
		u = resp.URL
	}
	m := pathRe.FindStringSubmatch(u.Path)
	if m == nil {
		return transfer{}, plugin.Errorf(plugin.ErrOffline, "WeTransfer: the link does not lead to a transfer (expired?)")
	}
	return transfer{id: m[1], recipient: m[2], hash: m[3]}, nil
}

func (h *Hoster) call(ctx context.Context, s *session, t transfer, method string, body map[string]any, out any) error {
	body["security_hash"] = t.hash
	if t.recipient != "" {
		body["recipient_id"] = t.recipient
	}
	resp, err := h.Web.Do(ctx, plugin.Request{
		Method: http.MethodPost, URL: h.Base + "/api/v4/transfers/" + t.id + "/" + method,
		JSON: body, Header: s.header, Client: s.client,
	})
	if err != nil {
		return err
	}
	var e struct {
		Message string `json:"message"`
	}
	_ = resp.DecodeJSON(&e)
	switch {
	case resp.Status == http.StatusNotFound || strings.Contains(strings.ToLower(e.Message), "not found"):
		return plugin.Errorf(plugin.ErrOffline, "WeTransfer: transfer not found (expired or deleted)")
	case resp.Status >= 400 && e.Message != "":
		return plugin.Errorf(plugin.ErrTemporary, "WeTransfer: %s", e.Message)
	case resp.Status >= 400:
		return plugin.HTTPStatusError(resp.Status, "WeTransfer")
	}
	return resp.DecodeJSON(out)
}

type prepared struct {
	State    string `json:"state"`
	Name     string `json:"recommended_filename"`
	Size     int64  `json:"size"`
	Password bool   `json:"password_protected"`
}

func (h *Hoster) prepare(ctx context.Context, link string) (*session, transfer, prepared, error) {
	s := h.session(ctx)
	t, err := h.parse(ctx, s, link)
	if err != nil {
		return nil, t, prepared{}, err
	}
	var p prepared
	if err := h.call(ctx, s, t, "prepare-download", map[string]any{}, &p); err != nil {
		return nil, t, p, err
	}
	if p.State != "" && p.State != "downloadable" {
		return nil, t, p, plugin.Errorf(plugin.ErrOffline, "WeTransfer: transfer %s", p.State)
	}
	if p.Size <= 0 {
		p.Size = -1
	}
	return s, t, p, nil
}

// Check reads the transfer's name and weight.
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	_, _, p, err := h.prepare(ctx, link)
	if plugin.KindOf(err) == plugin.ErrOffline {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if err != nil {
		return plugin.FileInfo{}, err
	}
	return plugin.FileInfo{Name: p.Name, Size: p.Size, Online: plugin.Online}, nil
}

// Resolve returns the direct link of the whole transfer.
func (h *Hoster) Resolve(ctx context.Context, link, password string, _ *plugin.Account) (plugin.Delivery, error) {
	s, t, p, err := h.prepare(ctx, link)
	if err != nil {
		return plugin.Delivery{}, err
	}
	body := map[string]any{"intent": "entire_transfer"}
	if p.Password {
		if password == "" {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrPassword, "WeTransfer: this transfer is password protected")
		}
		body["password"] = password
	}
	var d struct {
		DirectLink string `json:"direct_link"`
	}
	if err := h.call(ctx, s, t, "download", body, &d); err != nil {
		return plugin.Delivery{}, err
	}
	if d.DirectLink == "" {
		if p.Password {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrPassword, "WeTransfer: password refused")
		}
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "WeTransfer did not return a link")
	}
	return plugin.Delivery{URL: d.DirectLink, Filename: p.Name, Size: p.Size}, nil
}

// AccountInfo: WeTransfer works without an account in Fret.
func (h *Hoster) AccountInfo(context.Context, plugin.Account) (plugin.AccountStatus, error) {
	return plugin.AccountStatus{}, plugin.Errorf(plugin.ErrUnsupported, "WeTransfer works without an account")
}

var _ plugin.Hoster = (*Hoster)(nil)
