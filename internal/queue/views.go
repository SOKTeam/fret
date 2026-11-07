package queue

import (
	"time"

	"github.com/laidwin/fret/internal/core"
	"github.com/laidwin/fret/internal/store/db"
)

// FileView est un colis tel que l'API le présente.
type FileView struct {
	ID          int64       `json:"id"`
	Number      string      `json:"number"` // « FR-0042 »
	PackageID   int64       `json:"packageId"`
	URL         string      `json:"url"`
	Name        string      `json:"name"`
	Size        int64       `json:"size"` // -1 : inconnue
	Received    int64       `json:"received"`
	Speed       int64       `json:"speed"` // octets/s, en transit seulement
	Hoster      string      `json:"hoster"`
	Debrid      string      `json:"debrid"` // transitaire utilisé, "" sinon
	Status      core.Status `json:"status"`
	Error       string      `json:"error"`
	Attempts    int64       `json:"attempts"`
	WaitUntil   *time.Time  `json:"waitUntil"`
	Unpacked    bool        `json:"unpacked"`    // archive déballée
	UnpackError string      `json:"unpackError"` // motif d'échec du déballage
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

// PackageView est un envoi et ses colis.
type PackageView struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	Dir       string        `json:"dir"` // sous-dossier de l'entrepôt, "" = racine
	Priority  core.Priority `json:"priority"`
	Position  int64         `json:"position"`
	Held      bool          `json:"held"`   // collecté, en attente de confirmation
	Source    string        `json:"source"` // origine : "" (saisie), "collecte"
	CreatedAt time.Time     `json:"createdAt"`
	Files     []FileView    `json:"files"`
}

// State est l'état global du quai.
type State struct {
	Settings Settings `json:"settings"`
	Active   int      `json:"active"` // portes occupées
	Speed    int64    `json:"speed"`  // débit total, octets/s
}

// Snapshot est l'état complet du quai, base de l'écran « Le quai ».
type Snapshot struct {
	State    State         `json:"state"`
	Packages []PackageView `json:"packages"`
}

// SegmentView est un segment d'un colis.
type SegmentView struct {
	Index    int64 `json:"index"`
	Start    int64 `json:"start"`
	End      int64 `json:"end"`
	Received int64 `json:"received"`
}

// EventView est une étape de l'historique de suivi.
type EventView struct {
	Status  core.Status `json:"status"`
	Message string      `json:"message"`
	At      time.Time   `json:"at"`
}

// FileDetail est le détail d'un colis : envoi, segments, historique.
type FileDetail struct {
	File     FileView      `json:"file"`
	Package  PackageView   `json:"package"`
	Segments []SegmentView `json:"segments"`
	History  []EventView   `json:"history"`
}

// Progress est la progression d'un colis en transit, publiée plusieurs fois par seconde.
type Progress struct {
	ID       int64 `json:"id"`
	Received int64 `json:"received"`
	Size     int64 `json:"size"`
	Speed    int64 `json:"speed"`
}

// ProgressEvent regroupe la progression de tous les colis en transit.
type ProgressEvent struct {
	Files []Progress `json:"files"`
	Speed int64      `json:"speed"`
}

func unix(t int64) time.Time { return time.Unix(t, 0).UTC() }

func fileView(f db.File) FileView {
	v := FileView{
		ID: f.ID, Number: core.ParcelNumber(f.ID), PackageID: f.PackageID, URL: f.Url, Name: f.Name,
		Size: f.Size, Received: f.Received, Hoster: f.Hoster, Debrid: f.Debrid, Status: core.Status(f.Status), Error: f.Error,
		Attempts: f.Attempts, CreatedAt: unix(f.CreatedAt), UpdatedAt: unix(f.UpdatedAt),
		Unpacked: f.Unpacked == 1, UnpackError: f.UnpackError,
	}
	if f.WaitUntil > 0 && (v.Status == core.StatusRetrying || v.Status == core.StatusWaiting) {
		w := unix(f.WaitUntil)
		v.WaitUntil = &w
	}
	return v
}

func packageView(p db.Package) PackageView {
	return PackageView{
		ID: p.ID, Name: p.Name, Dir: p.DestDir, Priority: core.Priority(p.Priority),
		Position: p.Position, Held: p.Held == 1, Source: p.Source, CreatedAt: unix(p.CreatedAt), Files: []FileView{},
	}
}
