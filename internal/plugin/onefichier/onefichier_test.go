package onefichier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

func TestMatch(t *testing.T) {
	h := New(nil)
	ok := []string{
		"https://1fichier.com/?abcd1234",
		"https://1fichier.com/?abcd1234&af=999",
		"https://www.1fichier.com/?abcd1234",
		"https://abcd1234.1fichier.com",
		"https://alterupload.com/?abcd1234",
		"https://abcd1234.dl4free.com/",
	}
	for _, l := range ok {
		u, _ := url.Parse(l)
		if !h.Match(u) {
			t.Errorf("%s non reconnu", l)
		}
	}
	for _, l := range []string{"https://1fichier.com/", "https://1fichier.com/console/", "https://exemple.fr/?abcd1234", "https://faux1fichier.com/?abcd"} {
		u, _ := url.Parse(l)
		if h.Match(u) {
			t.Errorf("%s reconnu à tort", l)
		}
	}
	c, id, _ := h.canonical("https://abcd1234.1fichier.com/")
	if c != "https://1fichier.com/?abcd1234" || id != "abcd1234" {
		t.Errorf("canonical = %s, %s", c, id)
	}
}

const freePage = `<html><body>
<table><tr><td class="normal"><span style="font-weight:bold">serie &amp; doc.mkv</span></td>
<td class="normal"><span style="font-size:0.9em">1.5 GB</span></td></tr></table>
<form action="https://1fichier.com/?abcd1234&amp;lg=en" method="post">
<input type="hidden" name="adz" value="1.2.3" />
<input type="checkbox" name="dl_no_ssl" />
<input type="submit" name="save" value="Download" />
</form></body></html>`

// fakeSite imite la page gratuite : GET → page, POST → lien direct (si le formulaire est complet).
func fakeSite(t *testing.T, get string) *Hoster {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			if r.PostForm.Get("adz") != "1.2.3" || r.PostForm.Get("dl_no_ssl") != "on" || r.PostForm.Has("save") {
				http.Error(w, "formulaire incomplet", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`<a href="https://a-7.1fichier.com/p123456" style="x">Start your download</a>`))
			return
		}
		if c, err := r.Cookie("LG"); err != nil || c.Value != "en" {
			http.Error(w, "page en français", http.StatusTeapot)
			return
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(get, "https://1fichier.com/", "http://"+r.Host+"/")))
	}))
	t.Cleanup(srv.Close)
	h := New(plugin.NewWeb("test"))
	h.Site = srv.URL
	return h
}

func TestResolveFree(t *testing.T) {
	h := fakeSite(t, freePage)
	got, err := h.Resolve(context.Background(), "https://1fichier.com/?abcd1234", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://a-7.1fichier.com/p123456" || got.MaxSegments != 1 {
		t.Errorf("Resolve = %+v", got)
	}

	info, err := h.Check(context.Background(), "https://abcd1234.1fichier.com")
	if err != nil || info.Online != plugin.Online || info.Name != "serie & doc.mkv" || info.Size != int64(1.5*(1<<30)) {
		t.Errorf("Check = %+v, %v", info, err)
	}
}

func TestFreePageErrors(t *testing.T) {
	cases := map[string]plugin.ErrorKind{
		`<div>File not found !<br></div>`:                                          plugin.ErrOffline,
		`<span>You must wait 12 minutes to download another file</span>`:           plugin.ErrWait,
		`Without subscription, you can only download one file at a time`:           plugin.ErrWait,
		`<p>Download is not possible to unregistered users</p>`:                    plugin.ErrPremium,
		`<p>Our services are in maintenance</p>`:                                   plugin.ErrTemporary,
		`<form action="https://1fichier.com/?abcd1234"><input name="pass"></form>`: plugin.ErrPassword,
	}
	for page, want := range cases {
		h := fakeSite(t, page)
		_, err := h.Resolve(context.Background(), "https://1fichier.com/?abcd1234", "", nil)
		if plugin.KindOf(err) != want {
			t.Errorf("%q : classe %d, attendu %d (%v)", page[:30], plugin.KindOf(err), want, err)
		}
	}
	h := fakeSite(t, `<span>You must wait 12 minutes</span>`)
	_, err := h.Resolve(context.Background(), "https://1fichier.com/?abcd1234", "", nil)
	if plugin.WaitOf(err) != 12*time.Minute {
		t.Errorf("attente = %s", plugin.WaitOf(err))
	}
	info, err := fakeSite(t, `File not found !<`).Check(context.Background(), "https://1fichier.com/?abcd1234")
	if err != nil || info.Online != plugin.Offline {
		t.Errorf("Check lien mort = %+v, %v", info, err)
	}
}

func TestPremiumAPI(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cle" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"status":"KO","message":"Not authenticated #247"}`))
			return
		}
		switch r.URL.Path {
		case "/download/get_token.cgi":
			_ = json.NewDecoder(r.Body).Decode(&got)
			if strings.Contains(got["url"].(string), "mort") {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"status":"KO","message":"Resource not found #469"}`))
				return
			}
			_, _ = w.Write([]byte(`{"url":"https://a-1.1fichier.com/c123","status":"OK"}`))
		case "/user/info.cgi":
			_, _ = w.Write([]byte(`{"email":"w@exemple.fr","offer":"Premium"}`))
		}
	}))
	defer srv.Close()
	h := New(plugin.NewWeb("test"))
	h.API = srv.URL

	acc := &plugin.Account{APIKey: "cle"}
	d, err := h.Resolve(context.Background(), "https://abcd1234.1fichier.com", "secret", acc)
	if err != nil || d.URL != "https://a-1.1fichier.com/c123" {
		t.Fatalf("Resolve premium = %+v, %v", d, err)
	}
	if got["url"] != "https://1fichier.com/?abcd1234" || got["pass"] != "secret" {
		t.Errorf("requête envoyée = %v", got)
	}

	if _, err := h.Resolve(context.Background(), "https://1fichier.com/?mort1234", "", acc); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("lien mort premium : %v", err)
	}
	if _, err := h.AccountInfo(context.Background(), plugin.Account{APIKey: "faux"}); plugin.KindOf(err) != plugin.ErrAuth {
		t.Errorf("mauvaise clé : %v", err)
	}
	st, err := h.AccountInfo(context.Background(), *acc)
	if err != nil || !st.Premium || st.Username != "w@exemple.fr" {
		t.Errorf("AccountInfo = %+v, %v", st, err)
	}
}
