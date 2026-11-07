package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/laidwin/fret/internal/store/db"
)

const settingsKey = "queue.settings"

// Settings sont les réglages du quai, modifiables à chaud depuis l'interface.
type Settings struct {
	Open       bool  `json:"open"`       // quai ouvert : les colis partent
	Slots      int   `json:"slots"`      // portes de quai : transferts simultanés
	SpeedLimit int64 `json:"speedLimit"` // gabarit en octets/s, 0 = illimité
	Segments   int   `json:"segments"`   // segments parallèles maximum par colis
}

// DefaultSettings sont les réglages d'un quai neuf.
var DefaultSettings = Settings{Open: true, Slots: 3, SpeedLimit: 0, Segments: 4}

// SettingsError signale un réglage hors limites.
type SettingsError struct{ Msg string }

func (e *SettingsError) Error() string { return e.Msg }

// Validate vérifie les bornes des réglages.
func (s Settings) Validate() error {
	switch {
	case s.Slots < 1 || s.Slots > 20:
		return &SettingsError{"le nombre de portes de quai doit être entre 1 et 20"}
	case s.Segments < 1 || s.Segments > 16:
		return &SettingsError{"le nombre de segments doit être entre 1 et 16"}
	case s.SpeedLimit < 0:
		return &SettingsError{"le gabarit ne peut pas être négatif"}
	case s.SpeedLimit > 0 && s.SpeedLimit < 64<<10:
		return &SettingsError{"le gabarit doit être d'au moins 64 Ko/s (ou 0 pour illimité)"}
	}
	return nil
}

func loadSettings(ctx context.Context, q *db.Queries) (Settings, error) {
	raw, err := q.GetSetting(ctx, settingsKey)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultSettings, nil
	}
	if err != nil {
		return Settings{}, err
	}
	s := DefaultSettings
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return Settings{}, fmt.Errorf("réglages du quai illisibles : %w", err)
	}
	if err := s.Validate(); err != nil {
		return DefaultSettings, nil //nolint:nilerr // réglages corrompus : on repart des valeurs par défaut
	}
	return s, nil
}

func saveSettings(ctx context.Context, q *db.Queries, s Settings, now int64) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return q.SetSetting(ctx, db.SetSettingParams{Key: settingsKey, Value: string(raw), UpdatedAt: now})
}
