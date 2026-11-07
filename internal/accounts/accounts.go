// Package accounts gère les comptes des transporteurs et transitaires : clés d'API chiffrées au repos,
// vérification auprès des services, et choix des comptes utilisables pour un lien.
package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/secret"
	"github.com/laidwin/fret/internal/store"
	"github.com/laidwin/fret/internal/store/db"
)

// Status est l'état d'un compte.
type Status string

const (
	StatusUnknown Status = "unknown" // pas encore vérifié
	StatusOK      Status = "ok"      // Agréé : premium valide
	StatusFree    Status = "free"    // clé valide, compte sans abonnement
	StatusExpired Status = "expired" // abonnement échu
	StatusInvalid Status = "invalid" // clé refusée par le service
	StatusError   Status = "error"   // vérification impossible (service injoignable…)
)

var (
	ErrNotFound      = errors.New("compte introuvable")
	ErrUnknownPlugin = errors.New("service inconnu")
	ErrBadInput      = errors.New("saisie invalide")
)

// View est un compte tel que l'API le présente : jamais la clé, seulement ses 4 derniers caractères.
type View struct {
	ID        int64       `json:"id"`
	Kind      plugin.Kind `json:"kind"`
	Plugin    string      `json:"plugin"`
	Label     string      `json:"label"`
	Enabled   bool        `json:"enabled"`
	Status    Status      `json:"status"`
	Premium   bool        `json:"premium"`
	Username  string      `json:"username"`
	Detail    string      `json:"detail"`
	Error     string      `json:"error"`
	ExpiresAt *time.Time  `json:"expiresAt"`
	CheckedAt *time.Time  `json:"checkedAt"`
	KeyHint   string      `json:"keyHint"` // « …a1b2 »
}

type credentials struct {
	APIKey string `json:"apiKey"`
}

// Service gère les comptes.
type Service struct {
	st  *store.Store
	box *secret.Box
	reg *plugin.Registry
	log *slog.Logger
	now func() time.Time

	mu         sync.Mutex
	hosts      map[string]hostCache // transitaire → domaines pris en charge
	refreshing map[string]bool      // rafraîchissements en cours
	cooldown   map[int64]time.Time  // compte → à ne plus utiliser avant (quota atteint)
}

type hostCache struct {
	domains []string
	fetched time.Time
}

const (
	hostsTTL       = 6 * time.Hour
	quotaCooldown  = time.Hour
	checkTimeout   = 20 * time.Second
	recheckEvery   = 12 * time.Hour
	maxLabelLength = 60
)

// New crée le service.
func New(st *store.Store, box *secret.Box, reg *plugin.Registry, log *slog.Logger) *Service {
	return &Service{
		st: st, box: box, reg: reg, log: log, now: time.Now,
		hosts: map[string]hostCache{}, cooldown: map[int64]time.Time{}, refreshing: map[string]bool{},
	}
}

// Registry renvoie le registre des plugins.
func (s *Service) Registry() *plugin.Registry { return s.reg }

// List renvoie tous les comptes.
func (s *Service) List(ctx context.Context) ([]View, error) {
	rows, err := s.st.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(rows))
	for _, a := range rows {
		out = append(out, s.view(a))
	}
	return out, nil
}

// Create enregistre un compte puis le vérifie auprès du service.
func (s *Service) Create(ctx context.Context, pluginName, label, apiKey string) (View, error) {
	kind, ok := s.reg.Known(pluginName)
	if !ok {
		return View{}, ErrUnknownPlugin
	}
	apiKey = strings.TrimSpace(apiKey)
	label = strings.TrimSpace(label)
	if apiKey == "" || len(apiKey) > 512 {
		return View{}, errors.Join(ErrBadInput, errors.New("la clé d'API est vide ou trop longue"))
	}
	if utf8.RuneCountInString(label) > maxLabelLength {
		return View{}, errors.Join(ErrBadInput, errors.New("le nom du compte est limité à 60 caractères"))
	}
	sealed, err := s.seal(apiKey)
	if err != nil {
		return View{}, err
	}
	a, err := s.st.CreateAccount(ctx, db.CreateAccountParams{
		Kind: string(kind), Plugin: pluginName, Label: label, Credentials: sealed, CreatedAt: s.now().Unix(),
	})
	if err != nil {
		return View{}, err
	}
	return s.Check(ctx, a.ID)
}

