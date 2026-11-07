package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

const (
	chunkSize = 64 << 10 // taille de lecture et de passage au gabarit
	// LimiterBurst est la rafale minimale d'un limiteur passé à Download (au moins un bloc de lecture).
	LimiterBurst = 4 * chunkSize
)

// Client télécharge en HTTP.
type Client struct {
	http      *http.Client
	userAgent string
	// StallTimeout interrompt un segment qui ne reçoit plus rien pendant cette durée.
	StallTimeout time.Duration
}

// NewClient crée un client avec des délais adaptés aux gros fichiers : pas de limite globale,
// mais une limite pour l'établissement de la connexion et pour l'arrivée des en-têtes.
func NewClient(userAgent string) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 30 * time.Second
	tr.MaxIdleConnsPerHost = 16
	tr.DialContext = (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return &Client{
		http:         &http.Client{Transport: tr},
		userAgent:    userAgent,
		StallTimeout: 60 * time.Second,
	}
}

func (c *Client) newRequest(ctx context.Context, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, permanent(fmt.Errorf("lien invalide : %w", err))
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	// Pas de compression : les tailles et les plages doivent porter sur les octets du fichier.
	req.Header.Set("Accept-Encoding", "identity")
	return req, nil
}

// Segment est une plage d'octets [Start, End] (End inclus) dont Received octets sont déjà écrits.
// End vaut -1 pour un flux de taille inconnue, téléchargé d'un seul tenant.
type Segment struct {
	Start, End int64
	received   atomic.Int64
}

// NewSegment crée un segment avec sa progression initiale.
func NewSegment(start, end, received int64) *Segment {
	s := &Segment{Start: start, End: end}
	s.received.Store(received)
	return s
}

// Received renvoie le nombre d'octets écrits pour ce segment.
func (s *Segment) Received() int64 { return s.received.Load() }

// Len renvoie la taille du segment, ou -1 si elle est inconnue.
func (s *Segment) Len() int64 {
	if s.End < 0 {
		return -1
	}
	return s.End - s.Start + 1
}

// Done indique si le segment est complet.
func (s *Segment) Done() bool {
	return s.End >= 0 && s.Received() >= s.Len()
}

// Plan découpe un fichier en segments. Sans support des plages ou sans taille, un seul flux.
// Les petits fichiers ne sont pas découpés : en dessous de minSegment octets par segment, ce n'est pas utile.
func Plan(size int64, acceptRanges bool, maxSegments int, minSegment int64) []*Segment {
	if size < 0 {
		return []*Segment{NewSegment(0, -1, 0)}
	}
	if size == 0 {
		return []*Segment{NewSegment(0, -1, 0)}
	}
	n := int64(1)
	if acceptRanges && maxSegments > 1 && minSegment > 0 {
		n = min(int64(maxSegments), size/minSegment)
		n = max(n, 1)
	}
	segs := make([]*Segment, 0, n)
	part := size / n
	for i := range n {
		start := i * part
		end := start + part - 1
		if i == n-1 {
			end = size - 1
		}
		segs = append(segs, NewSegment(start, end, 0))
	}
	return segs
}

// Job décrit un téléchargement vers path.
type Job struct {
	URL      string
	Path     string // fichier de travail (.fret), créé ou repris
	Size     int64  // -1 si inconnue
	Segments []*Segment
	Limiter  *rate.Limiter // gabarit partagé, rafale ≥ LimiterBurst ; nil = pas de limite
}

// Received renvoie le total des octets écrits.
func (j *Job) Received() int64 {
	var n int64
	for _, s := range j.Segments {
		n += s.Received()
	}
	return n
}

