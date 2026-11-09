// Package dropbox is the Dropbox carrier, for shared links.
//
// A shared link downloads with dl=1 (the other parameters, such as rlkey, are kept): a file
// arrives as is, a shared folder as a zip archive built by Dropbox. A dead link answers a web page.
// Password-protected links are not supported.
package dropbox

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

var domains = []string{"dropbox.com", "db.tt"}

var (
	pathRe     = regexp.MustCompile(`^/(?:s|sh|scl/fi|scl/fo)/[\w-]+`)
	passwordRe = regexp.MustCompile(`(?i)password[-_ ]?protected|sm/password|"password_required"`)
)

// Hoster is the Dropbox carrier.
type Hoster struct {
	Web  *plugin.Web
	Site string // tests: replaces the scheme and host of links ("" keeps them)
}

// New creates the carrier.
func New(web *plugin.Web) *Hoster { return &Hoster{Web: web} }

func (h *Hoster) Name() string                    { return "dropbox" }
func (h *Hoster) Title() string                   { return "Dropbox" }
func (h *Hoster) Domains() []string               { return domains }
func (h *Hoster) FreeSlots() int                  { return 0 }
func (h *Hoster) Credentials() plugin.Credentials { return plugin.CredNone }

// Match recognises shared links: /s/…, /sh/… (old folders), /scl/fi/… and /scl/fo/….
func (h *Hoster) Match(u *url.URL) bool {
	return plugin.MatchDomain(u.Hostname(), "dropbox.com") && pathRe.MatchString(u.Path)
}

// download returns the dl=1 form of a shared link.
func (h *Hoster) download(link string) (*url.URL, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, plugin.Errorf(plugin.ErrPermanent, "invalid Dropbox link")
	}
	if h.Site != "" {
		site, _ := url.Parse(h.Site)
		u.Scheme, u.Host = site.Scheme, site.Host
	}
	q := u.Query()
	q.Del("dl")
	q.Del("raw")
	q.Set("dl", "1")
	u.RawQuery = q.Encode()
	u.Fragment = ""
	return u, nil
}

// name is the last path segment of the shared link; a folder arrives as its zip.
func name(u *url.URL) string {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	n := ""
	if len(parts) >= 3 && parts[0] == "s" || len(parts) >= 4 && parts[0] == "scl" || len(parts) >= 3 && parts[0] == "sh" {
		n = path.Base(u.Path)
	}
	if n != "" && (strings.HasPrefix(u.Path, "/scl/fo/") || strings.HasPrefix(u.Path, "/sh/")) {
		n += ".zip"
	}
	return n
}

func (h *Hoster) fetch(ctx context.Context, link string) (plugin.Delivery, error) {
	u, err := h.download(link)
	if err != nil {
		return plugin.Delivery{}, err
	}
	resp, err := h.Web.Do(ctx, plugin.Request{URL: u.String(), SkipFile: true, Header: http.Header{"Accept-Language": {"en"}}})
	if err != nil {
		return plugin.Delivery{}, err
	}
	switch {
	case resp.Status == http.StatusNotFound || resp.Status == http.StatusGone:
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrOffline, "Dropbox: the shared link no longer exists")
	case resp.Status == http.StatusTooManyRequests:
		return plugin.Delivery{}, plugin.WaitFor(15*time.Minute, "Dropbox: this link is temporarily disabled (too much traffic)")
	case resp.Status >= 400:
		return plugin.Delivery{}, plugin.HTTPStatusError(resp.Status, "Dropbox")
	}
	if !plugin.IsFile(resp.Header) {
		if passwordRe.Match(resp.Body) {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrUnsupported, "Dropbox: password-protected links are not supported")
		}
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrOffline, "Dropbox: the shared link no longer exists or is not public")
	}
	n := name(u)
	if dn := plugin.DispositionName(resp.Header); n == "" && dn != "unspecified" {
		n = dn
	}
	return plugin.Delivery{URL: u.String(), Filename: n, Size: -1}, nil
}

// Check asks for the download without reading it.
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	d, err := h.fetch(ctx, link)
	if plugin.KindOf(err) == plugin.ErrOffline {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if err != nil {
		return plugin.FileInfo{}, err
	}
	return plugin.FileInfo{Name: d.Filename, Size: -1, Online: plugin.Online}, nil
}

// Resolve returns the dl=1 link once Dropbox has confirmed it serves a file.
func (h *Hoster) Resolve(ctx context.Context, link, _ string, _ *plugin.Account) (plugin.Delivery, error) {
	return h.fetch(ctx, link)
}

// AccountInfo: Dropbox works without an account in Fret.
func (h *Hoster) AccountInfo(context.Context, plugin.Account) (plugin.AccountStatus, error) {
	return plugin.AccountStatus{}, plugin.Errorf(plugin.ErrUnsupported, "Dropbox works without an account")
}

var _ plugin.Hoster = (*Hoster)(nil)