// Update modifie le nom, l'activation ou la clé d'un compte. Une nouvelle clé déclenche une vérification.
func (s *Service) Update(ctx context.Context, id int64, label *string, enabled *bool, apiKey *string) (View, error) {
	a, err := s.get(ctx, id)
	if err != nil {
		return View{}, err
	}
	if label != nil {
		l := strings.TrimSpace(*label)
		if utf8.RuneCountInString(l) > maxLabelLength {
			return View{}, errors.Join(ErrBadInput, errors.New("le nom du compte est limité à 60 caractères"))
		}
		a.Label = l
	}
	if enabled != nil {
		a.Enabled = boolInt(*enabled)
	}
	if apiKey != nil {
		k := strings.TrimSpace(*apiKey)
		if k == "" || len(k) > 512 {
			return View{}, errors.Join(ErrBadInput, errors.New("la clé d'API est vide ou trop longue"))
		}
		if a.Credentials, err = s.seal(k); err != nil {
			return View{}, err
		}
	}
	if err := s.st.UpdateAccountSettings(ctx, db.UpdateAccountSettingsParams{
		Label: a.Label, Enabled: a.Enabled, Credentials: a.Credentials, ID: id,
	}); err != nil {
		return View{}, err
	}
	s.mu.Lock()
	delete(s.cooldown, id)
	s.mu.Unlock()
	if apiKey != nil {
		return s.Check(ctx, id)
	}
	a, err = s.get(ctx, id)
	if err != nil {
		return View{}, err
	}
	return s.view(a), nil
}

