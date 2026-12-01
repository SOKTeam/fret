// Package googledrive is the Google Drive carrier, for files and folders shared publicly
// ("anyone with the link").
//
// Files: the public download endpoint (drive.usercontent.google.com/download) answers either the
// file, or, for files too large to be scanned, a "Virus scan warning" page whose form gives the
// confirmed link, the same path as gdown. Folders: the public embedded view lists their entries
// (files and subfolders). Native Google documents (Docs, Sheets…) are not files and are skipped.
package googledrive

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/opalehq/fret/internal/plugin"
)

const (
	DefaultDownloadURL = "https://drive.usercontent.google.com/download"
	DefaultSiteURL     = "https://drive.google.com"
)

var domains = []string{"drive.google.com", "docs.google.com", "drive.usercontent.google.com"}

var (
	idRe       = regexp.MustCompile(`^[\w-]{10,}$`)
	filePathRe = regexp.MustCompile(`^/(?:a/[^/]+/)?file/(?:u/\d+/)?d/([\w-]{10,})`)
	folderRe   = regexp.MustCompile(`^/(?:drive/(?:u/\d+/)?(?:mobile/)?folders|embeddedfolderview)/?([\w-]{10,})?`)

	warningNameRe = regexp.MustCompile(`<span class="uc-name-size"><a [^>]*>([^<]+)</a>\s*\(([\d.,]+)\s*([KMGT]?B?)\)</span>`)
	quotaRe       = regexp.MustCompile(`(?i)Too many users have viewed or downloaded this file|quota (?:has been )?exceeded`)
	titleRe       = regexp.MustCompile(`<title>([^<]*)</title>`)
	entryRe       = regexp.MustCompile(`(?s)<div class="flip-entry" id="entry-([\w-]+)".*?<a href="([^"]+)".*?<div class="flip-entry-title">([^<]*)</div>`)
)

// Hoster is the Google Drive carrier.
type Hoster struct {
	Download string // https://drive.usercontent.google.com/download
	Site     string // https://drive.google.com
	Web      *plugin.Web
}

// New creates the carrier.
func New(web *plugin.Web) *Hoster {
	return &Hoster{Download: DefaultDownloadURL, Site: DefaultSiteURL, Web: web}
}

func (h *Hoster) Name() string                    { return "googledrive" }
func (h *Hoster) Title() string                   { return "Google Drive" }
func (h *Hoster) Domains() []string               { return domains }
func (h *Hoster) FreeSlots() int                  { return 0 }
func (h *Hoster) Credentials() plugin.Credentials { return plugin.CredNone }

func ours(u *url.URL) bool {
	for _, d := range domains {
		if strings.EqualFold(u.Hostname(), d) {
			return true
		}
	}
	return false
}

// fileID reads the file id of a link: /file/d/ID, /open?id=ID, /uc?id=ID, /download?id=ID.
func fileID(u *url.URL) (string, bool) {
	if !ours(u) {
		return "", false
	}
	if m := filePathRe.FindStringSubmatch(u.Path); m != nil {
		return m[1], true
	}
	switch strings.TrimSuffix(u.Path, "/") {
	case "/open", "/uc", "/download":
		if id := u.Query().Get("id"); idRe.MatchString(id) {
			return id, true
		}
	}
	return "", false
}

// folderID reads the folder id: /drive/folders/ID, /drive/u/0/folders/ID, /folderview?id=ID, /embeddedfolderview?id=ID.
func folderID(u *url.URL) (string, bool) {
	if !ours(u) {
		return "", false
	}
	if m := folderRe.FindStringSubmatch(u.Path); m != nil {
		if m[1] != "" {
			return m[1], true
		}
		if id := u.Query().Get("id"); idRe.MatchString(id) {
			return id, true
		}
		return "", false
	}
	if strings.TrimSuffix(u.Path, "/") == "/folderview" {
		if id := u.Query().Get("id"); idRe.MatchString(id) {
			return id, true
		}
	}
	return "", false
}

// Match recognises file and folder links.
func (h *Hoster) Match(u *url.URL) bool {
	_, file := fileID(u)
	_, folder := folderID(u)
	return file || folder
}

// IsFolder recognises folder links.
func (h *Hoster) IsFolder(u *url.URL) bool {
	_, ok := folderID(u)
	return ok
}

func parseID(link string, get func(*url.URL) (string, bool), what string) (string, error) {
	u, err := url.Parse(link)
	if err == nil {
		if id, ok := get(u); ok {
			return id, nil
		}
	}
	return "", plugin.Errorf(plugin.ErrPermanent, "invalid Google Drive %s link", what)
}

