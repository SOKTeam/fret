package wetransfer

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/plugin/plugintest"
)

const id = "0123456789abcdef0123456789abcdef01234567"

func TestMatch(t *testing.T) {
	h := New(nil)
	for link, want := range map[string]bool{
		"https://wetransfer.com/downloads/" + id + "/abcdef":                   true,
		"https://wetransfer.com/downloads/" + id + "/" + id[:30] + "/abcdef12": true,
		"https://we.tl/t-AbCdEf1234":                                           true,
		"https://wetransfer.com/":                                              false,
		"https://wetransfer.com/downloads/xyz/abcdef":                          false,
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want {
			t.Errorf("%s: %v", link, !want)
		}
	}
}

func TestResolve(t *testing.T) {
	s := plugintest.New(t)
	s.Reply("GET /", plugintest.Reply{Body: `<meta name="csrf-token" content="tok123">`, Header: map[string]string{"Set-Cookie": "session=s1; Path=/"}})
	decode := func(r *http.Request) map[string]any {
		var m map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &m)
		return m
	}
	s.Handle("POST /api/v4/transfers/"+id+"/prepare-download", func(w http.ResponseWriter, r *http.Request) {
		if decode(r)["security_hash"] != "abcdef" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Transfer not found"}`))
			return
		}
		_, _ = w.Write([]byte(`{"state":"downloadable","recommended_filename":"WeTransfer_2026.zip","size":4096,"password_protected":false}`))
	})
	s.Handle("POST /api/v4/transfers/"+id+"/download", func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("session")
		if b := decode(r); b["intent"] != "entire_transfer" || r.Header.Get("X-CSRF-Token") != "tok123" || c == nil {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Forbidden"}`))
			return
		}
		_, _ = w.Write([]byte(`{"direct_link":"https://download.wetransfer.com/eu2/abc/WeTransfer_2026.zip?token=x"}`))
	})
	h := New(plugin.NewWeb("test"))
	h.Base = s.URL
	ctx := context.Background()

	d, err := h.Resolve(ctx, "https://wetransfer.com/downloads/"+id+"/abcdef", "", nil)
	if err != nil || d.URL != "https://download.wetransfer.com/eu2/abc/WeTransfer_2026.zip?token=x" || d.Filename != "WeTransfer_2026.zip" || d.Size != 4096 {
		t.Fatalf("resolve = %+v, %v", d, err)
	}
	if info, err := h.Check(ctx, "https://wetransfer.com/downloads/"+id+"/fedcba"); err != nil || info.Online != plugin.Offline {
		t.Errorf("expired = %+v, %v", info, err)
	}
}
