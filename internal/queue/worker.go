package queue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/store/db"
	"github.com/laidwin/fret/internal/transfer"
)

const workSuffix = ".fret" // fichier en cours de transport, renommé à la livraison

// work transporte un colis : sonde, préparation, transfert, contrôle à réception, livraison.
func (m *Manager) work(ctx context.Context, j *job) {
	var final string
	defer func() {
		m.mu.Lock()
		delete(m.jobs, j.fileID)
		if final != "" && m.reserved[final] == j.fileID {
			delete(m.reserved, final)
		}
		m.publishStateLocked()
		m.mu.Unlock()
		close(j.done)
		m.Wake()
	}()

	status := core.StatusResolving
	fail := func(err error) { m.handleFailure(ctx, j, status, err) }

	f, err := m.st.GetFile(ctx, j.fileID)
	if err != nil {
		fail(err)
		return
	}
	pkg, err := m.st.GetPackage(ctx, f.PackageID)
	if err != nil {
		fail(err)
		return
	}

	// 1. Résolution : transitaire, compte premium, mode gratuit ou lien direct.
	res, err := m.resolver.Resolve(ctx, f.Url, pkg.Password)
	if err != nil {
		fail(err)
		return
	}
	if res.Via != "" {
		_ = m.st.AddFileEvent(ctx, db.AddFileEventParams{
			FileID: f.ID, Status: string(core.StatusResolving), Message: "Débridé par " + res.Via, CreatedAt: m.now().Unix(),
		})
	}

	// 2. Sonde : taille, support des plages, nom proposé.
	info, err := m.opts.Client.Probe(ctx, res.URL)
	if err != nil {
		fail(err)
		return
	}
	if res.Direct && strings.HasPrefix(strings.ToLower(info.ContentType), "text/html") {
		// Un lien d'hébergeur sans plugin renvoie sa page web : la télécharger n'aurait pas de sens.
		fail(plugin.Errorf(plugin.ErrUnsupported, "ce lien mène à une page web, pas à un fichier : aucun transporteur ni transitaire ne le prend en charge"))
		return
	}
	if info.Size < 0 && res.Size > 0 {
		info.Size = res.Size
	}

	// 3. Nom et chemin de livraison : le nom du service d'abord, puis celui du serveur, puis celui du lien.
	name := SafeName(res.Filename)
	if name == "" {
		name = SafeName(info.Filename)
	}
	if name == "" {
		name = f.Name
	}
	if name == "" {
		name = "colis-" + core.ParcelNumber(f.ID)
	}
	f.Name = name
	final, err = m.finalPath(ctx, f)
	if err != nil {
		fail(transferPermanent(err))
		return
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		fail(transferPermanent(fmt.Errorf("création du dossier de l'entrepôt : %w", err)))
		return
	}
	if dup := m.reserve(final, j.fileID); dup != 0 {
		final = ""
		m.finish(ctx, j, status, core.StatusDuplicate, fmt.Sprintf("Déjà en transit sous %s", core.ParcelNumber(dup)), "")
		return
	}
	if fileExists(final) {
		m.finish(ctx, j, status, core.StatusDuplicate, "Déjà en entrepôt : "+name, "")
		return
	}
	now := m.now().Unix()
	if err := m.st.SetFileInfo(ctx, db.SetFileInfoParams{
		Name: name, Size: info.Size, Hoster: f.Hoster, Debrid: res.Via, ResolvedUrl: info.URL, UpdatedAt: now, ID: f.ID,
	}); err != nil {
		fail(err)
		return
	}

	// 4. Segments : reprise si l'état sauvegardé correspond encore au fichier distant.
	work := final + workSuffix
	segs, err := m.prepareSegments(ctx, f, info, work, res.MaxSegments)
	if err != nil {
		fail(err)
		return
	}

	// 5. Transport.
	if err := m.transition(ctx, f.ID, core.StatusDownloading, "En transit", update{}); err != nil {
		fail(err)
		return
	}
	status = core.StatusDownloading
	dl := &transfer.Job{URL: info.URL, Path: work, Size: info.Size, Segments: segs, Limiter: m.limiter}
	j.dl.Store(dl)
	err = m.opts.Client.Download(ctx, dl)
	m.persist(context.WithoutCancel(ctx), j)
	if err != nil {
		if transfer.KindOf(err) == transfer.KindRange && context.Cause(ctx) == nil {
			// Le serveur ne permet plus la reprise : on repartira de zéro.
			_ = m.st.DeleteSegments(ctx, f.ID)
			_ = os.Remove(work)
		}
		fail(err)
		return
	}

	// 6. Contrôle à réception, puis livraison dans l'entrepôt.
	if err := m.transition(ctx, f.ID, core.StatusVerifying, "Contrôle à réception", update{}); err != nil {
		fail(err)
		return
	}
	status = core.StatusVerifying
	stat, err := os.Stat(work)
	switch {
	case err != nil:
		m.finish(ctx, j, status, core.StatusCorrupted, "Colis introuvable à réception", err.Error())
		return
	case info.Size >= 0 && stat.Size() != info.Size:
		msg := fmt.Sprintf("Poids incorrect : %d octets reçus sur %d", stat.Size(), info.Size)
		m.finish(ctx, j, status, core.StatusCorrupted, "Colis endommagé", msg)
		return
	}
	if fileExists(final) {
		m.finish(ctx, j, status, core.StatusDuplicate, "Déjà en entrepôt : "+name, "")
		return
	}
	if err := os.Rename(work, final); err != nil {
		m.finish(ctx, j, status, core.StatusCorrupted, "Livraison impossible", err.Error())
		return
	}
	bg := context.WithoutCancel(ctx)
	_ = m.st.DeleteSegments(bg, f.ID)
	_ = m.st.SetFileReceived(bg, db.SetFileReceivedParams{Received: stat.Size(), UpdatedAt: m.now().Unix(), ID: f.ID})
	if info.Size < 0 {
		_ = m.st.SetFileInfo(bg, db.SetFileInfoParams{Name: name, Size: stat.Size(), Hoster: f.Hoster, Debrid: res.Via, ResolvedUrl: info.URL, UpdatedAt: m.now().Unix(), ID: f.ID})
	}
	m.finish(ctx, j, status, core.StatusFinished, "Livré dans l'entrepôt", "")
	m.log.Info("colis livré", "file", core.ParcelNumber(f.ID), "name", name, "size", stat.Size())
	m.signalUnpack(f.PackageID)
}

