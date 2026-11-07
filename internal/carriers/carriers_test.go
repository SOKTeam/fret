package carriers

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/laidwin/fret/internal/accounts"
	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/secret"
	"github.com/laidwin/fret/internal/store"
	"github.com/laidwin/fret/internal/transfer"
)

// fakeDebrid répond selon la clé du compte.
type fakeDebrid struct {
	name  string
	hosts []string
	calls []string
}

func (d *fakeDebrid) Name() string  { return d.name }
func (d *fakeDebrid) Title() string { return strings.ToUpper(d.name) }
func (d *fakeDebrid) Hosts(context.Context, plugin.Account) ([]string, error) {
	return d.hosts, nil
}
func (d *fakeDebrid) Unrestrict(_ context.Context, link, _ string, acc plugin.Account) (plugin.Delivery, error) {
	d.calls = append(d.calls, acc.APIKey)
	switch acc.APIKey {
	case "refusee":
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrAuth, "clé refusée")
	case "quota":
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrQuota, "quota atteint")
	case "mort":
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrOffline, "lien mort")
	}
	return plugin.Delivery{URL: "https://cdn.example/" + d.name, Size: -1, Via: d.Title()}, nil
}
func (d *fakeDebrid) AccountInfo(_ context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	if acc.APIKey == "invalide" {
		return plugin.AccountStatus{}, plugin.Errorf(plugin.ErrAuth, "clé inconnue")
	}
	return plugin.AccountStatus{Premium: true, ExpiresAt: time.Now().Add(24 * time.Hour)}, nil
}

// fakeHoster : premium si compte, sinon lien gratuit.
type fakeHoster struct{ premiumCalls, freeCalls int }

func (h *fakeHoster) Name() string      { return "hebergeur" }
func (h *fakeHoster) Title() string     { return "Hébergeur" }
func (h *fakeHoster) Domains() []string { return []string{"hebergeur.example"} }
func (h *fakeHoster) Match(u *url.URL) bool {
	return plugin.MatchDomain(u.Hostname(), "hebergeur.example")
}
func (h *fakeHoster) FreeSlots() int { return 1 }
func (h *fakeHoster) Check(context.Context, string) (plugin.FileInfo, error) {
	return plugin.FileInfo{Name: "f.bin", Size: 10, Online: plugin.Online}, nil
}
func (h *fakeHoster) Resolve(_ context.Context, _ string, _ string, acc *plugin.Account) (plugin.Delivery, error) {
	if acc != nil {
		h.premiumCalls++
		if acc.APIKey == "refusee" {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrAuth, "clé refusée")
		}
		return plugin.Delivery{URL: "https://premium.example/f", Size: -1}, nil
	}
	h.freeCalls++
	return plugin.Delivery{URL: "https://gratuit.example/f", Size: -1, MaxSegments: 1}, nil
}
func (h *fakeHoster) AccountInfo(_ context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	return plugin.AccountStatus{Premium: true}, nil
}

type env struct {
	acc *accounts.Service
	res *Resolver
	d1  *fakeDebrid
	d2  *fakeDebrid
	h   *fakeHoster
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	box, _ := secret.New(make([]byte, 32))
	e := &env{
		d1: &fakeDebrid{name: "premier", hosts: []string{"hebergeur.example", "autre.example"}},
		d2: &fakeDebrid{name: "second", hosts: []string{"hebergeur.example"}},
		h:  &fakeHoster{},
	}
	reg := plugin.NewRegistry([]plugin.Hoster{e.h}, []plugin.Debrid{e.d1, e.d2})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.acc = accounts.New(st, box, reg, log)
	e.res = New(reg, e.acc, transfer.NewClient("test"), log)
	return e
}

