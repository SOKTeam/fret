package queue

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/events"
	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/store"
	"github.com/laidwin/fret/internal/transfer"
)

// origin est un faux serveur de fichiers : /f/<nom> sert un contenu aléatoire de taille fixe.
type origin struct {
	srv      *httptest.Server
	data     []byte
	slow     atomic.Bool  // ralentit fortement l'envoi
	failures atomic.Int64 // nombre de prochaines requêtes à faire échouer en 503
}

func newOrigin(t *testing.T, size int) *origin {
	t.Helper()
	o := &origin{data: make([]byte, size)}
	_, _ = rand.Read(o.data)
	o.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/mort/"):
			http.NotFound(w, r)
			return
		case o.failures.Load() > 0:
			o.failures.Add(-1)
			http.Error(w, "occupé", http.StatusServiceUnavailable)
			return
		}
		var body io.ReadSeeker = bytes.NewReader(o.data)
		if o.slow.Load() {
			body = &slowReader{r: bytes.NewReader(o.data)}
		}
		http.ServeContent(w, r, "", time.Time{}, body)
	}))
	t.Cleanup(o.srv.Close)
	return o
}

func (o *origin) url(name string) string { return o.srv.URL + "/f/" + name }

// slowReader livre 4 Ko toutes les 20 ms (~200 Ko/s).
type slowReader struct{ r *bytes.Reader }

func (s *slowReader) Read(p []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	return s.r.Read(p[:min(len(p), 4096)])
}
func (s *slowReader) Seek(off int64, whence int) (int64, error) { return s.r.Seek(off, whence) }

type harness struct {
	t      *testing.T
	st     *store.Store
	bus    *events.Bus
	m      *Manager
	root   string
	cancel context.CancelFunc
	done   chan error
}

func newHarness(t *testing.T, st *store.Store, root string) *harness {
	return newHarnessWith(t, st, root, nil)
}

