// Package pixeldrain is the Pixeldrain carrier.
//
// Official API (https://pixeldrain.com/api): file info, lists, download with range support.
// An account API key is sent as the password of HTTP basic authentication; it lifts the
// limits of free downloads (hotlinking, daily transfer, simultaneous connections).
package pixeldrain

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/opalehq/fret/internal/plugin"
)

const DefaultBaseURL = "https://pixeldrain.com"

var domains = []string{"pixeldrain.com", "pixeldra.in", "pixeldrain.net"}

var (
	fileRe = regexp.MustCompile(`^/(?:u|api/file)/([\w-]+)`)
	listRe = regexp.MustCompile(`^/(?:l|api/list)/([\w-]+)`)
)

// Hoster is the Pixeldrain carrier.
type Hoster struct {
	Base string // https://pixeldrain.com (site and API under /api)
	Web  *plugin.Web
}

// New creates the carrier.
func New(web *plugin.Web) *Hoster { return &Hoster{Base: DefaultBaseURL, Web: web} }

func (h *Hoster) Name() string      { return "pixeldrain" }
func (h *Hoster) Title() string     { return "Pixeldrain" }
func (h *Hoster) Domains() []string { return domains }
func (h *Hoster) FreeSlots() int    { return 2 } // free downloads are limited in simultaneous connections

func ours(u *url.URL) bool {
	for _, d := range domains {
		if plugin.MatchDomain(u.Hostname(), d) {
			return true
		}
	}
	return false
}

// Match recognises file pages (/u/ID), lists (/l/ID) and their API forms.
func (h *Hoster) Match(u *url.URL) bool {
	return ours(u) && (fileRe.MatchString(u.Path) || listRe.MatchString(u.Path))
}

// IsFolder recognises lists.
func (h *Hoster) IsFolder(u *url.URL) bool { return ours(u) && listRe.MatchString(u.Path) }

func fileID(link string) (string, error) {
	u, err := url.Parse(link)
	if err == nil {
		if m := fileRe.FindStringSubmatch(u.Path); m != nil {
			return m[1], nil
		}
	}
	return "", plugin.Errorf(plugin.ErrPermanent, "invalid Pixeldrain link")
}

type apiError struct {
	Success *bool  `json:"success"`
	Value   string `json:"value"`
	Message string `json:"message"`
}

type fileInfo struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Size                int64  `json:"size"`
	Availability        string `json:"availability"`
	AvailabilityMessage string `json:"availability_message"`
}

func header(acc *plugin.Account) http.Header {
	if acc == nil {
		return nil
	}
	return http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(":"+acc.APIKey))}}
}

// classify turns an API error value into a plugin error.
func classify(status int, e apiError) error {
	msg := "Pixeldrain: " + e.Message
	if e.Message == "" {
		msg = "Pixeldrain: " + e.Value
	}
	switch e.Value {
	case "not_found", "unavailable_for_legal_reasons":
		return plugin.Errorf(plugin.ErrOffline, "%s", msg)
	case "authentication_required", "authentication_failed", "invalid_api_key":
		return plugin.Errorf(plugin.ErrAuth, "%s", msg)
	case "max_concurrent_downloads", "server_overload_captcha_required":
		return plugin.WaitFor(5*time.Minute, "%s", msg)
	case "ip_download_limited_captcha_required", "transfer_limit_exceeded", "download_limit_exceeded":
		return plugin.WaitFor(time.Hour, "%s", msg)
	case "file_rate_limited_captcha_required", "virus_detected_captcha_required", "hotlink_detected":
		return plugin.Errorf(plugin.ErrPremium, "%s (a captcha or a premium account is needed)", msg)
	}
	if status == http.StatusNotFound {
		return plugin.Errorf(plugin.ErrOffline, "%s", msg)
	}
	return plugin.HTTPStatusError(status, "Pixeldrain")
}

