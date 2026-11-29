package pixeldrain

import (
	"context"
	"net/url"
	"testing"

	"github.com/sokteam/fret/internal/plugin"
	"github.com/sokteam/fret/internal/plugin/plugintest"
)

func fake(t *testing.T) (*Hoster, *plugintest.Server) {
	t.Helper()
	s := plugintest.New(t)
	s.Reply("GET /api/file/abc123/info", plugintest.Reply{Body: `{"success":true,"id":"abc123","name":"film.mkv","size":1234,"availability":""}`})
	s.Reply("GET /api/file/hot/info", plugintest.Reply{Body: `{"success":true,"id":"hot","name":"a.zip","size":5,"availability":"file_rate_limited_captcha_required","availability_message":"Hotlinking detected"}`})
	s.Reply("GET /api/file/gone/info", plugintest.Reply{Status: 404, Body: `{"success":false,"value":"not_found","message":"The entity you requested could not be found"}`})
	s.Reply("GET /api/list/L1", plugintest.Reply{Body: `{"success":true,"id":"L1","title":"Rust in Peace","files":[{"id":"a1","name":"01.mp3","size":10},{"id":"b2","name":"02.mp3","size":20}]}`})
	s.Reply("GET /api/user", plugintest.Reply{Body: `{"username":"me","subscription":{"id":"prepaid","name":"Prepaid","type":"prepaid"},"balance_micro_eur":2500000}`})
	h := New(plugin.NewWeb("test"))
	h.Base = s.URL
	return h, s
}

func TestMatch(t *testing.T) {
	h := New(nil)
	for link, want := range map[string][2]bool{
		"https://pixeldrain.com/u/abc123":          {true, false},
		"https://pixeldrain.com/api/file/abc123":   {true, false},
		"https://pixeldrain.com/l/L1":              {true, true},
		"https://pixeldra.in/u/abc123":             {true, false},
		"https://pixeldrain.com/":                  {false, false},
		"https://example.com/u/abc123":             {false, false},
		"https://pixeldrain.com/d/filesystem/path": {false, false},
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want[0] || h.IsFolder(u) != want[1] {
			t.Errorf("%s: match %v folder %v, want %v", link, h.Match(u), h.IsFolder(u), want)
		}
	}
}

func TestResolve(t *testing.T) {
	h, s := fake(t)
	ctx := context.Background()

	d, err := h.Resolve(ctx, "https://pixeldrain.com/u/abc123", "", nil)
	if err != nil || d.URL != s.URL+"/api/file/abc123?download" || d.Filename != "film.mkv" || d.Size != 1234 || d.MaxSegments != 1 || d.Header != nil {
		t.Fatalf("free = %+v, %v", d, err)
	}
	d, err = h.Resolve(ctx, "https://pixeldrain.com/u/abc123", "", &plugin.Account{APIKey: "key"})
	if err != nil || d.Header.Get("Authorization") != "Basic OmtleQ==" || d.MaxSegments != 0 {
		t.Fatalf("premium = %+v, %v", d, err)
	}
	if _, err := h.Resolve(ctx, "https://pixeldrain.com/u/hot", "", nil); plugin.KindOf(err) != plugin.ErrPremium {
		t.Errorf("hotlinked file: %v", err)
	}
	if _, err := h.Resolve(ctx, "https://pixeldrain.com/u/gone", "", nil); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("dead file: %v", err)
	}
	if info, err := h.Check(ctx, "https://pixeldrain.com/u/gone"); err != nil || info.Online != plugin.Offline {
		t.Errorf("check dead = %+v, %v", info, err)
	}
}

func TestListAndAccount(t *testing.T) {
	h, _ := fake(t)
	ctx := context.Background()
	l, err := h.List(ctx, "https://pixeldrain.com/l/L1", "", nil)
	if err != nil || l.Name != "Rust in Peace" || len(l.Files) != 2 || l.Files[1].URL != h.Base+"/u/b2" || l.Files[1].Size != 20 {
		t.Fatalf("list = %+v, %v", l, err)
	}
	st, err := h.AccountInfo(ctx, plugin.Account{APIKey: "key"})
	if err != nil || !st.Premium || st.Username != "me" || st.Detail != "Plan Prepaid" {
		t.Errorf("account = %+v, %v", st, err)
	}
}
