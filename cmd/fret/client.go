package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/queue"
)

// apiClient parle à un Fret en marche : FRET_URL (défaut http://localhost:8080) et FRET_TOKEN (jeton d'API).
type apiClient struct {
	base  string
	token string
	http  *http.Client
}

func newAPIClient() *apiClient {
	base := strings.TrimRight(os.Getenv("FRET_URL"), "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	return &apiClient{base: base, token: os.Getenv("FRET_TOKEN"), http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *apiClient) do(method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+"/api/v1"+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("aucune réponse de Fret sur %s (FRET_URL) : %w", c.base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if resp.StatusCode == http.StatusUnauthorized {
			return errors.New("accès refusé : crée un jeton dans Réglages › Jetons d'API puis exporte FRET_TOKEN")
		}
		if e.Error.Message != "" {
			return errors.New(e.Error.Message)
		}
		return fmt.Errorf("erreur %s", resp.Status)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// cmdAdd : fret add [options] <lien>… (ou « - » pour lire les liens sur l'entrée standard).
func cmdAdd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("name", "", "nom de l'envoi")
	dir := fs.String("dir", "", "sous-dossier de l'entrepôt")
	priority := fs.String("priority", "standard", "priorité : express | standard | night")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage : fret add [options] <lien>…   (« - » lit les liens sur l'entrée standard)")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	links := fs.Args()
	if len(links) == 1 && links[0] == "-" {
		links = nil
		sc := bufio.NewScanner(stdin)
		for sc.Scan() {
			links = append(links, sc.Text())
		}
	}
	if len(links) == 0 {
		fs.Usage()
		return 2
	}

	var pkg queue.PackageView
	err := newAPIClient().do(http.MethodPost, "/packages", queue.NewPackage{
		Name: *name, Links: links, Dir: *dir, Priority: core.Priority(*priority),
	}, &pkg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	fmt.Fprintf(stdout, "Envoi « %s » : %d colis\n", pkg.Name, len(pkg.Files))
	for _, f := range pkg.Files {
		note := "à quai"
		if f.Status == core.StatusDuplicate {
			note = strings.ToLower(f.Error)
		}
		fmt.Fprintf(stdout, "  %s  %s  (%s)\n", f.Number, f.Name, note)
	}
	return 0
}

// statusLabels reprend les libellés de docs/brand/DIRECTION.md.
var statusLabels = map[core.Status]string{
	core.StatusQueued:      "À quai",
	core.StatusResolving:   "Chez le transitaire",
	core.StatusWaiting:     "Retenu en douane",
	core.StatusDownloading: "En transit",
	core.StatusRetrying:    "Avis de passage",
	core.StatusPaused:      "Bloqué au quai",
	core.StatusVerifying:   "Contrôle à réception",
	core.StatusExtracting:  "Déballage",
	core.StatusFinished:    "Livré",
	core.StatusOffline:     "Retour expéditeur",
	core.StatusCorrupted:   "Colis endommagé",
	core.StatusDuplicate:   "Déjà en entrepôt",
}

// cmdStatus : fret status - état du quai et des colis.
func cmdStatus(stdout, stderr io.Writer) int {
	var snap queue.Snapshot
	if err := newAPIClient().do(http.MethodGet, "/queue", nil, &snap); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	st := snap.State
	open := "OUVERT"
	if !st.Settings.Open {
		open = "FERMÉ"
	}
	limit := "illimité"
	if st.Settings.SpeedLimit > 0 {
		limit = humanBytes(st.Settings.SpeedLimit) + "/s"
	}
	fmt.Fprintf(stdout, "QUAI %s · portes %d/%d · %s/s · gabarit %s\n\n",
		open, st.Active, st.Settings.Slots, humanBytes(st.Speed), limit)

	if len(snap.Packages) == 0 {
		fmt.Fprintln(stdout, "Quai vide.")
		return 0
	}
	// Largeurs calculées en caractères (et non en octets) pour que les accents n'en décalent pas.
	type row struct{ number, status, progress, size, name string }
	var rows [][]row
	w := row{}
	for _, p := range snap.Packages {
		var rs []row
		for _, f := range p.Files {
			progress := "-"
			if f.Size > 0 {
				progress = fmt.Sprintf("%.0f %%", float64(f.Received)*100/float64(f.Size))
			}
			r := row{f.Number, statusLabels[f.Status], progress, sizeLabel(f.Size), f.Name}
			w.number = longest(w.number, r.number)
			w.status = longest(w.status, r.status)
			w.progress = longest(w.progress, r.progress)
			w.size = longest(w.size, r.size)
			rs = append(rs, r)
		}
		rows = append(rows, rs)
	}
	for i, p := range snap.Packages {
		fmt.Fprintln(stdout, p.Name)
		for _, r := range rows[i] {
			fmt.Fprintf(stdout, "  %s  %s  %s  %s  %s\n",
				pad(r.number, w.number), pad(r.status, w.status), padLeft(r.progress, w.progress), padLeft(r.size, w.size), r.name)
		}
	}
	return 0
}

func longest(a, b string) string {
	if utf8.RuneCountInString(b) > utf8.RuneCountInString(a) {
		return b
	}
	return a
}

func pad(s, width string) string {
	return s + strings.Repeat(" ", utf8.RuneCountInString(width)-utf8.RuneCountInString(s))
}

func padLeft(s, width string) string {
	return strings.Repeat(" ", utf8.RuneCountInString(width)-utf8.RuneCountInString(s)) + s
}

func sizeLabel(n int64) string {
	if n < 0 {
		return "?"
	}
	return humanBytes(n)
}

// humanBytes formate une taille en unités décimales françaises : « 1,4 Go ».
func humanBytes(n int64) string {
	units := []string{"o", "Ko", "Mo", "Go", "To"}
	v := float64(n)
	i := 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[0])
	}
	return strings.Replace(fmt.Sprintf("%.1f %s", v, units[i]), ".", ",", 1)
}
