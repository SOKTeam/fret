package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/store/db"
	"github.com/laidwin/fret/internal/transfer"
)

// MaxLinks est le nombre maximal de liens dans un envoi.
const MaxLinks = 1000

// InputError signale une saisie invalide (lien, dossier, priorité…).
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

// NewPackage décrit un nouvel envoi.
type NewPackage struct {
	Name     string        `json:"name"`
	Links    []string      `json:"links"` // une entrée peut contenir plusieurs liens séparés par des espaces ou des retours à la ligne
	Dir      string        `json:"dir"`
	Priority core.Priority `json:"priority"`
	Password string        `json:"password"` // mot de passe des liens protégés et des archives
	Hold     bool          `json:"-"`        // collecte : colis bloqués jusqu'à confirmation
	Source   string        `json:"-"`        // origine de l'envoi ("collecte"…)
}

// ParseLinks extrait les liens http(s) d'un texte collé, sans doublons, dans l'ordre.
// Renvoie aussi le nombre de fragments ignorés (pas des liens http/https).
func ParseLinks(inputs []string) (links []string, ignored int) {
	seen := map[string]bool{}
	for _, in := range inputs {
		for _, tok := range strings.Fields(in) {
			u, err := url.Parse(tok)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				ignored++
				continue
			}
			u.Fragment = ""
			s := u.String()
			if !seen[s] {
				seen[s] = true
				links = append(links, s)
			}
		}
	}
	return links, ignored
}

