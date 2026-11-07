package realdebrid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/laidwin/fret/internal/plugin"
)

type route struct {
	status int
	body   string
}

func fake(t *testing.T, routes map[string]route) *Debrid {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hosts/domains" && r.Header.Get("Authorization") != "Bearer jeton" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"bad_token","error_code":8}`))
			return
		}
		rt, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil || r.PostForm.Get("link") == "" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"missing parameter","error_code":1}`))
				return
			}
		}
		if rt.status != 0 {
			w.WriteHeader(rt.status)
		}
		_, _ = w.Write([]byte(rt.body))
	}))
	t.Cleanup(srv.Close)
	d := New(plugin.NewWeb("test"))
	d.Base = srv.URL
	return d
}

var acc = plugin.Account{APIKey: "jeton"}

func TestUnrestrict(t *testing.T) {
	d := fake(t, map[string]route{
		"POST /unrestrict/link": {body: `{"id":"X","filename":"film.mkv","filesize":2048,"download":"https://dl.real-debrid.example/d/X/film.mkv","chunks":16,"host":"1fichier.com"}`},
	})
	got, err := d.Unrestrict(context.Background(), "https://1fichier.com/?abcd", "", acc)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL == "" || got.Filename != "film.mkv" || got.Size != 2048 || got.MaxSegments != 16 || got.Via != "Real-Debrid" {
		t.Errorf("Unrestrict = %+v", got)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		status int
		code   string
		want   plugin.ErrorKind
	}{
		{503, "24", plugin.ErrOffline},
		{403, "16", plugin.ErrUnsupported},
		{403, "23", plugin.ErrQuota},
		{503, "19", plugin.ErrTemporary},
		{403, "14", plugin.ErrAuth},
	}
	for _, c := range cases {
		d := fake(t, map[string]route{
			"POST /unrestrict/link": {status: c.status, body: `{"error":"x","error_code":` + c.code + `}`},
		})
		_, err := d.Unrestrict(context.Background(), "https://h.example/a", "", acc)
		if plugin.KindOf(err) != c.want {
			t.Errorf("code %s : classe %d, attendu %d (%v)", c.code, plugin.KindOf(err), c.want, err)
		}
	}

	_, err := fake(t, nil).Unrestrict(context.Background(), "https://h.example/a", "", plugin.Account{APIKey: "faux"})
	if plugin.KindOf(err) != plugin.ErrAuth {
		t.Errorf("mauvais jeton : %v", err)
	}
}

func TestAccountAndHosts(t *testing.T) {
	d := fake(t, map[string]route{
		"GET /user":          {body: `{"id":1,"username":"william","type":"premium","points":50,"premium":666,"expiration":"2032-06-06T04:42:42.000Z"}`},
		"GET /hosts/domains": {body: `["1fichier.com","rapidgator.net"]`},
	})
	st, err := d.AccountInfo(context.Background(), acc)
	if err != nil || !st.Premium || st.ExpiresAt.Year() != 2032 {
		t.Errorf("AccountInfo = %+v, %v", st, err)
	}
	hosts, err := d.Hosts(context.Background(), acc)
	if err != nil || len(hosts) != 2 {
		t.Errorf("Hosts = %v, %v", hosts, err)
	}
}
