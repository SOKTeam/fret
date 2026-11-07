// Package queue est le quai : il fait partir les colis par les portes de quai, suit leur transport,
// les remet au quai en cas de souci et publie leur progression.
//
// L'état de référence est en base. Le gestionnaire garde en mémoire les transferts en cours (jobs)
// et sérialise tous les changements de statut pour respecter la machine à états de core.
package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/events"
	"github.com/laidwin/fret/internal/store"
	"github.com/laidwin/fret/internal/store/db"
	"github.com/laidwin/fret/internal/transfer"
)

// Types d'événements publiés sur le bus.
const (
	EventPackageUpdated = "package.updated" // PackageView
	EventPackageRemoved = "package.removed" // {id}
	EventFileUpdated    = "file.updated"    // FileView
	EventFileRemoved    = "file.removed"    // {id, packageId}
	EventState          = "queue.state"     // State
	EventProgress       = "progress"        // ProgressEvent
	EventReordered      = "queue.reordered" // {} : l'ordre des envois a changé, recharger le quai
)

// Raisons d'arrêt d'un transfert, transmises par context.Cause.
var (
	errPaused   = errors.New("mis de côté")
	errClosed   = errors.New("quai fermé")
	errShutdown = errors.New("arrêt de Fret")
	errDeleted  = errors.New("colis supprimé")
)

// Erreurs renvoyées à l'API.
var (
	ErrNotFound      = errors.New("introuvable")
	ErrInvalidAction = errors.New("action impossible dans cet état")
)

// Options configure le gestionnaire.
type Options struct {
	Store       *store.Store
	Bus         *events.Bus
	Log         *slog.Logger
	Client      *transfer.Client
	Resolver    Resolver // plugins et comptes ; liens directs si nil
	DownloadDir string   // racine de l'entrepôt

	MinSegmentSize   int64         // taille minimale d'un segment (défaut 8 Mio)
	MaxAttempts      int64         // tentatives avant abandon (défaut 5)
	RetryBase        time.Duration // premier délai avant nouvel essai, doublé ensuite (défaut 10 s)
	RetryMax         time.Duration // délai maximal (défaut 10 min)
	MinWait          time.Duration // douane : attente minimale avant une nouvelle présentation (défaut 30 s)
	ProgressInterval time.Duration // fréquence des événements de progression (défaut 250 ms)
	PersistInterval  time.Duration // fréquence de sauvegarde de la progression (défaut 3 s)
	Now              func() time.Time
}

// Manager est le quai.
type Manager struct {
	opts     Options
	resolver Resolver
	st       *store.Store
	bus      *events.Bus
	log      *slog.Logger
	root     string

	limiter *rate.Limiter
	wake    chan struct{}
	wg      sync.WaitGroup

	statusMu sync.Mutex // sérialise lecture-vérification-écriture des statuts

	unpackQueue chan unpackRequest

	mu             sync.Mutex
	settings       Settings
	unpackSettings UnpackSettings
	jobs           map[int64]*job
	reserved       map[string]int64 // chemins finaux réservés par un transfert en cours
	stopping       bool
	speed          int64
}

// job est un colis qui occupe une porte de quai.
type job struct {
	fileID int64
	hoster string
	cancel context.CancelCauseFunc
	done   chan struct{}
	dl     atomic.Pointer[transfer.Job]

	// progression, mise à jour par la boucle principale uniquement
	lastReceived int64
	speed        float64
}