func (e *env) add(t *testing.T, plug, key string) accounts.View {
	t.Helper()
	v, err := e.acc.Create(context.Background(), plug, "", key)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDebridFirstThenFallback(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// Sans compte : mode gratuit du transporteur, limité à une porte.
	r, err := e.res.Resolve(ctx, "https://hebergeur.example/f", "")
	if err != nil || r.URL != "https://gratuit.example/f" || r.MaxSegments != 1 {
		t.Fatalf("gratuit = %+v, %v", r, err)
	}
	if e.res.SlotLimit(ctx, "hebergeur") != 1 {
		t.Error("limite d'une porte attendue sans compte")
	}

	// Premier transitaire refusé, second agréé : c'est le second qui débride.
	bad := e.add(t, "premier", "refusee")
	e.add(t, "second", "bonne")
	r, err = e.res.Resolve(ctx, "https://hebergeur.example/f", "")
	if err != nil || r.Via != "SECOND" {
		t.Fatalf("repli sur le second transitaire = %+v, %v", r, err)
	}
	views, _ := e.acc.List(ctx)
	for _, v := range views {
		if v.ID == bad.ID && v.Status != accounts.StatusInvalid {
			t.Errorf("le compte refusé devrait être marqué invalide : %s", v.Status)
		}
	}
	if e.res.SlotLimit(ctx, "hebergeur") != 0 {
		t.Error("un transitaire couvre l'hébergeur : pas de limite de portes")
	}
	if e.res.HosterOf("https://www.hebergeur.example/x") != "hebergeur" || e.res.HosterOf("https://inconnu.example/x") != "inconnu.example" {
		t.Error("HosterOf incorrect")
	}
}

func TestQuotaCooldownAndOffline(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.add(t, "premier", "quota")
	e.add(t, "second", "bonne")

	if r, err := e.res.Resolve(ctx, "https://hebergeur.example/f", ""); err != nil || r.Via != "SECOND" {
		t.Fatalf("quota : %+v, %v", r, err)
	}
	// Le compte à court de quota est mis de côté : plus appelé au colis suivant.
	before := len(e.d1.calls)
	_, _ = e.res.Resolve(ctx, "https://hebergeur.example/g", "")
	if len(e.d1.calls) != before {
		t.Error("le compte à court de quota a été réutilisé")
	}

	e2 := newEnv(t)
	e2.add(t, "premier", "mort")
	if _, err := e2.res.Resolve(ctx, "https://hebergeur.example/f", ""); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("lien mort vu par le transitaire : %v", err)
	}
	if e2.h.freeCalls != 0 {
		t.Error("un lien mort ne doit pas être retenté en gratuit")
	}
}

func TestHosterPremiumFallsBackToFree(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.add(t, "hebergeur", "refusee")
	r, err := e.res.Resolve(ctx, "https://hebergeur.example/f", "")
	if err != nil || r.URL != "https://gratuit.example/f" || e.h.premiumCalls != 1 {
		t.Fatalf("repli gratuit = %+v, %v (premium %d)", r, err, e.h.premiumCalls)
	}
}

func TestUnknownHostIsDirect(t *testing.T) {
	e := newEnv(t)
	r, err := e.res.Resolve(context.Background(), "https://inconnu.example/f.iso", "")
	if err != nil || !r.Direct || r.URL != "https://inconnu.example/f.iso" {
		t.Errorf("lien direct = %+v, %v", r, err)
	}
}

func TestAccountsService(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.acc.Create(ctx, "inconnu", "", "cle"); err == nil {
		t.Error("service inconnu accepté")
	}
	v := e.add(t, "premier", "invalide-cle-longue")
	if v.Status != accounts.StatusOK || v.KeyHint != "…ngue" {
		t.Errorf("compte agréé = %+v", v)
	}
	bad := e.add(t, "second", "invalide")
	if bad.Status != accounts.StatusInvalid || bad.Error == "" {
		t.Errorf("clé refusée = %+v", bad)
	}
	off := false
	v, err := e.acc.Update(ctx, v.ID, nil, &off, nil)
	if err != nil || v.Enabled {
		t.Fatalf("désactivation = %+v, %v", v, err)
	}
	if got := e.acc.DebridsFor(ctx, "hebergeur.example"); len(got) != 0 {
		t.Errorf("comptes désactivés ou invalides proposés : %d", len(got))
	}
	if err := e.acc.Delete(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.acc.Delete(ctx, v.ID); err == nil {
		t.Error("double suppression acceptée")
	}
}