// AddPackage crée un envoi et ses colis, puis réveille le quai.
// Un lien déjà au quai ou déjà livré devient un colis « Déjà en entrepôt ».
func (m *Manager) AddPackage(ctx context.Context, in NewPackage) (PackageView, error) {
	links, _ := ParseLinks(in.Links)
	if len(links) == 0 {
		return PackageView{}, &InputError{"aucun lien http ou https dans l'envoi"}
	}
	if len(links) > MaxLinks {
		return PackageView{}, &InputError{fmt.Sprintf("un envoi est limité à %d liens", MaxLinks)}
	}
	dir, err := SafeSubdir(in.Dir)
	if err != nil {
		return PackageView{}, &InputError{"dossier de l'entrepôt invalide : pas de « .. » ni de chemin absolu"}
	}
	if in.Priority == "" {
		in.Priority = core.PriorityStandard
	}
	if !in.Priority.Valid() {
		return PackageView{}, &InputError{"priorité inconnue"}
	}
	name := strings.TrimSpace(in.Name)
	if len([]rune(name)) > 120 {
		return PackageView{}, &InputError{"le nom de l'envoi est limité à 120 caractères"}
	}
	if name == "" {
		name = defaultPackageName(links)
	}
	if len(in.Password) > 200 {
		return PackageView{}, &InputError{"le mot de passe est limité à 200 caractères"}
	}

	now := m.now().Unix()
	var pkgID int64
	err = m.st.Tx(ctx, func(q *db.Queries) error {
		p, err := q.CreatePackage(ctx, db.CreatePackageParams{
			Name: name, DestDir: dir, Priority: string(in.Priority), Password: in.Password,
			Held: boolInt(in.Hold), Source: in.Source, CreatedAt: now,
		})
		if err != nil {
			return err
		}
		pkgID = p.ID
		for i, link := range links {
			status, msg, errMsg := core.StatusQueued, "Enregistré au quai", ""
			if in.Hold {
				status, msg = core.StatusPaused, "Collecté : en attente de confirmation"
			}
			if other, err := q.FindActiveFileByURL(ctx, link); err == nil {
				status, msg = core.StatusDuplicate, "Déjà au quai sous "+core.ParcelNumber(other)
				errMsg = msg
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			f, err := q.CreateFile(ctx, db.CreateFileParams{
				PackageID: p.ID, Url: link, Name: SafeName(transfer.FilenameFromURL(link)),
				Status: string(status), Error: errMsg, Position: int64(i), CreatedAt: now, UpdatedAt: now,
			})
			if err != nil {
				return err
			}
			if err := q.SetFileInfo(ctx, db.SetFileInfoParams{
				Name: f.Name, Size: -1, Hoster: m.resolver.HosterOf(link), UpdatedAt: now, ID: f.ID,
			}); err != nil {
				return err
			}
			if err := q.AddFileEvent(ctx, db.AddFileEventParams{FileID: f.ID, Status: string(status), Message: msg, CreatedAt: now}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return PackageView{}, err
	}
	v, err := m.packageWithFiles(ctx, pkgID)
	if err != nil {
		return PackageView{}, err
	}
	m.bus.Publish(EventPackageUpdated, v)
	m.Wake()
	return v, nil
}

func defaultPackageName(links []string) string {
	if len(links) == 1 {
		if n := SafeName(transfer.FilenameFromURL(links[0])); n != "" {
			return n
		}
		return hostOf(links[0])
	}
	return fmt.Sprintf("Envoi de %d colis", len(links))
}

// Snapshot renvoie l'état complet du quai.
func (m *Manager) Snapshot(ctx context.Context) (Snapshot, error) {
	pkgs, err := m.st.ListPackages(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	files, err := m.st.ListFiles(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	byPkg := make(map[int64][]FileView)
	for _, f := range files {
		byPkg[f.PackageID] = append(byPkg[f.PackageID], m.liveFileView(f))
	}
	out := Snapshot{State: m.State(), Packages: make([]PackageView, 0, len(pkgs))}
	for _, p := range pkgs {
		v := packageView(p)
		if fs := byPkg[p.ID]; fs != nil {
			v.Files = fs
		}
		out.Packages = append(out.Packages, v)
	}
	return out, nil
}

// State renvoie l'état global du quai.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return State{Settings: m.settings, Active: len(m.jobs), Speed: m.speed}
}

func (m *Manager) packageWithFiles(ctx context.Context, id int64) (PackageView, error) {
	p, err := m.st.GetPackage(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return PackageView{}, ErrNotFound
	}
	if err != nil {
		return PackageView{}, err
	}
	files, err := m.st.ListPackageFiles(ctx, id)
	if err != nil {
		return PackageView{}, err
	}
	v := packageView(p)
	for _, f := range files {
		v.Files = append(v.Files, m.liveFileView(f))
	}
	return v, nil
}

// Detail renvoie le détail d'un colis.
func (m *Manager) Detail(ctx context.Context, id int64) (FileDetail, error) {
	f, err := m.st.GetFile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return FileDetail{}, ErrNotFound
	}
	if err != nil {
		return FileDetail{}, err
	}
	p, err := m.st.GetPackage(ctx, f.PackageID)
	if err != nil {
		return FileDetail{}, err
	}
	segs, err := m.st.ListSegments(ctx, id)
	if err != nil {
		return FileDetail{}, err
	}
	evs, err := m.st.ListFileEvents(ctx, id)
	if err != nil {
		return FileDetail{}, err
	}
	d := FileDetail{File: m.liveFileView(f), Package: packageView(p), Segments: []SegmentView{}, History: []EventView{}}

	// Progression des segments : en mémoire si le colis est en transit, sinon telle que sauvegardée.
	var live []*transfer.Segment
	m.mu.Lock()
	if j, ok := m.jobs[id]; ok {
		if dl := j.dl.Load(); dl != nil {
			live = dl.Segments
		}
	}
	m.mu.Unlock()
	for i, s := range segs {
		received := s.Received
		if i < len(live) {
			received = live[i].Received()
		}
		d.Segments = append(d.Segments, SegmentView{Index: s.Idx, Start: s.Start, End: s.End, Received: received})
	}
	for _, e := range evs {
		d.History = append(d.History, EventView{Status: core.Status(e.Status), Message: e.Message, At: unix(e.CreatedAt)})
	}
	return d, nil
}

// PauseFile met un colis de côté (« Bloqué au quai »). En transit, son transfert s'arrête et garde sa progression.
func (m *Manager) PauseFile(ctx context.Context, id int64) error {
	if m.cancelJob(id, errPaused) {
		return nil
	}
	f, err := m.getFile(ctx, id)
	if err != nil {
		return err
	}
	switch core.Status(f.Status) {
	case core.StatusQueued, core.StatusRetrying, core.StatusWaiting:
		return m.transition(ctx, id, core.StatusPaused, "Bloqué au quai", update{})
	case core.StatusPaused:
		return nil
	}
	return ErrInvalidAction
}

// ResumeFile remet un colis au quai : reprise après pause, ou renvoi d'un retour expéditeur,
// d'un colis endommagé ou d'un doublon.
func (m *Manager) ResumeFile(ctx context.Context, id int64) error {
	f, err := m.getFile(ctx, id)
	if err != nil {
		return err
	}
	var msg string
	switch core.Status(f.Status) {
	case core.StatusPaused:
		msg = "Débloqué, retour au quai"
	case core.StatusRetrying, core.StatusWaiting:
		msg = "Nouvelle présentation demandée"
	case core.StatusOffline, core.StatusCorrupted, core.StatusDuplicate:
		msg = "Renvoyé au quai"
		if core.Status(f.Status) == core.StatusCorrupted {
			_ = m.st.DeleteSegments(ctx, id)
		}
	case core.StatusQueued:
		return nil
	default:
		return ErrInvalidAction
	}
	zero := int64(0)
	if err := m.transition(ctx, id, core.StatusQueued, msg, update{Attempts: &zero}); err != nil {
		return err
	}
	m.Wake()
	return nil
}

// DeleteFile retire un colis du quai et supprime son fichier en cours de transport.
// Un colis livré reste dans l'entrepôt. Un envoi vidé de ses colis est supprimé.
func (m *Manager) DeleteFile(ctx context.Context, id int64) error {
	f, err := m.getFile(ctx, id)
	if err != nil {
		return err
	}
	m.stopJob(id, errDeleted)
	if core.Status(f.Status) != core.StatusFinished {
		if final, err := m.finalPath(ctx, f); err == nil {
			_ = os.Remove(final + workSuffix)
		}
	}
	m.statusMu.Lock()
	err = m.st.DeleteFile(ctx, id)
	m.statusMu.Unlock()
	if err != nil {
		return err
	}
	m.bus.Publish(EventFileRemoved, map[string]int64{"id": id, "packageId": f.PackageID})

	rest, err := m.st.ListPackageFiles(ctx, f.PackageID)
	if err == nil && len(rest) == 0 {
		return m.deletePackageRow(ctx, f.PackageID)
	}
	return nil
}

// ConfirmPackage fait partir un envoi collecté : ses colis passent à quai.
func (m *Manager) ConfirmPackage(ctx context.Context, id int64) error {
	p, err := m.st.GetPackage(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if p.Held == 0 {
		return nil
	}
	if err := m.st.SetPackageHeld(ctx, db.SetPackageHeldParams{Held: 0, ID: id}); err != nil {
		return err
	}
	if err := m.ResumePackage(ctx, id); err != nil {
		return err
	}
	v, err := m.packageWithFiles(ctx, id)
	if err == nil {
		m.bus.Publish(EventPackageUpdated, v)
	}
	return nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// PausePackage met de côté tous les colis d'un envoi qui peuvent l'être.
func (m *Manager) PausePackage(ctx context.Context, id int64) error {
	return m.eachFile(ctx, id, func(f db.File) error {
		if err := m.PauseFile(ctx, f.ID); err != nil && !errors.Is(err, ErrInvalidAction) {
			return err
		}
		return nil
	})
}

// ResumePackage remet au quai les colis bloqués d'un envoi.
func (m *Manager) ResumePackage(ctx context.Context, id int64) error {
	return m.eachFile(ctx, id, func(f db.File) error {
		if core.Status(f.Status) != core.StatusPaused {
			return nil
		}
		return m.ResumeFile(ctx, f.ID)
	})
}

// DeletePackage supprime un envoi et tous ses colis.
func (m *Manager) DeletePackage(ctx context.Context, id int64) error {
	if err := m.eachFile(ctx, id, func(f db.File) error {
		m.stopJob(f.ID, errDeleted)
		if core.Status(f.Status) != core.StatusFinished {
			if final, err := m.finalPath(ctx, f); err == nil {
				_ = os.Remove(final + workSuffix)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return m.deletePackageRow(ctx, id)
}

func (m *Manager) deletePackageRow(ctx context.Context, id int64) error {
	m.statusMu.Lock()
	err := m.st.DeletePackage(ctx, id)
	m.statusMu.Unlock()
	if err != nil {
		return err
	}
	m.bus.Publish(EventPackageRemoved, map[string]int64{"id": id})
	return nil
}

// PackageUpdate modifie un envoi ; les champs nil sont inchangés.
type PackageUpdate struct {
	Name     *string        `json:"name"`
	Priority *core.Priority `json:"priority"`
	Position *int           `json:"position"` // nouvelle place au quai, à partir de 0
}

// UpdatePackage renomme, change la priorité ou déplace un envoi au quai.
func (m *Manager) UpdatePackage(ctx context.Context, id int64, u PackageUpdate) (PackageView, error) {
	p, err := m.st.GetPackage(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return PackageView{}, ErrNotFound
	}
	if err != nil {
		return PackageView{}, err
	}
	if u.Name != nil {
		name := strings.TrimSpace(*u.Name)
		if name == "" || len([]rune(name)) > 120 {
			return PackageView{}, &InputError{"le nom de l'envoi doit faire entre 1 et 120 caractères"}
		}
		p.Name = name
	}
	if u.Priority != nil {
		if !u.Priority.Valid() {
			return PackageView{}, &InputError{"priorité inconnue"}
		}
		p.Priority = string(*u.Priority)
	}
	err = m.st.Tx(ctx, func(q *db.Queries) error {
		if err := q.UpdatePackage(ctx, db.UpdatePackageParams{Name: p.Name, Priority: p.Priority, ID: id}); err != nil {
			return err
		}
		if u.Position == nil {
			return nil
		}
		// Renumérotation complète : l'envoi prend la place demandée, les autres se décalent.
		all, err := q.ListPackages(ctx)
		if err != nil {
			return err
		}
		order := make([]int64, 0, len(all))
		for _, o := range all {
			if o.ID != id {
				order = append(order, o.ID)
			}
		}
		pos := min(max(*u.Position, 0), len(order))
		order = append(order[:pos], append([]int64{id}, order[pos:]...)...)
		for i, pid := range order {
			if err := q.SetPackagePosition(ctx, db.SetPackagePositionParams{Position: int64(i + 1), ID: pid}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return PackageView{}, err
	}
	v, err := m.packageWithFiles(ctx, id)
	if err != nil {
		return PackageView{}, err
	}
	m.bus.Publish(EventPackageUpdated, v)
	if u.Position != nil {
		// Les positions des autres envois ont changé : l'interface recharge le quai.
		m.bus.Publish(EventReordered, struct{}{})
	}
	m.Wake()
	return v, nil
}

// UpdateSettings modifie les réglages du quai et les applique immédiatement.
// Fermer le quai remet à quai les colis en transit (leur progression est gardée).
func (m *Manager) UpdateSettings(ctx context.Context, s Settings) (Settings, error) {
	if err := s.Validate(); err != nil {
		return Settings{}, err
	}
	if err := saveSettings(ctx, m.st.Queries, s, m.now().Unix()); err != nil {
		return Settings{}, err
	}
	m.mu.Lock()
	wasOpen := m.settings.Open
	m.settings = s
	m.applyLimit(s.SpeedLimit)
	if wasOpen && !s.Open {
		for _, j := range m.jobs {
			j.cancel(errClosed)
		}
	}
	m.publishStateLocked()
	m.mu.Unlock()
	m.Wake()
	return s, nil
}

// Settings renvoie les réglages courants.
func (m *Manager) Settings() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings
}

func (m *Manager) getFile(ctx context.Context, id int64) (db.File, error) {
	f, err := m.st.GetFile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.File{}, ErrNotFound
	}
	return f, err
}

func (m *Manager) eachFile(ctx context.Context, pkgID int64, fn func(db.File) error) error {
	if _, err := m.st.GetPackage(ctx, pkgID); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	files, err := m.st.ListPackageFiles(ctx, pkgID)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}

// cancelJob arrête le transfert d'un colis s'il est en cours ; renvoie false sinon.
func (m *Manager) cancelJob(id int64, cause error) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if ok {
		j.cancel(cause)
	}
	return ok
}

// stopJob arrête le transfert d'un colis et attend la fin de son worker.
func (m *Manager) stopJob(id int64, cause error) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok {
		return
	}
	j.cancel(cause)
	<-j.done
}