// New crée le quai et charge ses réglages.
func New(ctx context.Context, o Options) (*Manager, error) {
	if o.MinSegmentSize <= 0 {
		o.MinSegmentSize = 8 << 20
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 5
	}
	if o.RetryBase <= 0 {
		o.RetryBase = 10 * time.Second
	}
	if o.RetryMax <= 0 {
		o.RetryMax = 10 * time.Minute
	}
	if o.MinWait <= 0 {
		o.MinWait = 30 * time.Second
	}
	if o.ProgressInterval <= 0 {
		o.ProgressInterval = 250 * time.Millisecond
	}
	if o.PersistInterval <= 0 {
		o.PersistInterval = 3 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	root, err := filepath.Abs(o.DownloadDir)
	if err != nil {
		return nil, err
	}
	s, err := loadSettings(ctx, o.Store.Queries)
	if err != nil {
		return nil, err
	}
	us := DefaultUnpackSettings
	if _, err := o.Store.LoadJSON(ctx, unpackSettingsKey, &us); err != nil {
		return nil, err
	}
	if us.Passwords == nil {
		us.Passwords = []string{}
	}
	m := &Manager{
		opts: o, st: o.Store, bus: o.Bus, log: o.Log, root: root, resolver: o.Resolver,
		unpackQueue: make(chan unpackRequest, 256), unpackSettings: us,
		limiter:  rate.NewLimiter(rate.Inf, transfer.LimiterBurst),
		wake:     make(chan struct{}, 1),
		settings: s,
		jobs:     make(map[int64]*job),
		reserved: make(map[string]int64),
	}
	if m.resolver == nil {
		m.resolver = directResolver{}
	}
	m.applyLimit(s.SpeedLimit)
	return m, nil
}

func (m *Manager) now() time.Time { return m.opts.Now() }

func (m *Manager) applyLimit(limit int64) {
	if limit <= 0 {
		m.limiter.SetLimit(rate.Inf)
		return
	}
	m.limiter.SetLimit(rate.Limit(limit))
	m.limiter.SetBurst(int(max(limit/4, transfer.LimiterBurst)))
}

// Wake demande à l'ordonnanceur de regarder s'il peut faire partir des colis.
func (m *Manager) Wake() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Run fait tourner le quai jusqu'à l'annulation de ctx, puis arrête proprement les transferts.
func (m *Manager) Run(ctx context.Context) error {
	if err := m.recoverState(ctx); err != nil {
		if ctx.Err() != nil {
			return nil // arrêt demandé pendant le démarrage
		}
		return fmt.Errorf("reprise de l'état du quai : %w", err)
	}

	// Déballeur : une archive à la fois, à côté des transferts. Il s'arrête avec le quai.
	unpackCtx, stopUnpack := context.WithCancel(ctx)
	unpackDone := make(chan struct{})
	go func() {
		m.runUnpacker(unpackCtx)
		close(unpackDone)
	}()
	defer func() {
		stopUnpack()
		<-unpackDone
	}()
	m.scanUnpack(ctx)

	tick := time.NewTicker(time.Second)
	progress := time.NewTicker(m.opts.ProgressInterval)
	persist := time.NewTicker(m.opts.PersistInterval)
	defer tick.Stop()
	defer progress.Stop()
	defer persist.Stop()

	m.schedule(ctx)
	for {
		select {
		case <-ctx.Done():
			m.shutdown()
			return nil
		case <-m.wake:
			m.schedule(ctx)
		case <-tick.C:
			m.releaseRetries(ctx)
			m.schedule(ctx)
		case <-progress.C:
			m.publishProgress()
		case <-persist.C:
			m.persistAll(ctx)
		}
	}
}

// recoverState remet au quai ce qui était en cours lors d'un arrêt ou d'un plantage.
func (m *Manager) recoverState(ctx context.Context) error {
	files, err := m.st.ListFilesByStatus(ctx, []string{
		string(core.StatusResolving), string(core.StatusWaiting), string(core.StatusDownloading),
		string(core.StatusVerifying), string(core.StatusExtracting),
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		switch core.Status(f.Status) {
		case core.StatusVerifying, core.StatusExtracting:
			if final, err := m.finalPath(ctx, f); err == nil && fileExists(final) {
				m.forceStatus(ctx, f, core.StatusFinished, "Livré (contrôle terminé après redémarrage)")
				continue
			}
		}
		m.forceStatus(ctx, f, core.StatusQueued, "Remis au quai après l'arrêt de Fret")
	}
	if len(files) > 0 {
		m.log.Info("colis remis au quai après redémarrage", "count", len(files))
	}
	return nil
}

// forceStatus écrit un statut sans vérifier la transition : réservé à la reprise au démarrage.
func (m *Manager) forceStatus(ctx context.Context, f db.File, to core.Status, msg string) {
	now := m.now().Unix()
	if err := m.st.SetFileStatus(ctx, db.SetFileStatusParams{
		Status: string(to), Error: "", Attempts: f.Attempts, WaitUntil: 0, UpdatedAt: now, ID: f.ID,
	}); err != nil {
		m.log.Error("reprise d'un colis", "file", f.ID, "err", err)
		return
	}
	_ = m.st.AddFileEvent(ctx, db.AddFileEventParams{FileID: f.ID, Status: string(to), Message: msg, CreatedAt: now})
}

// schedule fait partir les colis à quai tant qu'il reste des portes libres.
// Appelée uniquement depuis la boucle de Run : un seul ordonnancement à la fois.
// Règle de verrouillage : ne jamais appeler transition en tenant m.mu (elle le reprend pour publier).
func (m *Manager) schedule(ctx context.Context) {
	m.mu.Lock()
	free := m.settings.Slots - len(m.jobs)
	if m.stopping || !m.settings.Open || free <= 0 {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()

	// Plus de candidats que de portes libres : certains transporteurs limitent les départs simultanés
	// (1fichier sans abonnement : un seul), leurs colis attendent alors leur tour sans bloquer les autres.
	files, err := m.st.NextQueuedFiles(ctx, int64(free*4+20))
	if err != nil {
		m.log.Error("lecture du quai", "err", err)
		return
	}
	m.mu.Lock()
	perHoster := map[string]int{}
	for _, j := range m.jobs {
		perHoster[j.hoster]++
	}
	m.mu.Unlock()
	limits := map[string]int{}
	started := 0
	for _, f := range files {
		if started >= free {
			break
		}
		limit, known := limits[f.Hoster]
		if !known {
			limit = m.resolver.SlotLimit(ctx, f.Hoster)
			limits[f.Hoster] = limit
		}
		if limit > 0 && perHoster[f.Hoster] >= limit {
			continue
		}
		perHoster[f.Hoster]++
		// Le transfert est enregistré avant le changement de statut : une pause demandée entre les deux
		// annule son contexte, et le worker la traite dès son démarrage.
		jctx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
		j := &job{fileID: f.ID, hoster: f.Hoster, cancel: cancel, done: make(chan struct{}), lastReceived: f.Received}
		m.mu.Lock()
		m.jobs[f.ID] = j
		m.mu.Unlock()

		if err := m.transition(ctx, f.ID, core.StatusResolving, "Pris en charge", update{}); err != nil {
			m.log.Warn("départ d'un colis", "file", f.ID, "err", err)
			m.mu.Lock()
			delete(m.jobs, f.ID)
			m.mu.Unlock()
			cancel(nil)
			close(j.done)
			continue
		}
		m.wg.Go(func() { m.work(jctx, j) })
		started++
	}
	if started > 0 {
		m.mu.Lock()
		m.publishStateLocked()
		m.mu.Unlock()
	}
}

// releaseRetries remet au quai les avis de passage arrivés à échéance.
func (m *Manager) releaseRetries(ctx context.Context) {
	now := m.now().Unix()
	ids, err := m.st.ReleaseDueRetries(ctx, db.ReleaseDueRetriesParams{UpdatedAt: now, WaitUntil: now})
	if err != nil {
		m.log.Error("avis de passage", "err", err)
		return
	}
	for _, id := range ids {
		_ = m.st.AddFileEvent(ctx, db.AddFileEventParams{FileID: id, Status: string(core.StatusQueued), Message: "Nouvelle présentation", CreatedAt: now})
		m.publishFile(ctx, id)
	}
}

// shutdown arrête tous les transferts ; ils sauvegardent leur progression et repassent à quai.
func (m *Manager) shutdown() {
	m.mu.Lock()
	m.stopping = true
	for _, j := range m.jobs {
		j.cancel(errShutdown)
	}
	m.mu.Unlock()
	m.wg.Wait()
}

// update regroupe les champs modifiés avec un statut.
type update struct {
	Error     string
	Attempts  *int64
	WaitUntil int64
}

// transition change le statut d'un colis si la machine à états l'autorise, note l'étape dans
// l'historique et publie le colis à jour.
func (m *Manager) transition(ctx context.Context, id int64, to core.Status, msg string, u update) error {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()

	f, err := m.st.GetFile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := core.Transition(core.Status(f.Status), to); err != nil {
		return err
	}
	attempts := f.Attempts
	if u.Attempts != nil {
		attempts = *u.Attempts
	}
	now := m.now().Unix()
	err = m.st.Tx(ctx, func(q *db.Queries) error {
		if err := q.SetFileStatus(ctx, db.SetFileStatusParams{
			Status: string(to), Error: u.Error, Attempts: attempts, WaitUntil: u.WaitUntil, UpdatedAt: now, ID: id,
		}); err != nil {
			return err
		}
		return q.AddFileEvent(ctx, db.AddFileEventParams{FileID: id, Status: string(to), Message: msg, CreatedAt: now})
	})
	if err != nil {
		return err
	}
	m.publishFile(ctx, id)
	return nil
}

// publishFile publie l'état courant d'un colis, avec sa progression en mémoire s'il est en transit.
func (m *Manager) publishFile(ctx context.Context, id int64) {
	f, err := m.st.GetFile(ctx, id)
	if err != nil {
		return
	}
	m.bus.Publish(EventFileUpdated, m.liveFileView(f))
}

func (m *Manager) liveFileView(f db.File) FileView {
	v := fileView(f)
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, ok := m.jobs[f.ID]; ok {
		if dl := j.dl.Load(); dl != nil {
			v.Received = dl.Received()
		}
		v.Speed = int64(j.speed)
	}
	return v
}

func (m *Manager) publishStateLocked() {
	m.bus.Publish(EventState, State{Settings: m.settings, Active: len(m.jobs), Speed: m.speed})
}

// publishProgress calcule le débit de chaque transfert (moyenne glissante) et publie la progression.
func (m *Manager) publishProgress() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.jobs) == 0 {
		if m.speed != 0 {
			m.speed = 0
			m.bus.Publish(EventProgress, ProgressEvent{Files: []Progress{}})
		}
		return
	}
	dt := m.opts.ProgressInterval.Seconds()
	ev := ProgressEvent{Files: make([]Progress, 0, len(m.jobs))}
	for _, j := range m.jobs {
		dl := j.dl.Load()
		if dl == nil {
			continue
		}
		received := dl.Received()
		inst := float64(received-j.lastReceived) / dt
		j.lastReceived = received
		j.speed = 0.25*inst + 0.75*j.speed
		if j.speed < 1 {
			j.speed = 0
		}
		ev.Files = append(ev.Files, Progress{ID: j.fileID, Received: received, Size: dl.Size, Speed: int64(math.Round(j.speed))})
		ev.Speed += int64(math.Round(j.speed))
	}
	m.speed = ev.Speed
	if len(ev.Files) > 0 {
		m.bus.Publish(EventProgress, ev)
	}
}

// persistAll sauvegarde la progression de tous les transferts en cours.
func (m *Manager) persistAll(ctx context.Context) {
	m.mu.Lock()
	jobs := make([]*job, 0, len(m.jobs))
	for _, j := range m.jobs {
		jobs = append(jobs, j)
	}
	m.mu.Unlock()
	for _, j := range jobs {
		m.persist(ctx, j)
	}
}

func (m *Manager) persist(ctx context.Context, j *job) {
	dl := j.dl.Load()
	if dl == nil {
		return
	}
	now := m.now().Unix()
	err := m.st.Tx(ctx, func(q *db.Queries) error {
		for i, s := range dl.Segments {
			if err := q.SetSegmentReceived(ctx, db.SetSegmentReceivedParams{Received: s.Received(), FileID: j.fileID, Idx: int64(i)}); err != nil {
				return err
			}
		}
		return q.SetFileReceived(ctx, db.SetFileReceivedParams{Received: dl.Received(), UpdatedAt: now, ID: j.fileID})
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		m.log.Warn("sauvegarde de la progression", "file", j.fileID, "err", err)
	}
}

// finalPath renvoie le chemin de livraison d'un colis dans l'entrepôt.
func (m *Manager) finalPath(ctx context.Context, f db.File) (string, error) {
	if f.Name == "" {
		return "", errors.New("nom inconnu")
	}
	p, err := m.st.GetPackage(ctx, f.PackageID)
	if err != nil {
		return "", err
	}
	path := filepath.Join(m.root, filepath.FromSlash(p.DestDir), f.Name)
	if !within(m.root, path) {
		return "", errors.New("chemin hors de l'entrepôt")
	}
	return path, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