func (h *Hoster) get(ctx context.Context, path string, acc *plugin.Account, out any) error {
	resp, err := h.Web.Do(ctx, plugin.Request{URL: h.Base + "/api" + path, Header: header(acc)})
	if err != nil {
		return err
	}
	if resp.Status >= 400 {
		var e apiError
		_ = resp.DecodeJSON(&e)
		return classify(resp.Status, e)
	}
	return resp.DecodeJSON(out)
}

func (h *Hoster) info(ctx context.Context, id string, acc *plugin.Account) (fileInfo, error) {
	var fi fileInfo
	err := h.get(ctx, "/file/"+url.PathEscape(id)+"/info", acc, &fi)
	return fi, err
}

// Check reads the file info.
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	id, err := fileID(link)
	if err != nil {
		return plugin.FileInfo{}, err
	}
	fi, err := h.info(ctx, id, nil)
	if plugin.KindOf(err) == plugin.ErrOffline {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if err != nil {
		return plugin.FileInfo{}, err
	}
	return plugin.FileInfo{Name: fi.Name, Size: fi.Size, Online: plugin.Online}, nil
}

// Resolve returns the API download link; the account key travels as basic authentication.
func (h *Hoster) Resolve(ctx context.Context, link, _ string, acc *plugin.Account) (plugin.Delivery, error) {
	id, err := fileID(link)
	if err != nil {
		return plugin.Delivery{}, err
	}
	fi, err := h.info(ctx, id, acc)
	if err != nil {
		return plugin.Delivery{}, err
	}
	if fi.Availability != "" && acc == nil {
		return plugin.Delivery{}, classify(http.StatusForbidden, apiError{Value: fi.Availability, Message: fi.AvailabilityMessage})
	}
	d := plugin.Delivery{
		URL: h.Base + "/api/file/" + url.PathEscape(id) + "?download", Filename: fi.Name, Size: fi.Size, Header: header(acc),
	}
	if acc == nil {
		d.MaxSegments = 1 // free downloads are limited in simultaneous connections
	}
	return d, nil
}

// List returns the files of a list.
func (h *Hoster) List(ctx context.Context, link, _ string, acc *plugin.Account) (plugin.Listing, error) {
	u, err := url.Parse(link)
	if err != nil {
		return plugin.Listing{}, plugin.Errorf(plugin.ErrPermanent, "invalid Pixeldrain link")
	}
	m := listRe.FindStringSubmatch(u.Path)
	if m == nil {
		return plugin.Listing{}, plugin.Errorf(plugin.ErrPermanent, "invalid Pixeldrain list")
	}
	var l struct {
		Title string     `json:"title"`
		Files []fileInfo `json:"files"`
	}
	if err := h.get(ctx, "/list/"+url.PathEscape(m[1]), acc, &l); err != nil {
		return plugin.Listing{}, err
	}
	out := plugin.Listing{Name: l.Title}
	for _, f := range l.Files {
		out.Files = append(out.Files, plugin.Entry{URL: h.Base + "/u/" + f.ID, Name: f.Name, Size: f.Size})
	}
	return out, nil
}

// AccountInfo reads the account's subscription.
func (h *Hoster) AccountInfo(ctx context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	var u struct {
		Username     string `json:"username"`
		Subscription struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"subscription"`
		Balance int64 `json:"balance_micro_eur"`
	}
	if err := h.get(ctx, "/user", &acc, &u); err != nil {
		return plugin.AccountStatus{}, err
	}
	sub := u.Subscription
	premium := sub.ID != "" && !strings.EqualFold(sub.ID, "free") && !strings.EqualFold(sub.Type, "free")
	if strings.EqualFold(sub.Type, "prepaid") && u.Balance <= 0 {
		premium = false // a prepaid plan without credit downloads as a free user
	}
	st := plugin.AccountStatus{Premium: premium, Username: u.Username}
	if sub.Name != "" {
		st.Detail = "Plan " + sub.Name
	}
	return st, nil
}

var (
	_ plugin.Hoster = (*Hoster)(nil)
	_ plugin.Folder = (*Hoster)(nil)
)
