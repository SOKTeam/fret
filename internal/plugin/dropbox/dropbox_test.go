package dropbox

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/plugin/plugintest"
)

func TestMatch(t *testing.T) {
	h := New(nil)
	for link, want := range map[string]bool{
		"https://www.dropbox.com/scl/fi/2rtchqnpmzy90uwa9wwny/data.csv?rlkey=abc&dl=0": true,
		"https://www.dropbox.com/s/abcdef123/film.mkv?dl=0":                            true,
		"https://www.dropbox.com/scl/fo/abcdef123/xyz?rlkey=abc":                       true,
		"https://www.dropbox.com/home":                                                 false,
		"https://example.com/s/abcdef123/film.mkv":                                     false,
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want {
			t.Errorf("%s: %v", link, !want)
		}
	}
}

func TestResolve(t *testing.T) {
	s := plugintest.New(t)
	s.Handle("GET /scl/fi/abc123/data set.csv", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("dl") != "1" || r.URL.Query().Get("rlkey") != "key" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/content/file", http.StatusFound)
	})
	s.Reply("GET /content/file", plugintest.Reply{Body: "a,b\n", Header: map[string]string{
		"Content-Type": "application/binary", "Content-Disposition": "attachment; filename=unspecified",
	}})
	s.Reply("GET /scl/fo/folder1/stuff", plugintest.Reply{Body: "PK", Header: map[string]string{"Content-Type": "application/zip"}})
	s.Reply("GET /scl/fi/dead12/x.zip", plugintest.Reply{Body: "<html>Error</html>", Header: map[string]string{"Content-Type": "text/html"}})
	s.Reply("GET /scl/fi/locked/x.zip", plugintest.Reply{Body: `<html><form action="/sm/password"></form></html>`, Header: map[string]string{"Content-Type": "text/html"}})
	h := New(plugin.NewWeb("test"))
	h.Site = s.URL
	ctx := context.Background()

	d, err := h.Resolve(ctx, "https://www.dropbox.com/scl/fi/abc123/data%20set.csv?rlkey=key&st=x&dl=0", "", nil)
	if err != nil || d.Filename != "data set.csv" || d.URL != s.URL+"/scl/fi/abc123/data%20set.csv?dl=1&rlkey=key&st=x" {
		t.Fatalf("file = %+v, %v", d, err)
	}
	d, err = h.Resolve(ctx, "https://www.dropbox.com/scl/fo/folder1/stuff?dl=0", "", nil)
	if err != nil || d.Filename != "stuff.zip" {
		t.Errorf("folder = %+v, %v", d, err)
	}
	if info, err := h.Check(ctx, "https://www.dropbox.com/scl/fi/dead12/x.zip?dl=0"); err != nil || info.Online != plugin.Offline {
		t.Errorf("dead = %+v, %v", info, err)
	}
	if _, err := h.Resolve(ctx, "https://www.dropbox.com/scl/fi/locked/x.zip", "", nil); plugin.KindOf(err) != plugin.ErrUnsupported {
		t.Errorf("password: %v", err)
	}
}
