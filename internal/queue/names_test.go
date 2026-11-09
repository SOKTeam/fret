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
		"  space .mkv  ":             "space .mkv",
		"../../etc/passwd":           "passwd",
		`..\..\windows\system.ini`:   "system.ini",
		"/absolute/archive.rar":      "archive.rar",
		"..":                         "",
		".cache":                     "cache",
		"end.":                       "end",
		"a<b>c:d|e?f*g\".txt":        "a_b_c_d_e_f_g_.txt",
		"line\nbreak\ttab.txt":       "linebreaktab.txt",
		"CON.txt":                    "_CON.txt",
		"nul":                        "_nul",
		"invisible\u202egnp.exe":     "invisiblegnp.exe",
		"naïve résumé · part 01.mp4": "naïve résumé · part 01.mp4",
		"":                           "",
	}
	for in, want := range cases {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeNameLength(t *testing.T) {
	long := strings.Repeat("é", 300) + ".mkv"
	got := SafeName(long)
	if len(got) > maxNameBytes || !strings.HasSuffix(got, ".mkv") || !utf8.ValidString(got) {
		t.Errorf("long name badly truncated: %d bytes, %q…", len(got), got[:20])
	}
}

func TestSafeSubdir(t *testing.T) {
	ok := map[string]string{
		"":                 "",
		"series/doc":       "series/doc",
		" résumé / doc / ": "résumé/doc",
		"a/./b":            "a/b",
		`films\2026`:       "films/2026",
		"folder:weird":     "folder_weird",
	}
	for in, want := range ok {
		got, err := SafeSubdir(in)
		if err != nil || got != want {
			t.Errorf("SafeSubdir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"../evasion", "a/../../b", "/etc", "a/b/c/d/e/f/g/h/i"} {
		if _, err := SafeSubdir(in); err == nil {
			t.Errorf("SafeSubdir(%q) should have been refused", in)
		}
	}
}

func TestWithin(t *testing.T) {
	root := filepath.FromSlash("/downloads")
	if !within(root, filepath.Join(root, "a", "b.mkv")) {
		t.Error("inner path refused")
	}
	for _, p := range []string{"/downloads/../etc/passwd", "/etc/passwd", "/downloads-bis/x", "/downloads"} {
		if within(root, filepath.FromSlash(p)) && p != "/downloads" {
			t.Errorf("%s accepted outside the warehouse", p)
		}
	}
}
