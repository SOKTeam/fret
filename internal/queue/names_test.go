package queue

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSafeName(t *testing.T) {
	cases := map[string]string{
		"film.mkv":                   "film.mkv",
		"  espace .mkv  ":            "espace .mkv",
		"../../etc/passwd":           "passwd",
		`..\..\windows\system.ini`:   "system.ini",
		"/absolu/archive.rar":        "archive.rar",
		"..":                         "",
		".cache":                     "cache",
		"fin.":                       "fin",
		"a<b>c:d|e?f*g\".txt":        "a_b_c_d_e_f_g_.txt",
		"ligne\nretour\tdu.txt":      "ligneretourdu.txt",
		"CON.txt":                    "_CON.txt",
		"nul":                        "_nul",
		"invisible\u202egnp.exe":     "invisiblegnp.exe",
		"série épisode 01 - fin.mp4": "série épisode 01 - fin.mp4",
		"":                           "",
	}
	for in, want := range cases {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestSafeNameLength(t *testing.T) {
	long := strings.Repeat("é", 300) + ".mkv"
	got := SafeName(long)
	if len(got) > maxNameBytes || !strings.HasSuffix(got, ".mkv") || !utf8.ValidString(got) {
		t.Errorf("nom long mal tronqué : %d octets, %q…", len(got), got[:20])
	}
}

func TestSafeSubdir(t *testing.T) {
	ok := map[string]string{
		"":                 "",
		"séries/doc":       "séries/doc",
		" séries / doc / ": "séries/doc",
		"a/./b":            "a/b",
		`films\2026`:       "films/2026",
		"dossier:bizarre":  "dossier_bizarre",
	}
	for in, want := range ok {
		got, err := SafeSubdir(in)
		if err != nil || got != want {
			t.Errorf("SafeSubdir(%q) = %q, %v ; attendu %q", in, got, err, want)
		}
	}
	for _, in := range []string{"../evasion", "a/../../b", "/etc", "a/b/c/d/e/f/g/h/i"} {
		if _, err := SafeSubdir(in); err == nil {
			t.Errorf("SafeSubdir(%q) aurait dû être refusé", in)
		}
	}
}

func TestWithin(t *testing.T) {
	root := filepath.FromSlash("/downloads")
	if !within(root, filepath.Join(root, "a", "b.mkv")) {
		t.Error("chemin interne refusé")
	}
	for _, p := range []string{"/downloads/../etc/passwd", "/etc/passwd", "/downloads-bis/x", "/downloads"} {
		if within(root, filepath.FromSlash(p)) && p != "/downloads" {
			t.Errorf("%s accepté hors de l'entrepôt", p)
		}
	}
}
