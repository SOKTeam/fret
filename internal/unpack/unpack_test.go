package unpack

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	names := []string{
		"film.part2.rar", "film.part1.rar", "film.part10.rar",
		"vieux.rar", "vieux.r00", "vieux.r01",
		"photos.7z.002", "photos.7z.001",
		"seul.7z", "docs.zip", "lisezmoi.txt", "video.mkv",
	}
	sets := Detect(names)
	byFirst := map[string]Set{}
	for _, s := range sets {
		byFirst[s.First] = s
	}
	if len(sets) != 5 {
		t.Fatalf("%d archives détectées : %+v", len(sets), sets)
	}
	if s := byFirst["film.part1.rar"]; s.Kind != KindRAR || strings.Join(s.Volumes, ",") != "film.part1.rar,film.part2.rar,film.part10.rar" {
		t.Errorf("RAR en parties : %+v", s)
	}
	if s := byFirst["vieux.rar"]; strings.Join(s.Volumes, ",") != "vieux.rar,vieux.r00,vieux.r01" {
		t.Errorf("RAR ancien nommage : %+v", s)
	}
	if s := byFirst["photos.7z.001"]; s.Kind != Kind7z || len(s.Volumes) != 2 || s.Name != "photos" {
		t.Errorf("7z en volumes : %+v", s)
	}
	if _, ok := byFirst["docs.zip"]; !ok {
		t.Error("ZIP non détecté")
	}
}

// fixture copie des archives d'essai dans un dossier temporaire.
func fixture(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRARMultiVolume(t *testing.T) {
	dir := fixture(t, "test.part01.rar", "test.part02.rar")
	set := Detect([]string{"test.part01.rar", "test.part02.rar"})[0]
	var last int64
	res, err := Extract(context.Background(), set, dir, dir, "", func(done, _ int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 || res.Bytes != 8895 || last != 8895 {
		t.Errorf("résultat = %+v, progression %d", res, last)
	}
	assertNoTemp(t, dir)
}

func TestRARMissingVolume(t *testing.T) {
	dir := fixture(t, "test.part01.rar")
	set := Set{Kind: KindRAR, First: "test.part01.rar", Volumes: []string{"test.part01.rar", "test.part02.rar"}}
	if _, err := Extract(context.Background(), set, dir, dir, "", nil); !errors.Is(err, ErrMissingVolume) {
		t.Errorf("volume manquant : %v", err)
	}
	// Volume 2 absent mais non déclaré : la bibliothèque le réclame en lisant.
	set.Volumes = set.Volumes[:1]
	if _, err := Extract(context.Background(), set, dir, dir, "", nil); !errors.Is(err, ErrMissingVolume) {
		t.Errorf("volume manquant découvert en lecture : %v", err)
	}
	assertNoTemp(t, dir)
}

func Test7zPassword(t *testing.T) {
	dir := fixture(t, "protege.7z")
	set := Detect([]string{"protege.7z"})[0]
	for _, pw := range []string{"", "mauvais"} {
		if _, err := Extract(context.Background(), set, dir, dir, pw, nil); !errors.Is(err, ErrPassword) {
			t.Errorf("mot de passe %q : %v", pw, err)
		}
	}
	assertNoTemp(t, dir)
	res, err := Extract(context.Background(), set, dir, dir, "secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 2 || read(t, filepath.Join(dir, "dossier", "a.txt")) != "contenu A\n" {
		t.Errorf("déballage protégé : %+v", res)
	}
}

func Test7zVolumesAndNoOverwrite(t *testing.T) {
	dir := fixture(t, "volumes.7z.001", "volumes.7z.002")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("déjà là"), 0o600); err != nil {
		t.Fatal(err)
	}
	set := Detect([]string{"volumes.7z.001", "volumes.7z.002"})[0]
	res, err := Extract(context.Background(), set, dir, dir, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 2 {
		t.Errorf("fichiers = %d", res.Files)
	}
	if read(t, filepath.Join(dir, "b.txt")) != "déjà là" || read(t, filepath.Join(dir, "b (2).txt")) != "contenu B\n" {
		t.Error("un fichier existant a été écrasé, ou le doublon n'a pas été renommé")
	}
}

func makeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestZIP(t *testing.T) {
	dir := t.TempDir()
	makeZip(t, filepath.Join(dir, "docs.zip"), map[string]string{"notes/lire.txt": "bonjour", "racine.txt": "x"})
	res, err := Extract(context.Background(), Detect([]string{"docs.zip"})[0], dir, filepath.Join(dir, "sortie"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 2 || read(t, filepath.Join(dir, "sortie", "notes", "lire.txt")) != "bonjour" {
		t.Errorf("ZIP = %+v", res)
	}
}

func TestZipSlip(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "entrepot")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, evil := range []string{"../evasion.txt", "/etc/fret-test", "a/../../evasion.txt", `..\evasion.txt`, "C:/evasion.txt"} {
		makeZip(t, filepath.Join(dir, "piege.zip"), map[string]string{"ok.txt": "ok", evil: "piège"})
		_, err := Extract(context.Background(), Detect([]string{"piege.zip"})[0], dir, dir, "", nil)
		if !errors.Is(err, ErrCorrupt) {
			t.Errorf("%q : erreur %v, attendu un refus", evil, err)
		}
		if _, err := os.Stat(filepath.Join(root, "evasion.txt")); err == nil {
			t.Fatalf("%q : un fichier est sorti de l'entrepôt", evil)
		}
		if _, err := os.Stat(filepath.Join(dir, "ok.txt")); err == nil {
			t.Errorf("%q : déballage partiel laissé sur place", evil)
		}
	}
	assertNoTemp(t, dir)
}

func TestSafeJoin(t *testing.T) {
	ok := map[string]string{"a.txt": "a.txt", "d/e.txt": "d/e.txt", "./f.txt": "f.txt", "d/../g.txt": "g.txt"}
	for in, want := range ok {
		got, valid := safeJoin("/r", in)
		if !valid || got != filepath.Join("/r", filepath.FromSlash(want)) {
			t.Errorf("safeJoin(%q) = %q, %v", in, got, valid)
		}
	}
	for _, in := range []string{"", ".", "..", "../x", "/x", "a\x00b", "c:x"} {
		if _, valid := safeJoin("/r", in); valid {
			t.Errorf("safeJoin(%q) accepté", in)
		}
	}
}

func TestCancel(t *testing.T) {
	dir := fixture(t, "volumes.7z.001", "volumes.7z.002")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Extract(ctx, Detect([]string{"volumes.7z.001", "volumes.7z.002"})[0], dir, dir, "", nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("annulation : %v", err)
	}
	assertNoTemp(t, dir)
}

func assertNoTemp(t *testing.T, dir string) {
	t.Helper()
	items, _ := os.ReadDir(dir)
	for _, it := range items {
		if strings.HasPrefix(it.Name(), ".fret-deballage-") {
			t.Errorf("dossier temporaire laissé : %s", it.Name())
		}
	}
}