// probe asks the public download endpoint: either the file (link, name, size) or the warning page.
func (h *Hoster) probe(ctx context.Context, id string) (plugin.Delivery, error) {
	link := h.Download + "?" + url.Values{"id": {id}, "export": {"download"}}.Encode()
	resp, err := h.Web.Do(ctx, plugin.Request{URL: link, SkipFile: true, Header: http.Header{"Accept-Language": {"en"}}})
	if err != nil {
		return plugin.Delivery{}, err
	}
	switch {
	case resp.Status == http.StatusNotFound:
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrOffline, "Google Drive: file not found or no longer shared")
	case resp.Status == http.StatusTooManyRequests:
		return plugin.Delivery{}, plugin.WaitFor(time.Hour, "Google Drive: download quota exceeded for this file")
	case resp.Status >= 400:
		return plugin.Delivery{}, plugin.HTTPStatusError(resp.Status, "Google Drive")
	}
	if strings.Contains(resp.URL.Host, "accounts.google.com") || strings.Contains(resp.URL.Path, "ServiceLogin") {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrPremium, "Google Drive: this file is not shared publicly")
	}
	if plugin.IsFile(resp.Header) {
		size := int64(-1)
		if resp.Header.Get("Content-Length") != "" && resp.Header.Get("Content-Encoding") == "" {
			size = parseInt(resp.Header.Get("Content-Length"))
		}
		return plugin.Delivery{URL: link, Filename: plugin.DispositionName(resp.Header), Size: size}, nil
	}

	page := string(resp.Body)
	if quotaRe.MatchString(page) {
		return plugin.Delivery{}, plugin.WaitFor(time.Hour, "Google Drive: download quota exceeded for this file")
	}
	form, ok := plugin.FindForm(page, "download-form")
	if !ok {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "Google Drive: download form not found (page changed?)")
	}
	action, err := url.Parse(form.Action)
	if err != nil || action.Host == "" {
		action, _ = url.Parse(h.Download)
	}
	q := url.Values{}
	for k, v := range form.Inputs {
		q.Set(k, v)
	}
	action.RawQuery = q.Encode()
	d := plugin.Delivery{URL: action.String(), Size: -1}
	if m := warningNameRe.FindStringSubmatch(page); m != nil {
		d.Filename = plugin.Text(m[1])
		d.Size = plugin.ParseSize(m[2], m[3]) // rounded by the page: only a hint
	}
	return d, nil
}

func parseInt(s string) int64 {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

// Check asks the download endpoint without reading the file.
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	id, err := parseID(link, fileID, "file")
	if err != nil {
		return plugin.FileInfo{}, err
	}
	d, err := h.probe(ctx, id)
	if plugin.KindOf(err) == plugin.ErrOffline {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if err != nil {
		return plugin.FileInfo{}, err
	}
	return plugin.FileInfo{Name: d.Filename, Size: d.Size, Online: plugin.Online}, nil
}

// Resolve returns the download link, confirmed past the virus scan warning when needed.
func (h *Hoster) Resolve(ctx context.Context, link, _ string, _ *plugin.Account) (plugin.Delivery, error) {
	id, err := parseID(link, fileID, "file")
	if err != nil {
		return plugin.Delivery{}, err
	}
	d, err := h.probe(ctx, id)
	if err != nil {
		return plugin.Delivery{}, err
	}
	d.Size = -1 // the probe of the transfer gives the exact weight
	return d, nil
}

// List reads the public embedded view of a folder. Subfolders are listed as folder links:
// they are opened in turn.
func (h *Hoster) List(ctx context.Context, link, _ string, _ *plugin.Account) (plugin.Listing, error) {
	id, err := parseID(link, folderID, "folder")
	if err != nil {
		return plugin.Listing{}, err
	}
	resp, err := h.Web.Do(ctx, plugin.Request{
		URL:    h.Site + "/embeddedfolderview?" + url.Values{"id": {id}}.Encode(),
		Header: http.Header{"Accept-Language": {"en"}},
	})
	if err != nil {
		return plugin.Listing{}, err
	}
	switch {
	case resp.Status == http.StatusNotFound:
		return plugin.Listing{}, plugin.Errorf(plugin.ErrOffline, "Google Drive: folder not found or no longer shared")
	case resp.Status >= 400:
		return plugin.Listing{}, plugin.HTTPStatusError(resp.Status, "Google Drive")
	case strings.Contains(resp.URL.Host, "accounts.google.com"):
		return plugin.Listing{}, plugin.Errorf(plugin.ErrPremium, "Google Drive: this folder is not shared publicly")
	}
	page := string(resp.Body)
	out := plugin.Listing{}
	if m := titleRe.FindStringSubmatch(page); m != nil {
		out.Name = plugin.Text(m[1])
	}
	for _, m := range entryRe.FindAllStringSubmatch(page, -1) {
		u, err := url.Parse(plugin.Text(m[2]))
		if err != nil {
			continue
		}
		name := plugin.Text(m[3])
		switch {
		case h.IsFolder(u):
			out.Files = append(out.Files, plugin.Entry{URL: h.Site + "/drive/folders/" + m[1], Name: name, Size: -1, Folder: true})
		case h.Match(u):
			out.Files = append(out.Files, plugin.Entry{URL: h.Site + "/file/d/" + m[1] + "/view", Name: name, Size: -1})
		}
		// Anything else is a native Google document: not a file to download.
	}
	return out, nil
}

// AccountInfo: Google Drive works without an account in Fret.
func (h *Hoster) AccountInfo(context.Context, plugin.Account) (plugin.AccountStatus, error) {
	return plugin.AccountStatus{}, plugin.Errorf(plugin.ErrUnsupported, "Google Drive works without an account")
}

var (
	_ plugin.Hoster = (*Hoster)(nil)
	_ plugin.Folder = (*Hoster)(nil)
)