// reserve réserve un chemin de livraison ; renvoie le colis qui l'occupe déjà, ou 0.
func (m *Manager) reserve(path string, id int64) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if other, ok := m.reserved[path]; ok && other != id {
		return other
	}
	m.reserved[path] = id
	return 0
}

// prepareSegments reprend les segments sauvegardés s'ils sont encore valables, sinon en crée de nouveaux.
func (m *Manager) prepareSegments(ctx context.Context, f db.File, info transfer.Info, work string, maxByService int) ([]*transfer.Segment, error) {
	saved, err := m.st.ListSegments(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	if len(saved) > 0 && info.AcceptRanges && f.Size == info.Size && fileExists(work) {
		segs := make([]*transfer.Segment, len(saved))
		for i, s := range saved {
			segs[i] = transfer.NewSegment(s.Start, s.End, s.Received)
		}
		return segs, nil
	}

	m.mu.Lock()
	maxSegs := m.settings.Segments
	m.mu.Unlock()
	if maxByService > 0 {
		maxSegs = min(maxSegs, maxByService)
	}
	segs := transfer.Plan(info.Size, info.AcceptRanges, maxSegs, m.opts.MinSegmentSize)
	_ = os.Remove(work)
	err = m.st.Tx(ctx, func(q *db.Queries) error {
		if err := q.DeleteSegments(ctx, f.ID); err != nil {
			return err
		}
		for i, s := range segs {
			if err := q.InsertSegment(ctx, db.InsertSegmentParams{FileID: f.ID, Idx: int64(i), Start: s.Start, End: s.End}); err != nil {
				return err
			}
		}
		return q.SetFileReceived(ctx, db.SetFileReceivedParams{Received: 0, UpdatedAt: m.now().Unix(), ID: f.ID})
	})
	return segs, err
}

// handleFailure décide de la suite après une interruption : pause, retour au quai, retour expéditeur
// ou nouvel essai plus tard (avis de passage).
func (m *Manager) handleFailure(ctx context.Context, j *job, from core.Status, err error) {
	bg := context.WithoutCancel(ctx)
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, errDeleted):
		return
	case errors.Is(cause, errPaused):
		m.finish(ctx, j, from, core.StatusPaused, "Bloqué au quai", "")
		return
	case errors.Is(cause, errClosed):
		m.finish(ctx, j, from, core.StatusQueued, "Remis au quai : quai fermé", "")
		return
	case errors.Is(cause, errShutdown):
		m.finish(ctx, j, from, core.StatusQueued, "Remis au quai : arrêt de Fret", "")
		return
	}

	f, gerr := m.st.GetFile(bg, j.fileID)
	if gerr != nil {
		m.log.Error("échec d'un colis", "file", j.fileID, "err", err)
		return
	}

	// Erreurs des transporteurs et transitaires.
	var perr *plugin.Error
	if errors.As(err, &perr) {
		switch perr.Kind {
		case plugin.ErrOffline:
			m.finish(ctx, j, from, core.StatusOffline, "Retour expéditeur", err.Error())
			return
		case plugin.ErrWait:
			at := m.now().Add(max(perr.Wait, m.opts.MinWait))
			msg := fmt.Sprintf("Retenu en douane jusqu'à %s", at.Local().Format("15:04"))
			if terr := m.transition(bg, j.fileID, core.StatusWaiting, msg, update{Error: err.Error(), WaitUntil: at.Unix()}); terr != nil {
				m.log.Error("douane", "file", j.fileID, "err", terr)
			}
			return
		case plugin.ErrPassword:
			m.finish(ctx, j, from, core.StatusPaused, "Bloqué : mot de passe requis", err.Error())
			return
		case plugin.ErrPremium:
			m.finish(ctx, j, from, core.StatusPaused, "Bloqué : réservé aux abonnés", err.Error()+". Ajoute un compte premium ou un transitaire, puis débloque le colis.")
			return
		case plugin.ErrUnsupported, plugin.ErrPermanent, plugin.ErrAuth, plugin.ErrQuota:
			m.finish(ctx, j, from, core.StatusPaused, "Bloqué : intervention nécessaire", err.Error())
			return
		}
	}

	switch transfer.KindOf(err) {
	case transfer.KindOffline:
		m.finish(ctx, j, from, core.StatusOffline, "Retour expéditeur", err.Error())
	case transfer.KindPermanent:
		m.finish(ctx, j, from, core.StatusPaused, "Bloqué : intervention nécessaire", err.Error())
	default:
		attempts := f.Attempts + 1
		if attempts >= m.opts.MaxAttempts {
			msg := fmt.Sprintf("Abandon après %d tentatives", attempts)
			if terr := m.transition(bg, j.fileID, core.StatusPaused, msg, update{Error: err.Error(), Attempts: &attempts}); terr != nil {
				m.log.Error("abandon d'un colis", "file", j.fileID, "err", terr)
			}
			return
		}
		delay := m.opts.RetryBase << (attempts - 1)
		if delay <= 0 || delay > m.opts.RetryMax {
			delay = m.opts.RetryMax
		}
		delay = max(delay, plugin.WaitOf(err)) // un service qui demande de ralentir est écouté
		at := m.now().Add(delay)
		msg := fmt.Sprintf("Avis de passage : nouvel essai à %s", at.Local().Format("15:04:05"))
		if terr := m.transition(bg, j.fileID, core.StatusRetrying, msg, update{Error: err.Error(), Attempts: &attempts, WaitUntil: at.Unix()}); terr != nil {
			m.log.Error("nouvel essai d'un colis", "file", j.fileID, "err", terr)
		}
		m.log.Info("avis de passage", "file", core.ParcelNumber(j.fileID), "attempt", attempts, "retry_in", delay.Round(time.Second), "err", err)
	}
}

// finish applique un statut de fin de parcours (ou d'interruption) depuis le statut from.
func (m *Manager) finish(ctx context.Context, j *job, from, to core.Status, msg, errMsg string) {
	bg := context.WithoutCancel(ctx)
	u := update{Error: errMsg}
	if to == core.StatusQueued || to == core.StatusFinished {
		zero := int64(0)
		u.Attempts = &zero
	}
	// Verifying ne peut pas repasser à quai : une interruption pendant le contrôle le refera au redémarrage.
	if from == core.StatusVerifying && (to == core.StatusQueued || to == core.StatusPaused) {
		return
	}
	if err := m.transition(bg, j.fileID, to, msg, u); err != nil && !errors.Is(err, ErrNotFound) {
		m.log.Error("changement de statut", "file", j.fileID, "from", from, "to", to, "err", err)
	}
}

func transferPermanent(err error) error {
	return &transfer.Error{Kind: transfer.KindPermanent, Err: err}
}
