package queue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/store/db"
	"github.com/laidwin/fret/internal/unpack"
)

const unpackSettingsKey = "unpack.settings"

// UnpackSettings règlent le déballage des archives livrées.
type UnpackSettings struct {
	Auto           bool     `json:"auto"`           // déballer dès qu'une archive est complète
	DeleteArchives bool     `json:"deleteArchives"` // « Jeter les cartons » après un déballage réussi
	Passwords      []string `json:"passwords"`      // mots de passe essayés après celui de l'envoi
}

// DefaultUnpackSettings : déballage automatique, archives conservées.
var DefaultUnpackSettings = UnpackSettings{Auto: true, Passwords: []string{}}

// Validate borne la liste des mots de passe.
func (s UnpackSettings) Validate() error {
	if len(s.Passwords) > 50 {
		return &SettingsError{"50 mots de passe au maximum"}
	}
	for _, p := range s.Passwords {
		if len(p) > 200 {
			return &SettingsError{"un mot de passe est limité à 200 caractères"}
		}
	}
	return nil
}

// UnpackSettings renvoie les réglages de déballage.
func (m *Manager) UnpackSettings() UnpackSettings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.unpackSettings
}

// UpdateUnpackSettings enregistre les réglages de déballage. Activer le déballage automatique
// relance l'examen des envois déjà livrés.
func (m *Manager) UpdateUnpackSettings(ctx context.Context, s UnpackSettings) (UnpackSettings, error) {
	clean := s.Passwords[:0:0]
	for _, p := range s.Passwords {
		if p = strings.TrimSpace(p); p != "" {
			clean = append(clean, p)
		}
	}
	s.Passwords = clean
	if err := s.Validate(); err != nil {
		return UnpackSettings{}, err
	}
	if err := m.st.SaveJSON(ctx, unpackSettingsKey, s); err != nil {
		return UnpackSettings{}, err
	}
	m.mu.Lock()
	m.unpackSettings = s
	m.mu.Unlock()
	if s.Auto {
		m.scanUnpack(ctx)
	}
	return s, nil
}

// unpackRequest demande l'examen d'un envoi ; force passe outre le réglage automatique (relance manuelle).
type unpackRequest struct {
	pkgID int64
	force bool
}

// signalUnpack demande l'examen d'un envoi par le déballeur.
func (m *Manager) signalUnpack(pkgID int64) {
	select {
	case m.unpackQueue <- unpackRequest{pkgID: pkgID}:
	default:
		// File pleine : l'examen complet au prochain démarrage ou réglage rattrapera.
		m.log.Warn("file du déballage pleine", "package", pkgID)
	}
}

// scanUnpack signale tous les envois qui ont des livraisons pas encore déballées.
func (m *Manager) scanUnpack(ctx context.Context) {
	ids, err := m.st.ListUnpackCandidates(ctx)
	if err != nil {
		m.log.Error("examen du déballage", "err", err)
		return
	}
	for _, id := range ids {
		m.signalUnpack(id)
	}
}

// runUnpacker déballe les envois signalés, un à la fois, jusqu'à l'annulation de ctx.
func (m *Manager) runUnpacker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-m.unpackQueue:
			if !req.force && !m.UnpackSettings().Auto {
				continue
			}
			m.unpackPackage(ctx, req.pkgID)
		}
	}
}

