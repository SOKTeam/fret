package alldebrid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

// fake imite l'API : chaque chemin renvoie le corps JSON associé.
func fake(t *testing.T, routes map[string]string) *Debrid {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v4/hosts/domains" && r.Header.Get("Authorization") != "Bearer cle" {
			_, _ = w.Write([]byte(`{"status":"error","error":{"code":"AUTH_BAD_APIKEY","message":"The auth apikey is invalid"}}`))
			return
		}
		body, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	d := New(plugin.NewWeb("test"))
	d.Base = srv.URL
	d.DelayedPoll = 10 * time.Millisecond
	return d
}

var acc = plugin.Account{APIKey: "cle"}

func TestUnlock(t *testing.T) {
	d := fake(t, map[string]string{
		"POST /v4/link/unlock": `{"status":"success","data":{"link":"https://cdn.example/x.mkv","filename":"x.mkv","filesize":1234,"id":"abc"}}`,
	})
	got, err := d.Unrestrict(context.Background(), "https://hoster.example/x", "", acc)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://cdn.example/x.mkv" || got.Filename != "x.mkv" || got.Size != 1234 || got.Via != "AllDebrid" {
		t.Errorf("Unrestrict = %+v", got)
	}
}

func TestUnlockDelayed(t *testing.T) {
	d := fake(t, map[string]string{
		"POST /v4/link/unlock":  `{"status":"success","data":{"filename":"y.zip","delayed":42}}`,
		"POST /v4/link/delayed": `{"status":"success","data":{"status":2,"time_left":0,"link":"https://cdn.example/y.zip"}}`,
	})
	got, err := d.Unrestrict(context.Background(), "https://hoster.example/y", "", acc)
	if err != nil || got.URL != "https://cdn.example/y.zip" {
		t.Fatalf("lien différé = %+v, %v", got, err)
	}
}

func TestUnlockStreams(t *testing.T) {
	d := fake(t, map[string]string{
		"POST /v4/link/unlock":    `{"status":"success","data":{"id":"g1","streams":[{"id":"480","filesize":10},{"id":"1080","filesize":90}]}}`,
		"POST /v4/link/streaming": `{"status":"success","data":{"link":"https://cdn.example/1080.mp4","filename":"v.mp4","filesize":90}}`,
	})
	got, err := d.Unrestrict(context.Background(), "https://video.example/v", "", acc)
	if err != nil || got.URL != "https://cdn.example/1080.mp4" || got.Size != 90 {
		t.Fatalf("qualités = %+v, %v", got, err)
	}
}

func TestErrors(t *testing.T) {
	cases := map[string]plugin.ErrorKind{
		"LINK_DOWN":               plugin.ErrOffline,
		"LINK_HOST_NOT_SUPPORTED": plugin.ErrUnsupported,
		"LINK_PASS_PROTECTED":     plugin.ErrPassword,
		"MUST_BE_PREMIUM":         plugin.ErrQuota,
		"LINK_HOST_UNAVAILABLE":   plugin.ErrTemporary,
		"AUTH_BLOCKED":            plugin.ErrAuth,
	}
	for code, want := range cases {
		d := fake(t, map[string]string{
			"POST /v4/link/unlock": `{"status":"error","error":{"code":"` + code + `","message":"m"}}`,
		})
		_, err := d.Unrestrict(context.Background(), "https://h.example/z", "", acc)
		if plugin.KindOf(err) != want {
			t.Errorf("%s : classe %d, attendu %d (%v)", code, plugin.KindOf(err), want, err)
		}
	}

	d := fake(t, nil)
	_, err := d.Unrestrict(context.Background(), "https://h.example/z", "", plugin.Account{APIKey: "mauvaise"})
	if plugin.KindOf(err) != plugin.ErrAuth {
		t.Errorf("mauvaise clé : %v", err)
	}
}

func TestAccountAndHosts(t *testing.T) {
	d := fake(t, map[string]string{
		"GET /v4/user":          `{"status":"success","data":{"user":{"username":"william","isPremium":true,"premiumUntil":"1893456000","fidelityPoints":12}}}`,
		"GET /v4/hosts/domains": `{"status":"success","data":{"hosts":["1fichier.com","uptobox.com"],"streams":[],"redirectors":[]}}`,
	})
	st, err := d.AccountInfo(context.Background(), acc)
	if err != nil || !st.Premium || st.Username != "william" || st.ExpiresAt.Year() != 2030 {
		t.Errorf("AccountInfo = %+v, %v", st, err)
	}
	hosts, err := d.Hosts(context.Background(), acc)
	if err != nil || len(hosts) != 2 {
		t.Errorf("Hosts = %v, %v", hosts, err)
	}
}
