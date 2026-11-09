// Package mediafire is the MediaFire carrier.
//
// File and folder information come from the public API (api/1.5, no session needed);
// the direct link is read on the file page (download button, or its base64 "scrambled"
// form), like pyLoad's MediafireCom plugin. Password-protected files post the password
// to the page. Captchas are not supported.
package mediafire

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/laidwin/fret/internal/plugin"
)

const DefaultBaseURL = "https://www.mediafire.com"

var domains = []string{"mediafire.com"}

var (
	fileRe   = regexp.MustCompile(`^/(?:file(?:_premium)?|view|download)/([a-zA-Z0-9]{8,})`)
	folderRe = regexp.MustCompile(`^/folder/([a-zA-Z0-9]{8,})`)
	keyRe    = regexp.MustCompile(`^[a-zA-Z0-9]{8,}$`)

	scrambledRe = regexp.MustCompile(`data-scrambled-url="([^"]+)"`)
	linkRe      = regexp.MustCompile(`(?:aria-label="Download file"|id="downloadButton")[^>]*?href="(https?://download[^"]+)"|href="(https?://download[^"]+)"[^>]*?(?:aria-label="Download file"|id="downloadButton")`)
	passwordRe  = regexp.MustCompile(`<form name="form_password"|name="downloadp"`)
	captchaRe   = regexp.MustCompile(`(?i)name="form_captcha"|g-recaptcha|solvemedia`)
	offlineRe   = regexp.MustCompile(`class="error_msg_title"|(?i)File Removed for Violation|Invalid or Deleted File`)
)

// Hoster is the MediaFire carrier.
type Hoster struct {
	Base string // https://www.mediafire.com (site and API under /api/1.5)
	Web  *plugin.Web
}

// New creates the carrier.
func New(web *plugin.Web) *Hoster { return &Hoster{Base: DefaultBaseURL, Web: web} }

func (h *Hoster) Name() string                    { return "mediafire" }
func (h *Hoster) Title() string                   { return "MediaFire" }
func (h *Hoster) Domains() []string               { return domains }
func (h *Hoster) FreeSlots() int                  { return 0 }
func (h *Hoster) Credentials() plugin.Credentials { return plugin.CredNone }

func ours(u *url.URL) bool { return plugin.MatchDomain(u.Hostname(), "mediafire.com") }

// fileKey reads /file/KEY[/name/file], /view/KEY, /download/KEY and the old /?KEY form.
func fileKey(u *url.URL) (string, bool) {
	if !ours(u) {
		return "", false
	}
	if m := fileRe.FindStringSubmatch(u.Path); m != nil {
		return m[1], true
	}
	if (u.Path == "" || u.Path == "/") && keyRe.MatchString(u.RawQuery) {
		return u.RawQuery, true
	}
	return "", false
}

func folderKey(u *url.URL) (string, bool) {
	if !ours(u) {
		return "", false
	}
	if m := folderRe.FindStringSubmatch(u.Path); m != nil {
		return m[1], true
	}
	return "", false
}

// Match recognises file and folder links.
func (h *Hoster) Match(u *url.URL) bool {
	_, f := fileKey(u)
	_, d := folderKey(u)
	return f || d
}

// IsFolder recognises folder links.
func (h *Hoster) IsFolder(u *url.URL) bool {
	_, ok := folderKey(u)
	return ok
}

func parse(link string, get func(*url.URL) (string, bool)) (string, error) {
	u, err := url.Parse(link)
	if err == nil {
		if k, ok := get(u); ok {
			return k, nil
		}
	}
	return "", plugin.Errorf(plugin.ErrPermanent, "invalid MediaFire link")
}

// api calls the public API and returns its "response" object.
func (h *Hoster) api(ctx context.Context, method string, q url.Values, out any) error {
	q.Set("response_format", "json")
	resp, err := h.Web.Do(ctx, plugin.Request{URL: h.Base + "/api/1.5/" + method + ".php?" + q.Encode()})
	if err != nil {
		return err
	}
	var env struct {
		Response struct {
			Result  string `json:"result"`
			Message string `json:"message"`
			Error   int    `json:"error"`
		} `json:"response"`
	}
	if err := resp.DecodeJSON(&env); err != nil {
		if resp.Status >= 400 {
			return plugin.HTTPStatusError(resp.Status, "MediaFire")
		}
		return err
	}
	if env.Response.Result != "Success" {
		switch env.Response.Error {
		case 110, 111, 112, 113, 114: // unknown or invalid key, removed file or folder
			return plugin.Errorf(plugin.ErrOffline, "MediaFire: %s", env.Response.Message)
		}
		return plugin.Errorf(plugin.ErrTemporary, "MediaFire: %s (error %d)", env.Response.Message, env.Response.Error)
	}
	return resp.DecodeJSON(out)
}

type fileInfo struct {
	QuickKey  string `json:"quickkey"`
	Filename  string `json:"filename"`
	Size      string `json:"size"`
	Password  string `json:"password_protected"`
	Privacy   string `json:"privacy"`
	DeleteDay string `json:"delete_date"`
}

func (f fileInfo) size() int64 {
	n, err := strconv.ParseInt(f.Size, 10, 64)
	if err != nil {
		return -1
	}
	return n
}

func (h *Hoster) info(ctx context.Context, key string) (fileInfo, error) {
	var out struct {
		Response struct {
			FileInfo fileInfo `json:"file_info"`
		} `json:"response"`
	}
	err := h.api(ctx, "file/get_info", url.Values{"quick_key": {key}}, &out)
	return out.Response.FileInfo, err
}

