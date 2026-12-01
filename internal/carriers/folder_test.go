package carriers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/opalehq/fret/internal/accounts"
	"github.com/opalehq/fret/internal/plugin"
	"github.com/opalehq/fret/internal/secret"
	"github.com/opalehq/fret/internal/store"
	"github.com/opalehq/fret/internal/transfer"
)

// folderHoster opens /folder links, asks for a login and a password, and sets a cookie on deliveries.
type folderHoster struct {
	fakeHoster
	lastAccount *plugin.Account
}

func (h *folderHoster) Name() string                    { return "lockers" }
func (h *folderHoster) Credentials() plugin.Credentials { return plugin.CredLoginPassword }
func (h *folderHoster) Domains() []string               { return []string{"lockers.example"} }
func (h *folderHoster) Match(u *url.URL) bool {
	return plugin.MatchDomain(u.Hostname(), "lockers.example")
}
func (h *folderHoster) IsFolder(u *url.URL) bool { return strings.HasPrefix(u.Path, "/folder") }
func (h *folderHoster) List(_ context.Context, _, _ string, acc *plugin.Account) (plugin.Listing, error) {
	h.lastAccount = acc
	return plugin.Listing{Name: "Box", Files: []plugin.Entry{
		{URL: "https://lockers.example/file/1", Name: "one.bin", Size: 10},
		{URL: "https://lockers.example/file/2", Name: "two.bin", Size: 20},
	}}, nil
}
func (h *folderHoster) Resolve(context.Context, string, string, *plugin.Account) (plugin.Delivery, error) {
	return plugin.Delivery{URL: "https://cdn.lockers.example/1", Size: -1, Header: http.Header{"Cookie": {"t=1"}}}, nil
}
func (h *folderHoster) AccountInfo(_ context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	return plugin.AccountStatus{Premium: true, Username: acc.Login}, nil
}

func TestFolderOpenedBeforeForwarders(t *testing.T) {
	st, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	box, _ := secret.New(make([]byte, 32))
	h := &folderHoster{}
	d := &fakeDebrid{name: "deb", hosts: []string{"lockers.example"}}
	reg := plugin.NewRegistry([]plugin.Hoster{h}, []plugin.Debrid{d})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	acc := accounts.New(st, box, reg, log)
	res := New(reg, acc, transfer.NewClient("test"), log)
	ctx := context.Background()

	if _, err := acc.Create(ctx, "deb", "", "", "good"); err != nil {
		t.Fatal(err)
	}
	// A login account: the user name is required, the password is never hinted.
	if _, err := acc.Create(ctx, "lockers", "", "", "secret-password"); err == nil {
		t.Error("account without user name accepted")
	}
	if _, err := acc.Create(ctx, "deb", "", "someone", "good"); err == nil {
		t.Error("user name accepted by a keyed service")
	}
	v, err := acc.Create(ctx, "lockers", "", "me@example.org", "secret-password")
	if err != nil {
		t.Fatal(err)
	}
	if v.Login != "me@example.org" || v.KeyHint != "" || v.Username != "me@example.org" {
		t.Errorf("login account view = %+v", v)
	}

	r, err := res.Resolve(ctx, "https://lockers.example/folder/abc", "")
	if err != nil || r.Folder == nil || len(r.Folder.Files) != 2 || r.Folder.Name != "Box" {
		t.Fatalf("folder = %+v, %v", r, err)
	}
	if len(d.calls) != 0 {
		t.Error("a forwarder was asked to unlock a folder link")
	}
	if h.lastAccount == nil || h.lastAccount.Login != "me@example.org" || h.lastAccount.APIKey != "secret-password" {
		t.Errorf("folder opened with account %+v", h.lastAccount)
	}

	// A file of the folder goes through the forwarder first, as any link.
	r, err = res.Resolve(ctx, "https://lockers.example/file/1", "")
	if err != nil || r.Via != "DEB" {
		t.Errorf("file = %+v, %v", r, err)
	}

	c := res.Check(ctx, "https://lockers.example/folder/abc")
	if c.Folder != 2 || c.Size != 30 || c.Online != plugin.Online || c.Name != "Box" {
		t.Errorf("folder check = %+v", c)
	}

	// Changing the password keeps the user name.
	pw := "new-password"
	if v, err = acc.Update(ctx, v.ID, nil, nil, nil, &pw); err != nil || v.Login != "me@example.org" {
		t.Errorf("update = %+v, %v", v, err)
	}
}