func newHarnessWith(t *testing.T, st *store.Store, root string, res Resolver) *harness {
	t.Helper()
	if st == nil {
		var err error
		st, err = store.Open(context.Background(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
	}
	if root == "" {
		root = t.TempDir()
	}
	bus := events.New()
	c := transfer.NewClient("fret-test")
	c.StallTimeout = 5 * time.Second
	m, err := New(context.Background(), Options{
		Store: st, Bus: bus, Client: c, DownloadDir: root, Resolver: res,
		Log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		MinSegmentSize: 64 << 10, RetryBase: 50 * time.Millisecond, MinWait: 100 * time.Millisecond,
		ProgressInterval: 50 * time.Millisecond, PersistInterval: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &harness{t: t, st: st, bus: bus, m: m, root: root, cancel: cancel, done: make(chan error, 1)}
	go func() { h.done <- m.Run(ctx) }()
	t.Cleanup(h.stop)
	return h
}

func (h *harness) stop() {
	if h.cancel == nil {
		return
	}
	h.cancel()
	if err := <-h.done; err != nil {
		h.t.Errorf("arrêt du quai : %v", err)
	}
	h.cancel = nil
	h.bus.Close()
}

func (h *harness) add(dir string, links ...string) PackageView {
	h.t.Helper()
	p, err := h.m.AddPackage(context.Background(), NewPackage{Links: links, Dir: dir})
	if err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *harness) status(id int64) core.Status {
	f, err := h.st.GetFile(context.Background(), id)
	if err != nil {
		return ""
	}
	return core.Status(f.Status)
}

func (h *harness) waitStatus(id int64, want core.Status) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if h.status(id) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f, _ := h.st.GetFile(context.Background(), id)
	h.t.Fatalf("colis %d : statut %s (%s), attendu %s", id, f.Status, f.Error, want)
}

func (h *harness) waitReceived(id int64, atLeast int64) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if d, err := h.m.Detail(context.Background(), id); err == nil && d.File.Received >= atLeast {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("colis %d : moins de %d octets reçus", id, atLeast)
}

func (h *harness) history(id int64) []string {
	d, err := h.m.Detail(context.Background(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, e := range d.History {
		out = append(out, string(e.Status))
	}
	return out
}

func assertFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s : contenu différent (%d octets au lieu de %d)", path, len(got), len(want))
	}
}

func TestDeliverPackage(t *testing.T) {
	o := newOrigin(t, 300_000)
	h := newHarness(t, nil, "")
	p := h.add("séries/doc", o.url("a.mkv")+"\n"+o.url("b.mkv")+"  pas-un-lien")
	if len(p.Files) != 2 || p.Dir != "séries/doc" || p.Name != "Envoi de 2 colis" {
		t.Fatalf("envoi créé : %+v", p)
	}
	for _, f := range p.Files {
		h.waitStatus(f.ID, core.StatusFinished)
	}
	assertFile(t, filepath.Join(h.root, "séries", "doc", "a.mkv"), o.data)
	assertFile(t, filepath.Join(h.root, "séries", "doc", "b.mkv"), o.data)
	if _, err := os.Stat(filepath.Join(h.root, "séries", "doc", "a.mkv.fret")); !os.IsNotExist(err) {
		t.Error("le fichier de transport devrait avoir disparu")
	}

	want := "queued resolving downloading verifying finished"
	if got := strings.Join(h.history(p.Files[0].ID), " "); got != want {
		t.Errorf("historique = %s", got)
	}

	// Le même lien renvoyé : doublon immédiat.
	again := h.add("", o.url("a.mkv"))
	if again.Files[0].Status != core.StatusDuplicate {
		t.Errorf("lien déjà livré : statut %s", again.Files[0].Status)
	}
}

func TestDuplicateOnDisk(t *testing.T) {
	o := newOrigin(t, 1000)
	h := newHarness(t, nil, "")
	if err := os.WriteFile(filepath.Join(h.root, "x.bin"), []byte("déjà là"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := h.add("", o.url("x.bin"))
	h.waitStatus(p.Files[0].ID, core.StatusDuplicate)
	b, _ := os.ReadFile(filepath.Join(h.root, "x.bin"))
	if string(b) != "déjà là" {
		t.Error("un fichier existant de l'entrepôt a été écrasé")
	}
}

func TestOffline(t *testing.T) {
	o := newOrigin(t, 1000)
	h := newHarness(t, nil, "")
	p := h.add("", o.srv.URL+"/mort/fichier.zip")
	h.waitStatus(p.Files[0].ID, core.StatusOffline)
	d, _ := h.m.Detail(context.Background(), p.Files[0].ID)
	if !strings.Contains(d.File.Error, "404") {
		t.Errorf("erreur = %q", d.File.Error)
	}
}

func TestRetryThenDeliver(t *testing.T) {
	o := newOrigin(t, 50_000)
	o.failures.Store(2)
	h := newHarness(t, nil, "")
	p := h.add("", o.url("r.bin"))
	id := p.Files[0].ID
	h.waitStatus(id, core.StatusFinished)
	hist := strings.Join(h.history(id), " ")
	if strings.Count(hist, "retrying") != 2 {
		t.Errorf("deux avis de passage attendus : %s", hist)
	}
	assertFile(t, filepath.Join(h.root, "r.bin"), o.data)
}

func TestPauseResume(t *testing.T) {
	o := newOrigin(t, 400_000)
	o.slow.Store(true)
	h := newHarness(t, nil, "")
	id := h.add("", o.url("p.bin")).Files[0].ID

	h.waitStatus(id, core.StatusDownloading)
	h.waitReceived(id, 50_000)
	if err := h.m.PauseFile(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	h.waitStatus(id, core.StatusPaused)
	paused, _ := h.m.Detail(context.Background(), id)
	if paused.File.Received == 0 || len(paused.Segments) == 0 {
		t.Fatalf("progression non sauvegardée : %+v", paused.File)
	}

	o.slow.Store(false)
	if err := h.m.ResumeFile(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	h.waitStatus(id, core.StatusFinished)
	assertFile(t, filepath.Join(h.root, "p.bin"), o.data)
}

func TestRestartResumes(t *testing.T) {
	o := newOrigin(t, 400_000)
	o.slow.Store(true)
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()

	h := newHarness(t, st, root)
	id := h.add("", o.url("long.bin")).Files[0].ID
	h.waitReceived(id, 60_000)
	h.stop() // arrêt de Fret en plein transit

	if s := h.status(id); s != core.StatusQueued {
		t.Fatalf("après l'arrêt : statut %s, attendu queued", s)
	}
	f, _ := st.GetFile(context.Background(), id)
	if f.Received < 60_000 {
		t.Fatalf("progression perdue à l'arrêt : %d", f.Received)
	}

	o.slow.Store(false)
	h2 := newHarness(t, st, root)
	h2.waitStatus(id, core.StatusFinished)
	assertFile(t, filepath.Join(root, "long.bin"), o.data)
}

func TestCrashRecovery(t *testing.T) {
	// Un colis resté « downloading » (plantage) repasse à quai au démarrage.
	o := newOrigin(t, 10_000)
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	h := newHarness(t, st, root)
	h.m.mu.Lock()
	h.m.settings.Open = false // rien ne part
	h.m.mu.Unlock()
	id := h.add("", o.url("c.bin")).Files[0].ID
	h.stop()
	if _, err := st.DB.Exec(`UPDATE files SET status = 'downloading' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}

	h2 := newHarness(t, st, root)
	h2.waitStatus(id, core.StatusFinished)
}

func TestCloseAndOpenQueue(t *testing.T) {
	o := newOrigin(t, 400_000)
	o.slow.Store(true)
	h := newHarness(t, nil, "")
	id := h.add("", o.url("q.bin")).Files[0].ID
	h.waitReceived(id, 20_000)

	s := h.m.Settings()
	s.Open = false
	if _, err := h.m.UpdateSettings(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	h.waitStatus(id, core.StatusQueued)
	time.Sleep(200 * time.Millisecond)
	if st := h.status(id); st != core.StatusQueued {
		t.Fatalf("quai fermé mais le colis est reparti : %s", st)
	}

	o.slow.Store(false)
	s.Open = true
	if _, err := h.m.UpdateSettings(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	h.waitStatus(id, core.StatusFinished)
	assertFile(t, filepath.Join(h.root, "q.bin"), o.data)
}

func TestDeleteDuringTransfer(t *testing.T) {
	o := newOrigin(t, 400_000)
	o.slow.Store(true)
	h := newHarness(t, nil, "")
	p := h.add("", o.url("d.bin"))
	id := p.Files[0].ID
	h.waitReceived(id, 10_000)

	if err := h.m.DeleteFile(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.root, "d.bin.fret")); !os.IsNotExist(err) {
		t.Error("le fichier de transport n'a pas été supprimé")
	}
	if _, err := h.st.GetPackage(context.Background(), p.ID); err == nil {
		t.Error("l'envoi vidé aurait dû être supprimé")
	}
}

func TestSlotsLimit(t *testing.T) {
	o := newOrigin(t, 200_000)
	o.slow.Store(true)
	h := newHarness(t, nil, "")
	s := h.m.Settings()
	s.Slots = 1
	if _, err := h.m.UpdateSettings(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	sub := h.bus.Subscribe(1024)
	defer sub.Close()

	p := h.add("", o.url("1.bin"), o.url("2.bin"), o.url("3.bin"))
	time.Sleep(300 * time.Millisecond)
	if a := h.m.State().Active; a != 1 {
		t.Fatalf("portes occupées = %d, attendu 1", a)
	}
	o.slow.Store(false)
	for _, f := range p.Files {
		h.waitStatus(f.ID, core.StatusFinished)
	}
	// Ordre de départ respecté : 1, 2, 3.
	var order []int64
	for {
		select {
		case ev := <-sub.C:
			if fv, ok := ev.Data.(FileView); ok && fv.Status == core.StatusResolving {
				order = append(order, fv.ID)
			}
			continue
		default:
		}
		break
	}
	if len(order) != 3 || order[0] != p.Files[0].ID || order[2] != p.Files[2].ID {
		t.Errorf("ordre de départ = %v", order)
	}
}

func TestPriorityExpressFirst(t *testing.T) {
	o := newOrigin(t, 1000)
	h := newHarness(t, nil, "")
	s := h.m.Settings()
	s.Open = false
	_, _ = h.m.UpdateSettings(context.Background(), s)

	std := h.add("", o.url("std.bin"))
	exp, err := h.m.AddPackage(context.Background(), NewPackage{Links: []string{o.url("exp.bin")}, Priority: core.PriorityExpress})
	if err != nil {
		t.Fatal(err)
	}
	next, err := h.st.NextQueuedFiles(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 2 || next[0].ID != exp.Files[0].ID || next[1].ID != std.Files[0].ID {
		t.Errorf("l'express doit partir en premier : %+v", next)
	}
}

func TestAddPackageValidation(t *testing.T) {
	h := newHarness(t, nil, "")
	cases := []NewPackage{
		{Links: []string{"rien d'utile ici", "ftp://exemple.fr/a"}},
		{Links: []string{"https://exemple.fr/a"}, Dir: "../hors"},
		{Links: []string{"https://exemple.fr/a"}, Priority: "urgent"},
	}
	for _, c := range cases {
		if _, err := h.m.AddPackage(context.Background(), c); err == nil {
			t.Errorf("envoi invalide accepté : %+v", c)
		}
	}
}

func TestParseLinks(t *testing.T) {
	links, ignored := ParseLinks([]string{"https://a.fr/x https://a.fr/x\nhttp://b.fr/y#ancre  javascript:alert(1)  bonjour"})
	if len(links) != 2 || links[1] != "http://b.fr/y" || ignored != 2 {
		t.Errorf("ParseLinks = %v, %d ignorés", links, ignored)
	}
}

// fakeResolver simule plugins et comptes.
type fakeResolver struct {
	resolve func(link string) (Resolution, error)
	hoster  func(link string) string
	limit   map[string]int
}

func (f *fakeResolver) Resolve(_ context.Context, link, _ string) (Resolution, error) {
	return f.resolve(link)
}
func (f *fakeResolver) HosterOf(link string) string {
	if f.hoster != nil {
		return f.hoster(link)
	}
	return hostOf(link)
}
func (f *fakeResolver) SlotLimit(_ context.Context, h string) int { return f.limit[h] }

func TestCustomsThenDeliver(t *testing.T) {
	o := newOrigin(t, 20_000)
	var calls atomic.Int64
	res := &fakeResolver{resolve: func(link string) (Resolution, error) {
		if calls.Add(1) == 1 {
			return Resolution{}, plugin.WaitFor(time.Second, "attente imposée")
		}
		return Resolution{URL: o.url("vrai-nom.bin"), Filename: "nom du service.bin", Size: -1, Via: "AllDebrid"}, nil
	}}
	h := newHarnessWith(t, nil, "", res)
	id := h.add("", "https://hebergeur.example/fichier").Files[0].ID

	h.waitStatus(id, core.StatusWaiting)
	d, _ := h.m.Detail(context.Background(), id)
	if d.File.WaitUntil == nil {
		t.Error("échéance de douane absente")
	}
	h.waitStatus(id, core.StatusFinished)
	assertFile(t, filepath.Join(h.root, "nom du service.bin"), o.data)
	d, _ = h.m.Detail(context.Background(), id)
	if d.File.Debrid != "AllDebrid" || d.File.Attempts != 0 {
		t.Errorf("colis livré : %+v", d.File)
	}
	if hist := strings.Join(h.history(id), " "); !strings.Contains(hist, "waiting") {
		t.Errorf("historique sans douane : %s", hist)
	}
}

func TestHosterSlotLimit(t *testing.T) {
	o := newOrigin(t, 200_000)
	o.slow.Store(true)
	res := &fakeResolver{
		resolve: func(link string) (Resolution, error) {
			return Resolution{URL: o.url(filepath.Base(link)), Size: -1}, nil
		},
		hoster: func(link string) string {
			if strings.Contains(link, "gratuit") {
				return "gratuit"
			}
			return "autre"
		},
		limit: map[string]int{"gratuit": 1},
	}
	h := newHarnessWith(t, nil, "", res)
	h.add("", "https://gratuit.example/a.bin", "https://gratuit.example/b.bin", "https://autre.example/c.bin")
	time.Sleep(400 * time.Millisecond)

	h.m.mu.Lock()
	per := map[string]int{}
	for _, j := range h.m.jobs {
		per[j.hoster]++
	}
	h.m.mu.Unlock()
	if per["gratuit"] != 1 || per["autre"] != 1 {
		t.Errorf("portes par transporteur = %v, attendu gratuit:1 autre:1", per)
	}
}

func TestDirectHTMLPageRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>page d'hébergeur</html>"))
	}))
	defer srv.Close()
	h := newHarness(t, nil, "")
	id := h.add("", srv.URL+"/fichier").Files[0].ID
	h.waitStatus(id, core.StatusPaused)
	d, _ := h.m.Detail(context.Background(), id)
	if !strings.Contains(d.File.Error, "page web") {
		t.Errorf("motif = %q", d.File.Error)
	}
}

func TestPluginOfflineAndPassword(t *testing.T) {
	res := &fakeResolver{resolve: func(link string) (Resolution, error) {
		if strings.Contains(link, "mort") {
			return Resolution{}, plugin.Errorf(plugin.ErrOffline, "fichier supprimé")
		}
		return Resolution{}, plugin.Errorf(plugin.ErrPassword, "mot de passe requis")
	}}
	h := newHarnessWith(t, nil, "", res)
	p := h.add("", "https://h.example/mort", "https://h.example/protege")
	h.waitStatus(p.Files[0].ID, core.StatusOffline)
	h.waitStatus(p.Files[1].ID, core.StatusPaused)
}

// fixtures sert les archives d'essai du déballage.
func fixtures(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.FileServer(http.Dir("../unpack/testdata")))
	t.Cleanup(srv.Close)
	return srv
}

func (h *harness) waitUnpacked(id int64) FileView {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		d, err := h.m.Detail(context.Background(), id)
		if err == nil && d.File.Status == core.StatusFinished && (d.File.Unpacked || d.File.UnpackError != "") {
			return d.File
		}
		time.Sleep(20 * time.Millisecond)
	}
	d, _ := h.m.Detail(context.Background(), id)
	h.t.Fatalf("colis %d jamais déballé : %+v", id, d.File)
	return FileView{}
}

func TestUnpackVolumes(t *testing.T) {
	srv := fixtures(t)
	h := newHarness(t, nil, "")
	p := h.add("archives", srv.URL+"/volumes.7z.001", srv.URL+"/volumes.7z.002", srv.URL+"/README.md")
	for _, f := range p.Files[:2] {
		if fv := h.waitUnpacked(f.ID); !fv.Unpacked {
			t.Fatalf("volume non déballé : %+v", fv)
		}
	}
	b, err := os.ReadFile(filepath.Join(h.root, "archives", "b.txt"))
	if err != nil || string(b) != "contenu B\n" {
		t.Errorf("contenu déballé = %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(h.root, "archives", "volumes.7z.001")); err != nil {
		t.Error("les cartons ne doivent pas être jetés par défaut")
	}
	if hist := strings.Join(h.history(p.Files[0].ID), " "); !strings.Contains(hist, "extracting finished") {
		t.Errorf("historique = %s", hist)
	}
}

func TestUnpackPasswordThenRetry(t *testing.T) {
	srv := fixtures(t)
	h := newHarness(t, nil, "")
	if _, err := h.m.UpdateUnpackSettings(context.Background(), UnpackSettings{Auto: true, DeleteArchives: true, Passwords: []string{"autre"}}); err != nil {
		t.Fatal(err)
	}
	p := h.add("", srv.URL+"/protege.7z")
	id := p.Files[0].ID
	fv := h.waitUnpacked(id)
	if fv.Unpacked || !strings.Contains(fv.UnpackError, "mot de passe") {
		t.Fatalf("sans le bon mot de passe : %+v", fv)
	}

	pw := "secret"
	if err := h.m.UnpackPackage(context.Background(), p.ID, &pw); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if d, _ := h.m.Detail(context.Background(), id); d.File.Unpacked {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if b, err := os.ReadFile(filepath.Join(h.root, "dossier", "a.txt")); err != nil || string(b) != "contenu A\n" {
		t.Fatalf("relance avec mot de passe : %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(h.root, "protege.7z")); !os.IsNotExist(err) {
		t.Error("« Jeter les cartons » : l'archive aurait dû être supprimée")
	}
}

func TestHeldPackage(t *testing.T) {
	o := newOrigin(t, 5000)
	h := newHarness(t, nil, "")
	p, err := h.m.AddPackage(context.Background(), NewPackage{Links: []string{o.url("c.bin")}, Hold: true, Source: "collecte"})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Held || p.Files[0].Status != core.StatusPaused {
		t.Fatalf("envoi collecté : %+v", p)
	}
	time.Sleep(200 * time.Millisecond)
	if h.status(p.Files[0].ID) != core.StatusPaused {
		t.Fatal("un envoi collecté ne doit pas partir sans confirmation")
	}
	if err := h.m.ConfirmPackage(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	h.waitStatus(p.Files[0].ID, core.StatusFinished)
}