// Download télécharge les segments inachevés en parallèle et écrit chacun à sa place dans Path.
// En cas d'erreur, les segments gardent leur progression : un nouvel appel reprend là où ils en étaient
// (sauf flux de taille inconnue, qui repart de zéro).
func (c *Client) Download(ctx context.Context, job *Job) error {
	f, err := os.OpenFile(job.Path, os.O_RDWR|os.O_CREATE, 0o640) //nolint:gosec // chemin construit par le quai dans l'entrepôt
	if err != nil {
		return permanent(fmt.Errorf("ouverture du fichier : %w", err))
	}
	defer f.Close()

	if job.Size > 0 {
		// Préallocation : l'espace est réservé d'emblée et chaque segment écrit à sa place.
		if info, err := f.Stat(); err == nil && info.Size() != job.Size {
			if err := f.Truncate(job.Size); err != nil {
				return permanent(fmt.Errorf("réservation de l'espace disque : %w", err))
			}
		}
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var wg sync.WaitGroup
	for _, seg := range job.Segments {
		if seg.Done() {
			continue
		}
		if seg.End < 0 {
			// Flux sans plage : impossible de reprendre, on repart du début.
			seg.received.Store(0)
			if err := f.Truncate(0); err != nil {
				return permanent(fmt.Errorf("remise à zéro du fichier : %w", err))
			}
		}
		wg.Go(func() {
			if err := c.fetchSegment(ctx, job, f, seg); err != nil {
				cancel(err) // un segment en échec arrête les autres
			}
		})
	}
	wg.Wait()

	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, s := range job.Segments {
		if s.End >= 0 && !s.Done() {
			return temporary(errors.New("transfert incomplet"))
		}
	}
	if err := f.Sync(); err != nil {
		return permanent(fmt.Errorf("écriture sur disque : %w", err))
	}
	return nil
}

func (c *Client) fetchSegment(ctx context.Context, job *Job, f *os.File, seg *Segment) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	req, err := c.newRequest(ctx, job.URL)
	if err != nil {
		return err
	}
	from := seg.Start + seg.Received()
	ranged := seg.End >= 0 && (from > 0 || seg.End < job.Size-1)
	if ranged {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, seg.End))
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		return temporary(fmt.Errorf("connexion : %w", err))
	}
	defer drainClose(resp)
	if err := statusError(resp); err != nil {
		return err
	}

	switch {
	case ranged && resp.StatusCode == http.StatusPartialContent:
		start, end, _, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != from || end != seg.End {
			return &Error{Kind: KindRange, Err: errors.New("le serveur a renvoyé une autre plage que celle demandée")}
		}
	case ranged:
		// Le serveur ignore la plage : écrire ce flux à cet endroit corromprait le fichier.
		return &Error{Kind: KindRange, Err: errors.New("le serveur ne permet plus la reprise")}
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent:
		return permanent(fmt.Errorf("réponse inattendue du serveur : %s", resp.Status))
	}

	// Surveillance : un segment muet trop longtemps est interrompu pour être relancé.
	stall := time.AfterFunc(c.StallTimeout, func() {
		cancel(temporary(errors.New("transfert bloqué : plus rien ne passe")))
	})
	defer stall.Stop()

	buf := make([]byte, chunkSize)
	off := from
	for {
		want := len(buf)
		if seg.End >= 0 {
			left := seg.End - off + 1
			if left <= 0 {
				return nil
			}
			want = int(min(int64(want), left))
		}
		if job.Limiter != nil {
			if err := job.Limiter.WaitN(ctx, want); err != nil {
				if cause := context.Cause(ctx); cause != nil {
					return cause
				}
				return err
			}
		}
		n, rerr := resp.Body.Read(buf[:want])
		if n > 0 {
			stall.Reset(c.StallTimeout)
			if _, err := f.WriteAt(buf[:n], off); err != nil {
				return permanent(fmt.Errorf("écriture sur disque : %w", err))
			}
			off += int64(n)
			seg.received.Add(int64(n))
		}
		if errors.Is(rerr, io.EOF) {
			if seg.End >= 0 && off <= seg.End {
				return temporary(errors.New("connexion coupée avant la fin du segment"))
			}
			return nil
		}
		if rerr != nil {
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			return temporary(fmt.Errorf("lecture : %w", rerr))
		}
	}
}

// drainClose vide un peu le corps pour réutiliser la connexion, puis le ferme.
func drainClose(resp *http.Response) {
	_, _ = io.CopyN(io.Discard, resp.Body, 4<<10)
	_ = resp.Body.Close()
}