// unpackPackage déballe les archives complètes d'un envoi.
func (m *Manager) unpackPackage(ctx context.Context, pkgID int64) {
	pkg, err := m.st.GetPackage(ctx, pkgID)
	if err != nil {
		return // envoi supprimé entre-temps
	}
	files, err := m.st.ListPackageFiles(ctx, pkgID)
	if err != nil {
		m.log.Error("déballage : lecture de l'envoi", "package", pkgID, "err", err)
		return
	}
	byName := map[string]db.File{}
	names := make([]string, 0, len(files))
	for _, f := range files {
		if f.Name == "" {
			continue
		}
		byName[f.Name] = f
		names = append(names, f.Name)
	}

	for _, set := range unpack.Detect(names) {
		vols := make([]db.File, 0, len(set.Volumes))
		ready := true
		for _, v := range set.Volumes {
			f := byName[v]
			// Tous les volumes doivent être livrés, pas encore déballés, sans échec précédent.
			if core.Status(f.Status) != core.StatusFinished || f.Unpacked != 0 || f.UnpackError != "" {
				ready = false
				break
			}
			vols = append(vols, f)
		}
		if !ready {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		m.unpackSet(ctx, pkg, set, vols)
	}
}

// unpackSet déballe une archive : essai des mots de passe, puis mise à jour de tous ses volumes.
func (m *Manager) unpackSet(ctx context.Context, pkg db.Package, set unpack.Set, vols []db.File) {
	bg := context.WithoutCancel(ctx)
	for _, f := range vols {
		if err := m.transition(bg, f.ID, core.StatusExtracting, "Déballage de "+set.Name, update{}); err != nil {
			m.log.Error("déballage : changement de statut", "file", f.ID, "err", err)
			return
		}
	}

	dir := filepath.Join(m.root, filepath.FromSlash(pkg.DestDir))
	settings := m.UnpackSettings()
	passwords := []string{pkg.Password}
	for _, p := range settings.Passwords {
		if p != pkg.Password {
			passwords = append(passwords, p)
		}
	}
	if pkg.Password != "" {
		passwords = append(passwords, "")
	}

	var (
		res unpack.Result
		err error
	)
	for _, pw := range passwords {
		res, err = unpack.Extract(ctx, set, dir, dir, pw, nil)
		if !errors.Is(err, unpack.ErrPassword) {
			break
		}
	}

	now := m.now().Unix()
	switch {
	case err == nil:
		msg := fmt.Sprintf("Déballé : %d fichier%s", res.Files, plural(res.Files))
		for _, f := range vols {
			_ = m.st.SetFileUnpack(bg, db.SetFileUnpackParams{Unpacked: 1, UpdatedAt: now, ID: f.ID})
			_ = m.transition(bg, f.ID, core.StatusFinished, msg, update{})
		}
		if settings.DeleteArchives {
			for _, f := range vols {
				if rerr := os.Remove(filepath.Join(dir, f.Name)); rerr == nil {
					_ = m.st.AddFileEvent(bg, db.AddFileEventParams{FileID: f.ID, Status: string(core.StatusFinished), Message: "Cartons jetés", CreatedAt: now})
				}
			}
		}
		m.log.Info("archive déballée", "archive", set.First, "files", res.Files, "bytes", res.Bytes)
	case ctx.Err() != nil:
		// Arrêt de Fret : la reprise au démarrage remettra les volumes « livrés » et relancera l'examen.
		return
	default:
		reason := unpackReason(err)
		to := core.StatusFinished
		if errors.Is(err, unpack.ErrCorrupt) {
			to = core.StatusCorrupted
		}
		for _, f := range vols {
			_ = m.st.SetFileUnpack(bg, db.SetFileUnpackParams{UnpackError: reason, UpdatedAt: now, ID: f.ID})
			_ = m.transition(bg, f.ID, to, "Déballage impossible", update{Error: reason})
		}
		m.log.Warn("déballage impossible", "archive", set.First, "err", err)
	}
}

func unpackReason(err error) string {
	switch {
	case errors.Is(err, unpack.ErrPassword):
		return "mot de passe manquant ou incorrect : renseigne-le puis relance le déballage"
	case errors.Is(err, unpack.ErrMissingVolume):
		return "volume manquant : " + err.Error()
	case errors.Is(err, unpack.ErrUnsupported):
		return err.Error()
	case errors.Is(err, unpack.ErrCorrupt):
		return "archive endommagée : " + err.Error()
	}
	return "déballage impossible : " + err.Error()
}

func plural(n int) string {
	if n > 1 {
		return "s"
	}
	return ""
}

// UnpackPackage relance le déballage d'un envoi, avec un nouveau mot de passe s'il est fourni.
func (m *Manager) UnpackPackage(ctx context.Context, id int64, password *string) error {
	if _, err := m.st.GetPackage(ctx, id); err != nil {
		return ErrNotFound
	}
	if password != nil {
		if len(*password) > 200 {
			return &InputError{"le mot de passe est limité à 200 caractères"}
		}
		if err := m.st.SetPackagePassword(ctx, db.SetPackagePasswordParams{Password: *password, ID: id}); err != nil {
			return err
		}
	}
	if err := m.st.ClearPackageUnpackErrors(ctx, id); err != nil {
		return err
	}
	// Les volumes jugés endommagés au déballage redeviennent « livrés » pour un nouvel essai.
	files, err := m.st.ListPackageFiles(ctx, id)
	if err != nil {
		return err
	}
	for _, f := range files {
		if core.Status(f.Status) == core.StatusCorrupted && f.Received > 0 && f.Received == f.Size {
			m.forceStatus(ctx, f, core.StatusFinished, "Nouvel essai de déballage")
			m.publishFile(ctx, f.ID)
		}
	}
	select {
	case m.unpackQueue <- unpackRequest{pkgID: id, force: true}:
	default:
		return &InputError{"le déballeur est occupé, réessaie dans un instant"}
	}
	return nil
}
