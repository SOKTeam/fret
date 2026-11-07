package transfer

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func payload(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// rangeServer sert data avec support des plages (http.ServeContent).
func rangeServer(t *testing.T, data []byte, hits *atomic.Int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		w.Header().Set("Content-Disposition", `attachment; filename="film.mkv"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// plainServer sert data sans plages ni taille annoncée.
func plainServer(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestProbe(t *testing.T) {
	data := payload(t, 1000)
	c := NewClient("fret-test")

	info, err := c.Probe(context.Background(), rangeServer(t, data, nil).URL+"/chemin/archive.part1.rar")
	if err != nil {
		t.Fatal(err)
	}
	if !info.AcceptRanges || info.Size != 1000 || info.Filename != "film.mkv" {
		t.Errorf("sonde avec plages = %+v", info)
	}

	info, err = c.Probe(context.Background(), plainServer(t, data).URL+"/dossier/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if info.AcceptRanges || info.Filename != "video.mp4" {
		t.Errorf("sonde sans plages = %+v", info)
	}
}

func TestProbeErrors(t *testing.T) {
	codes := map[int]ErrorKind{
		http.StatusNotFound:           KindOffline,
		http.StatusGone:               KindOffline,
		http.StatusForbidden:          KindOffline,
		http.StatusServiceUnavailable: KindTemporary,
		http.StatusTooManyRequests:    KindTemporary,
	}
	for code, want := range codes {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
		}))
		_, err := NewClient("").Probe(context.Background(), srv.URL)
		srv.Close()
		if err == nil || KindOf(err) != want {
			t.Errorf("HTTP %d : erreur %v, classe %d, attendu %d", code, err, KindOf(err), want)
		}
	}

	_, err := NewClient("").Probe(context.Background(), "http://127.0.0.1:1/injoignable")
	if KindOf(err) != KindTemporary {
		t.Errorf("serveur injoignable : %v", err)
	}
}

func TestPlan(t *testing.T) {
	segs := Plan(100, true, 4, 10)
	if len(segs) != 4 || segs[0].Start != 0 || segs[3].End != 99 {
		t.Fatalf("Plan(100) = %d segments", len(segs))
	}
	for i := 1; i < len(segs); i++ {
		if segs[i].Start != segs[i-1].End+1 {
			t.Errorf("trou ou chevauchement entre les segments %d et %d", i-1, i)
		}
	}
	if n := len(Plan(100, true, 4, 60)); n != 1 {
		t.Errorf("petit fichier découpé en %d segments", n)
	}
	if n := len(Plan(100, false, 4, 10)); n != 1 {
		t.Errorf("fichier sans plages découpé en %d segments", n)
	}
	if s := Plan(-1, true, 4, 10); len(s) != 1 || s[0].End != -1 {
		t.Errorf("taille inconnue : %+v", s)
	}
}

func TestDownloadSegmented(t *testing.T) {
	data := payload(t, 300_000)
	var hits atomic.Int64
	srv := rangeServer(t, data, &hits)
	path := filepath.Join(t.TempDir(), "film.mkv.fret")

	job := &Job{URL: srv.URL, Path: path, Size: int64(len(data)), Segments: Plan(int64(len(data)), true, 4, 50_000)}
	if err := NewClient("").Download(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, path), data) {
		t.Fatal("contenu différent")
	}
	if hits.Load() != 4 {
		t.Errorf("%d requêtes, attendu 4 segments", hits.Load())
	}
	if job.Received() != int64(len(data)) {
		t.Errorf("Received = %d", job.Received())
	}
}

func TestDownloadResume(t *testing.T) {
	data := payload(t, 200_000)
	srv := rangeServer(t, data, nil)
	path := filepath.Join(t.TempDir(), "a.fret")

	// Première moitié du 1er segment déjà reçue lors d'une session précédente.
	if err := os.WriteFile(path, append(append([]byte{}, data[:50_000]...), make([]byte, 150_000)...), 0o600); err != nil {
		t.Fatal(err)
	}
	segs := []*Segment{NewSegment(0, 99_999, 50_000), NewSegment(100_000, 199_999, 0)}
	job := &Job{URL: srv.URL, Path: path, Size: 200_000, Segments: segs}
	if err := NewClient("").Download(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, path), data) {
		t.Fatal("contenu différent après reprise")
	}
}

func TestDownloadStream(t *testing.T) {
	data := payload(t, 70_000)
	path := filepath.Join(t.TempDir(), "s.fret")
	job := &Job{URL: plainServer(t, data).URL, Path: path, Size: -1, Segments: Plan(-1, false, 4, 1)}
	if err := NewClient("").Download(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, path), data) {
		t.Fatal("contenu différent")
	}
}

func TestDownloadCutThenResume(t *testing.T) {
	data := payload(t, 200_000)
	var cut atomic.Bool
	cut.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cut.Load() && r.Header.Get("Range") == "" {
			// Annonce tout le fichier mais coupe la connexion après 80 000 octets.
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data[:80_000])
			panic(http.ErrAbortHandler)
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "c.fret")
	job := &Job{URL: srv.URL, Path: path, Size: 200_000, Segments: Plan(200_000, true, 1, 1)}
	err := NewClient("").Download(context.Background(), job)
	if err == nil || KindOf(err) != KindTemporary {
		t.Fatalf("coupure : erreur %v", err)
	}
	if got := job.Received(); got != 80_000 {
		t.Fatalf("progression après coupure = %d", got)
	}

	cut.Store(false)
	if err := NewClient("").Download(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, path), data) {
		t.Fatal("contenu différent après reprise")
	}
}

func TestDownloadRangeIgnored(t *testing.T) {
	data := payload(t, 100_000)
	path := filepath.Join(t.TempDir(), "r.fret")
	job := &Job{URL: plainServer(t, data).URL, Path: path, Size: 100_000, Segments: []*Segment{NewSegment(0, 99_999, 10_000)}}
	err := NewClient("").Download(context.Background(), job)
	if KindOf(err) != KindRange {
		t.Fatalf("serveur sans plages pendant une reprise : %v", err)
	}
}

func TestDownloadStall(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("début"))
		w.(http.Flusher).Flush()
		<-block
	}))
	defer srv.Close()
	defer close(block)

	c := NewClient("")
	c.StallTimeout = 200 * time.Millisecond
	job := &Job{URL: srv.URL, Path: filepath.Join(t.TempDir(), "x.fret"), Size: 1000, Segments: Plan(1000, true, 1, 1)}
	start := time.Now()
	err := c.Download(context.Background(), job)
	if KindOf(err) != KindTemporary || time.Since(start) > 5*time.Second {
		t.Fatalf("transfert bloqué : %v après %s", err, time.Since(start))
	}
}

func TestDownloadCancel(t *testing.T) {
	data := payload(t, 500_000)
	srv := rangeServer(t, data, nil)
	ctx, cancel := context.WithCancel(context.Background())
	// Gabarit très bas : le transfert dure, l'annulation doit l'interrompre net.
	lim := rate.NewLimiter(rate.Limit(100_000), LimiterBurst)
	job := &Job{URL: srv.URL, Path: filepath.Join(t.TempDir(), "k.fret"), Size: 500_000, Segments: Plan(500_000, true, 2, 1), Limiter: lim}
	time.AfterFunc(300*time.Millisecond, cancel)
	err := NewClient("").Download(ctx, job)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("annulation : %v", err)
	}
	if r := job.Received(); r == 0 || r >= 500_000 {
		t.Errorf("progression après annulation = %d", r)
	}
}

func TestDownloadRateLimit(t *testing.T) {
	data := payload(t, 600_000)
	srv := rangeServer(t, data, nil)
	lim := rate.NewLimiter(rate.Limit(1_000_000), LimiterBurst) // 1 Mo/s
	job := &Job{URL: srv.URL, Path: filepath.Join(t.TempDir(), "l.fret"), Size: 600_000, Segments: Plan(600_000, true, 3, 1), Limiter: lim}
	start := time.Now()
	if err := NewClient("").Download(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	// 600 Ko à 1 Mo/s avec 256 Kio de rafale initiale : au moins ~0,3 s.
	if d := time.Since(start); d < 250*time.Millisecond {
		t.Errorf("gabarit non respecté : %s", d)
	}
}

func TestParseContentRange(t *testing.T) {
	cases := map[string][4]int64{
		"bytes 0-0/1234":    {0, 0, 1234, 1},
		"bytes 10-19/*":     {10, 19, -1, 1},
		"bytes 5-4/10":      {0, 0, 0, 0},
		"bytes 0-10/10":     {0, 0, 0, 0},
		"octets 0-1/2":      {0, 0, 0, 0},
		"bytes abc-def/100": {0, 0, 0, 0},
	}
	for in, want := range cases {
		s, e, tot, ok := parseContentRange(in)
		got := [4]int64{s, e, tot, 0}
		if ok {
			got[3] = 1
		}
		if got != want {
			t.Errorf("parseContentRange(%q) = %v, attendu %v", in, got, want)
		}
	}
}
