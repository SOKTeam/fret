package rapidgator

import (
	"context"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/opalehq/fret/internal/plugin"
	"github.com/opalehq/fret/internal/plugin/plugintest"
)

func TestMatch(t *testing.T) {
	h := New(nil)
	for link, want := range map[string]bool{
		"https://rapidgator.net/file/0123456789abcdef0123456789abcdef/film.mkv.html": true,
		"https://rg.to/file/0123456789abcdef":                                        true,
		"https://www.rapidgator.net/file/abc123":                                     true,
		"https://rapidgator.net/folder/123/x.html":                                   false,
		"https://example.com/file/abc123":                                            false,
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want {
			t.Errorf("%s: %v", link, !want)
		}
	}
}

func fake(t *testing.T) (*Hoster, *atomic.Int64) {
	t.Helper()
	s := plugintest.New(t)
	var logins atomic.Int64
	session := "tok1"
	s.Handle("GET /api/v2/user/login", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("login") != "me@example.org" || r.URL.Query().Get("password") != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"response":null,"status":401,"details":"Error: Wrong e-mail or password."}`))
			return
		}
		n := logins.Add(1)
		if n > 1 {
			session = "tok2"
		}
		_, _ = w.Write([]byte(`{"response":{"token":"` + session + `","user":{"email":"me@example.org","is_premium":true,"premium_end_time":1893456000,"traffic":{"total":"1099511627776","left":"536870912000"}}},"status":200,"details":null}`))
	})
	s.Handle("GET /api/v2/file/info", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Query().Get("token") != session:
			_, _ = w.Write([]byte(`{"response":null,"status":401,"details":"Session doesn't exist"}`))
		case r.URL.Query().Get("file_id") != "abc123":
			_, _ = w.Write([]byte(`{"response":null,"status":404,"details":"Error: File not found"}`))
		default:
			_, _ = w.Write([]byte(`{"response":{"file":{"file_id":"abc123","name":"film.mkv","size":"1048576"}},"status":200,"details":null}`))
		}
	})
	s.Reply("GET /api/v2/file/download", plugintest.Reply{Body: `{"response":{"download_url":"https://pr1.rapidgator.net/dl/abc"},"status":200,"details":null}`})
	s.Reply("GET /file/abc123", plugintest.Reply{Body: `<title>Download file film.mkv</title><div>File size: <strong>1.00 MB</strong></div>`})
	s.Reply("GET /file/gone", plugintest.Reply{Status: 404, Body: `<h3>404 File not found</h3>`})
	h := New(plugin.NewWeb("test"))
	h.Base = s.URL
	return h, &logins
}

func TestResolve(t *testing.T) {
	h, logins := fake(t)
	ctx := context.Background()
	acc := &plugin.Account{Login: "me@example.org", APIKey: "pw"}

	if _, err := h.Resolve(ctx, "https://rapidgator.net/file/abc123", "", nil); plugin.KindOf(err) != plugin.ErrPremium {
		t.Errorf("free: %v", err)
	}
	d, err := h.Resolve(ctx, "https://rapidgator.net/file/abc123/film.mkv.html", "", acc)
	if err != nil || d.URL != "https://pr1.rapidgator.net/dl/abc" || d.Filename != "film.mkv" || d.Size != 1<<20 {
		t.Fatalf("premium = %+v, %v", d, err)
	}
	// Session forgotten by Rapidgator: one new login, then the call goes through.
	h.tokens[acc.Login] = "stale"
	if _, err := h.Resolve(ctx, "https://rapidgator.net/file/abc123", "", acc); err != nil || logins.Load() != 2 {
		t.Errorf("relogin: %v, %d logins", err, logins.Load())
	}
	if _, err := h.Resolve(ctx, "https://rapidgator.net/file/zzz999", "", acc); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("dead: %v", err)
	}
	if _, err := h.AccountInfo(ctx, plugin.Account{Login: "me@example.org", APIKey: "bad"}); plugin.KindOf(err) != plugin.ErrAuth {
		t.Errorf("wrong password: %v", err)
	}
	st, err := h.AccountInfo(ctx, *acc)
	if err != nil || !st.Premium || st.Username != "me@example.org" || st.ExpiresAt.Unix() != 1893456000 || st.Detail != "Traffic left: 500.0 GB" {
		t.Errorf("account = %+v, %v", st, err)
	}
	info, err := h.Check(ctx, "https://rapidgator.net/file/abc123")
	if err != nil || info.Name != "film.mkv" || info.Size != 1<<20 || info.Online != plugin.Online {
		t.Errorf("check = %+v, %v", info, err)
	}
	if info, _ := h.Check(ctx, "https://rapidgator.net/file/gone"); info.Online != plugin.Offline {
		t.Errorf("check dead = %+v", info)
	}
}