// Check reads the file information from the API.
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	key, err := parse(link, fileKey)
	if err != nil {
		return plugin.FileInfo{}, err
	}
	fi, err := h.info(ctx, key)
	if plugin.KindOf(err) == plugin.ErrOffline {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if err != nil {
		return plugin.FileInfo{}, err
	}
	return plugin.FileInfo{Name: fi.Filename, Size: fi.size(), Online: plugin.Online}, nil
}

// Resolve reads the direct link on the file page, posting the password when the file asks for one.
func (h *Hoster) Resolve(ctx context.Context, link, password string, _ *plugin.Account) (plugin.Delivery, error) {
	key, err := parse(link, fileKey)
	if err != nil {
		return plugin.Delivery{}, err
	}
	fi, err := h.info(ctx, key)
	if err != nil {
		return plugin.Delivery{}, err
	}
	page, err := h.page(ctx, h.Base+"/file/"+key, nil)
	if err != nil {
		return plugin.Delivery{}, err
	}
	if passwordRe.MatchString(page) {
		if password == "" {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrPassword, "MediaFire: this file is password protected")
		}
		if page, err = h.page(ctx, h.Base+"/file/"+key, url.Values{"downloadp": {password}}); err != nil {
			return plugin.Delivery{}, err
		}
		if passwordRe.MatchString(page) {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrPassword, "MediaFire: password refused")
		}
	}
	direct := directLink(page)
	if direct == "" {
		if captchaRe.MatchString(page) {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrUnsupported, "MediaFire asks for a captcha: not supported, try again later or use a forwarder")
		}
		if offlineRe.MatchString(page) {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrOffline, "MediaFire: the file is no longer available")
		}
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "MediaFire: download link not found (page changed?)")
	}
	return plugin.Delivery{URL: direct, Filename: fi.Filename, Size: fi.size()}, nil
}

func (h *Hoster) page(ctx context.Context, link string, form url.Values) (string, error) {
	resp, err := h.Web.Do(ctx, plugin.Request{URL: link, Form: form, Header: http.Header{"Accept-Language": {"en"}}})
	if err != nil {
		return "", err
	}
	if resp.Status == http.StatusNotFound {
		return "", plugin.Errorf(plugin.ErrOffline, "MediaFire: file not found")
	}
	if resp.Status >= 400 {
		return "", plugin.HTTPStatusError(resp.Status, "MediaFire")
	}
	return string(resp.Body), nil
}

// directLink reads the download button: its scrambled (base64) form first, then its plain href.
func directLink(page string) string {
	if m := scrambledRe.FindStringSubmatch(page); m != nil {
		if b, err := base64.StdEncoding.DecodeString(m[1]); err == nil && strings.HasPrefix(string(b), "http") {
			return string(b)
		}
	}
	if m := linkRe.FindStringSubmatch(page); m != nil {
		if m[1] != "" {
			return plugin.Text(m[1])
		}
		return plugin.Text(m[2])
	}
	return ""
}

// List returns the files of a folder and its subfolders as folder links.
func (h *Hoster) List(ctx context.Context, link, _ string, _ *plugin.Account) (plugin.Listing, error) {
	key, err := parse(link, folderKey)
	if err != nil {
		return plugin.Listing{}, err
	}
	var info struct {
		Response struct {
			FolderInfo struct {
				Name string `json:"name"`
			} `json:"folder_info"`
		} `json:"response"`
	}
	if err := h.api(ctx, "folder/get_info", url.Values{"folder_key": {key}}, &info); err != nil {
		return plugin.Listing{}, err
	}
	out := plugin.Listing{Name: info.Response.FolderInfo.Name}
	for _, kind := range []string{"files", "folders"} {
		for chunk := 1; chunk <= 100; chunk++ {
			var c struct {
				Response struct {
					Content struct {
						Files   []fileInfo `json:"files"`
						Folders []struct {
							FolderKey string `json:"folderkey"`
							Name      string `json:"name"`
						} `json:"folders"`
						More string `json:"more_chunks"`
					} `json:"folder_content"`
				} `json:"response"`
			}
			q := url.Values{"folder_key": {key}, "content_type": {kind}, "chunk": {strconv.Itoa(chunk)}}
			if err := h.api(ctx, "folder/get_content", q, &c); err != nil {
				return plugin.Listing{}, err
			}
			fc := c.Response.Content
			for _, f := range fc.Files {
				out.Files = append(out.Files, plugin.Entry{URL: h.Base + "/file/" + f.QuickKey, Name: f.Filename, Size: f.size()})
			}
			for _, d := range fc.Folders {
				out.Files = append(out.Files, plugin.Entry{URL: h.Base + "/folder/" + d.FolderKey, Name: d.Name, Size: -1, Folder: true})
			}
			if fc.More != "yes" {
				break
			}
		}
	}
	return out, nil
}

// AccountInfo: MediaFire works without an account in Fret.
func (h *Hoster) AccountInfo(context.Context, plugin.Account) (plugin.AccountStatus, error) {
	return plugin.AccountStatus{}, plugin.Errorf(plugin.ErrUnsupported, "MediaFire works without an account")
}

var (
	_ plugin.Hoster = (*Hoster)(nil)
	_ plugin.Folder = (*Hoster)(nil)
)