// Delete supprime un compte.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.st.DeleteAccount(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Check vérifie un compte auprès de son service et enregistre le résultat.
func (s *Service) Check(ctx context.Context, id int64) (View, error) {
	a, err := s.get(ctx, id)
	if err != nil {
		return View{}, err
	}
	acc, err := s.open(a)
	if err != nil {
		return View{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	var st plugin.AccountStatus
	switch plugin.Kind(a.Kind) {
	case plugin.KindDebrid:
		d := s.reg.Debrid(a.Plugin)
		if d == nil {
			return View{}, ErrUnknownPlugin
		}
		st, err = d.AccountInfo(cctx, acc)
	default:
		h := s.reg.Hoster(a.Plugin)
		if h == nil {
			return View{}, ErrUnknownPlugin
		}
		st, err = h.AccountInfo(cctx, acc)
	}

	p := db.SetAccountStatusParams{ID: id, CheckedAt: s.now().Unix()}
	switch {
	case err != nil && plugin.KindOf(err) == plugin.ErrAuth:
		p.Status, p.Error = string(StatusInvalid), err.Error()
	case err != nil:
		p.Status, p.Error = string(StatusError), err.Error()
		// L'état précédent reste indicatif : on garde premium et échéance.
		p.Premium, p.Username, p.Detail, p.ExpiresAt = a.Premium, a.Username, a.Detail, a.ExpiresAt
	default:
		p.Premium, p.Username, p.Detail = boolInt(st.Premium), st.Username, st.Detail
		if !st.ExpiresAt.IsZero() {
			p.ExpiresAt = st.ExpiresAt.Unix()
		}
		switch {
		case st.Premium:
			p.Status = string(StatusOK)
		case !st.ExpiresAt.IsZero() && st.ExpiresAt.Before(s.now()):
			p.Status = string(StatusExpired)
		default:
			p.Status = string(StatusFree)
		}
	}
	if err := s.st.SetAccountStatus(ctx, p); err != nil {
		return View{}, err
	}
	// Compte de transitaire agréé : on charge sa liste d'hébergeurs pour l'afficher et choisir les comptes.
	if p.Status == string(StatusOK) && plugin.Kind(a.Kind) == plugin.KindDebrid {
		if d := s.reg.Debrid(a.Plugin); d != nil {
			_, _ = s.refreshHosts(ctx, Usable{ID: a.ID, Account: acc, Debrid: d})
		}
	}
	if a, err = s.get(ctx, id); err != nil {
		return View{}, err
	}
	return s.view(a), nil
}

// Run revérifie régulièrement les comptes actifs, jusqu'à l'annulation de ctx.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		rows, err := s.st.ListAccounts(ctx)
		if err == nil {
			for _, a := range rows {
				if a.Enabled == 1 && s.now().Unix()-a.CheckedAt > int64(recheckEvery.Seconds()) {
					if _, err := s.Check(ctx, a.ID); err != nil && ctx.Err() == nil {
						s.log.Warn("vérification d'un compte", "account", a.ID, "err", err)
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Usable est un compte prêt à servir, avec son plugin.
type Usable struct {
	ID      int64
	Account plugin.Account
	Debrid  plugin.Debrid // transitaire, ou nil
	Hoster  plugin.Hoster // transporteur, ou nil
}

// usable renvoie les comptes actifs, agréés et pas en pause de quota, d'un type donné.
func (s *Service) usable(ctx context.Context, kind plugin.Kind) []Usable {
	rows, err := s.st.ListAccounts(ctx)
	if err != nil {
		s.log.Error("lecture des comptes", "err", err)
		return nil
	}
	now := s.now()
	var out []Usable
	for _, a := range rows {
		if plugin.Kind(a.Kind) != kind || a.Enabled != 1 {
			continue
		}
		if !usableStatus(a) {
			continue
		}
		if a.ExpiresAt > 0 && a.ExpiresAt < now.Unix() {
			continue
		}
		s.mu.Lock()
		until := s.cooldown[a.ID]
		s.mu.Unlock()
		if now.Before(until) {
			continue
		}
		acc, err := s.open(a)
		if err != nil {
			s.log.Error("clé de compte illisible", "account", a.ID, "err", err)
			continue
		}
		u := Usable{ID: a.ID, Account: acc}
		if kind == plugin.KindDebrid {
			if u.Debrid = s.reg.Debrid(a.Plugin); u.Debrid == nil {
				continue
			}
		} else if u.Hoster = s.reg.Hoster(a.Plugin); u.Hoster == nil {
			continue
		}
		out = append(out, u)
	}
	return out
}

// DebridsFor renvoie les comptes de transitaires utilisables qui prennent en charge ce domaine.
// La liste des domaines est rafraîchie si besoin (requête au service).
func (s *Service) DebridsFor(ctx context.Context, host string) []Usable {
	var out []Usable
	for _, u := range s.usable(ctx, plugin.KindDebrid) {
		if s.supports(ctx, u, host, true) {
			out = append(out, u)
		}
	}
	return out
}

// Covered indique, sans attendre le réseau, si un transitaire ou un compte premium couvre ce transporteur.
// Sert à l'ordonnanceur pour lever la limite de portes des comptes gratuits.
func (s *Service) Covered(ctx context.Context, h plugin.Hoster) bool {
	if s.HosterAccount(ctx, h.Name()) != nil {
		return true
	}
	for _, u := range s.usable(ctx, plugin.KindDebrid) {
		for _, d := range h.Domains()[:1] {
			if s.supports(ctx, u, d, false) {
				return true
			}
		}
	}
	return false
}

// HosterAccount renvoie un compte premium utilisable pour ce transporteur, ou nil.
func (s *Service) HosterAccount(ctx context.Context, hoster string) *Usable {
	for _, u := range s.usable(ctx, plugin.KindHoster) {
		if u.Hoster.Name() == hoster {
			return &u
		}
	}
	return nil
}

// supports consulte la liste des domaines d'un transitaire. Si elle est absente ou périmée, elle est
// rafraîchie : tout de suite si wait, sinon en arrière-plan (réponse optimiste en attendant).
func (s *Service) supports(ctx context.Context, u Usable, host string, wait bool) bool {
	name := u.Debrid.Name()
	s.mu.Lock()
	c, ok := s.hosts[name]
	s.mu.Unlock()
	if !ok || s.now().Sub(c.fetched) > hostsTTL {
		if !wait {
			s.mu.Lock()
			if !s.refreshing[name] {
				s.refreshing[name] = true
				go func() {
					_, _ = s.refreshHosts(context.WithoutCancel(ctx), u)
					s.mu.Lock()
					delete(s.refreshing, name)
					s.mu.Unlock()
				}()
			}
			s.mu.Unlock()
			if !ok {
				return true
			}
		} else if fresh, err := s.refreshHosts(ctx, u); err == nil {
			c = fresh
		} else if !ok {
			return true // liste inconnue : on tente quand même, le transitaire dira s'il refuse
		}
	}
	if len(c.domains) == 0 {
		return true // liste jamais obtenue : on tente, le transitaire dira s'il refuse
	}
	for _, d := range c.domains {
		if plugin.MatchDomain(host, d) {
			return true
		}
	}
	return false
}

func (s *Service) refreshHosts(ctx context.Context, u Usable) (hostCache, error) {
	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	domains, err := u.Debrid.Hosts(hctx, u.Account)
	if err != nil {
		s.log.Warn("liste des hébergeurs d'un transitaire", "debrid", u.Debrid.Name(), "err", err)
		// Nouvel essai dans 5 minutes, en gardant l'ancienne liste.
		s.mu.Lock()
		old := s.hosts[u.Debrid.Name()]
		s.hosts[u.Debrid.Name()] = hostCache{domains: old.domains, fetched: s.now().Add(5*time.Minute - hostsTTL)}
		s.mu.Unlock()
		return hostCache{}, err
	}
	c := hostCache{domains: domains, fetched: s.now()}
	s.mu.Lock()
	s.hosts[u.Debrid.Name()] = c
	s.mu.Unlock()
	return c, nil
}

// HostsCount renvoie le nombre de domaines connus d'un transitaire (0 si pas encore chargés).
func (s *Service) HostsCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hosts[name].domains)
}

// Report tient compte d'un échec d'utilisation : clé refusée → compte invalide ; quota → pause d'une heure.
func (s *Service) Report(ctx context.Context, id int64, err error) {
	switch plugin.KindOf(err) {
	case plugin.ErrAuth:
		a, gerr := s.get(ctx, id)
		if gerr != nil {
			return
		}
		_ = s.st.SetAccountStatus(ctx, db.SetAccountStatusParams{
			ID: id, Status: string(StatusInvalid), Error: err.Error(), CheckedAt: s.now().Unix(),
			Premium: a.Premium, Username: a.Username, Detail: a.Detail, ExpiresAt: a.ExpiresAt,
		})
		s.log.Warn("compte refusé par le service", "account", id, "err", err)
	case plugin.ErrQuota:
		s.mu.Lock()
		s.cooldown[id] = s.now().Add(quotaCooldown)
		s.mu.Unlock()
		s.log.Info("compte en pause : limite atteinte", "account", id, "err", err)
	}
}

func (s *Service) get(ctx context.Context, id int64) (db.Account, error) {
	a, err := s.st.GetAccount(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Account{}, ErrNotFound
	}
	return a, err
}

func (s *Service) seal(apiKey string) ([]byte, error) {
	raw, err := json.Marshal(credentials{APIKey: apiKey}) //nolint:gosec // sérialisé pour être chiffré juste après, jamais stocké en clair
	if err != nil {
		return nil, err
	}
	return s.box.Seal(raw)
}

func (s *Service) open(a db.Account) (plugin.Account, error) {
	raw, err := s.box.Open(a.Credentials)
	if err != nil {
		return plugin.Account{}, errors.New("clé illisible : la clé de chiffrement data/secret.key a changé")
	}
	var c credentials
	if err := json.Unmarshal(raw, &c); err != nil {
		return plugin.Account{}, err
	}
	return plugin.Account{ID: a.ID, Plugin: a.Plugin, APIKey: c.APIKey}, nil
}

func (s *Service) view(a db.Account) View {
	v := View{
		ID: a.ID, Kind: plugin.Kind(a.Kind), Plugin: a.Plugin, Label: a.Label, Enabled: a.Enabled == 1,
		Status: Status(a.Status), Premium: a.Premium == 1, Username: a.Username, Detail: a.Detail, Error: a.Error,
	}
	if a.ExpiresAt > 0 {
		t := time.Unix(a.ExpiresAt, 0).UTC()
		v.ExpiresAt = &t
	}
	if a.CheckedAt > 0 {
		t := time.Unix(a.CheckedAt, 0).UTC()
		v.CheckedAt = &t
	}
	if acc, err := s.open(a); err == nil && len(acc.APIKey) >= 8 {
		v.KeyHint = "…" + acc.APIKey[len(acc.APIKey)-4:]
	}
	return v
}

// usableStatus : agréé, pas encore vérifié, ou en erreur de vérification alors qu'il était premium
// (le service était peut-être juste injoignable).
func usableStatus(a db.Account) bool {
	switch Status(a.Status) {
	case StatusOK, StatusUnknown:
		return true
	case StatusError:
		return a.Premium == 1
	}
	return false
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
