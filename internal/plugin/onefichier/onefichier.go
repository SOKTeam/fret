// Package onefichier est le transporteur 1fichier.
//
// Premium : API officielle (https://api.1fichier.com/v1, clé en « Authorization: Bearer »),
// telle qu'utilisée par le backend 1fichier de rclone.
// Gratuit : page de téléchargement, analysée comme le plugin de référence de pyLoad
// (OneFichierCom 1.23) : attente imposée entre deux fichiers, formulaire, lien « Start your download ».
package onefichier

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/laidwin/fret/internal/plugin"
)

const (
	DefaultSiteURL = "https://1fichier.com"
	DefaultAPIURL  = "https://api.1fichier.com/v1"
	apiInterval    = 500 * time.Millisecond // l'API est très limitée en débit
)

// domains sont les domaines de 1fichier et ses alias.
var domains = []string{
	"1fichier.com", "alterupload.com", "cjoint.net", "desfichiers.com", "dfichiers.com",
	"dl4free.com", "megadl.fr", "mesfichiers.org", "piecejointe.net", "pjointe.com", "tenvoi.com",
}

var idPattern = regexp.MustCompile(`^\w{4,}$`)

// Motifs de la page gratuite (en anglais : cookie LG=en).
var (
	offlineRe     = regexp.MustCompile(`(?:File not found !\s*<|>\s*The requested file (?:has been deleted|do(?:es)? not exist))`)
	waitRe        = regexp.MustCompile(`>\s*You must wait (\d+) minutes`)
	dlLimitRe     = regexp.MustCompile(`Free download in ⏳\s*(\d+)`)
	oneAtATimeRe  = regexp.MustCompile(`Without subscription, you can only download one file at`)
	maintenanceRe = regexp.MustCompile(`Our services are in maintenance|temporarily limited due to high demand`)
	premiumOnlyRe = regexp.MustCompile(`is not possible to unregistered users|need a subscription`)
	badPassRe     = regexp.MustCompile(`(?i)(?:invalid|bad|wrong) password`)
	nameRe        = regexp.MustCompile(`<td class="normal"><span style="font-weight:bold">(.+?)<`)
	sizeRe        = regexp.MustCompile(`<span [^>]*>([\d.,]+) ([KMGT]?B)</span></td>`)
	linkRe        = regexp.MustCompile(`<a href="([^"]+)"[^>]*>\s*Start your download\s*</a>`)
	formRe        = regexp.MustCompile(`(?is)<form[^>]*action="([^"]*)"[^>]*>(.*?)</form>`)
	inputRe       = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	attrRe        = regexp.MustCompile(`(?is)\b(name|value|type)\s*=\s*"([^"]*)"`)
)

// Hoster est le transporteur 1fichier.
type Hoster struct {
	Site string // https://1fichier.com
	API  string // https://api.1fichier.com/v1
	Web  *plugin.Web

	mu      sync.Mutex
	lastAPI time.Time
}

// New crée le transporteur.
func New(web *plugin.Web) *Hoster {
	return &Hoster{Site: DefaultSiteURL, API: DefaultAPIURL, Web: web}
}

func (h *Hoster) Name() string      { return "1fichier" }
func (h *Hoster) Title() string     { return "1fichier" }
func (h *Hoster) Domains() []string { return domains }
func (h *Hoster) FreeSlots() int    { return 1 } // sans abonnement : un fichier à la fois

// Match reconnaît https://1fichier.com/?ID, https://ID.1fichier.com et les alias.
func (h *Hoster) Match(u *url.URL) bool {
	_, ok := fileID(u)
	return ok
}

func fileID(u *url.URL) (string, bool) {
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	for _, d := range domains {
		switch {
		case host == d:
			id := strings.SplitN(u.RawQuery, "&", 2)[0]
			if idPattern.MatchString(id) {
				return id, true
			}
			return "", false
		case strings.HasSuffix(host, "."+d):
			id := strings.TrimSuffix(host, "."+d)
			if idPattern.MatchString(id) {
				return id, true
			}
			return "", false
		}
	}
	return "", false
}

// canonical réécrit un lien 1fichier sous sa forme officielle : https://1fichier.com/?ID.
func (h *Hoster) canonical(link string) (canon, id string, err error) {
	u, perr := url.Parse(link)
	if perr != nil {
		return "", "", plugin.Errorf(plugin.ErrPermanent, "lien 1fichier invalide")
	}
	id, ok := fileID(u)
	if !ok {
		return "", "", plugin.Errorf(plugin.ErrPermanent, "lien 1fichier invalide")
	}
	return h.Site + "/?" + id, id, nil
}

// ---------- Premium : API ----------

type apiStatus struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	// L'API utilise parfois des majuscules (cf. rclone).
	StatusU  string `json:"Status"`
	MessageU string `json:"Message"`
}

func (s apiStatus) ko() (bool, string) {
	st, msg := s.Status, s.Message
	if st == "" {
		st, msg = s.StatusU, s.MessageU
	}
	return strings.EqualFold(st, "KO"), msg
}

var codeRe = regexp.MustCompile(`#(\d{1,4})`)

// apiError classe un message d'erreur de l'API (« Flood detected: IP Locked #374 »…).
func apiError(msg string, httpStatus int) error {
	low := strings.ToLower(msg)
	code := 0
	if m := codeRe.FindStringSubmatch(msg); m != nil {
		code, _ = strconv.Atoi(m[1])
	}
	e := &plugin.Error{Msg: "1fichier : " + msg}
	switch {
	case code == 374 || code == 412 || strings.Contains(low, "flood"):
		e.Kind, e.Wait = plugin.ErrTemporary, time.Minute
	case strings.Contains(low, "password"):
		e.Kind = plugin.ErrPassword
	case strings.Contains(low, "not found") || strings.Contains(low, "deleted") || strings.Contains(low, "does not exist"):
		e.Kind = plugin.ErrOffline
	case code == 93 || httpStatus == http.StatusUnauthorized || strings.Contains(low, "not authenticated") ||
		strings.Contains(low, "api key") || strings.Contains(low, "apikey"):
		e.Kind = plugin.ErrAuth
	case strings.Contains(low, "premium") || strings.Contains(low, "subscription"):
		e.Kind = plugin.ErrQuota
	default:
		e.Kind = plugin.ErrTemporary
	}
	return e
}

// callAPI appelle l'API en respectant un intervalle minimal entre deux requêtes.
func (h *Hoster) callAPI(ctx context.Context, path string, body any, key string, out any) error {
	h.mu.Lock()
	if wait := apiInterval - time.Since(h.lastAPI); wait > 0 {
		time.Sleep(wait)
	}
	h.lastAPI = time.Now()
	h.mu.Unlock()

	resp, err := h.Web.Do(ctx, plugin.Request{Method: http.MethodPost, URL: h.API + path, JSON: body, Bearer: key})
	if err != nil {
		return err
	}
	var st apiStatus
	_ = resp.DecodeJSON(&st)
	if ko, msg := st.ko(); ko || resp.Status >= 400 {
		if msg == "" {
			return plugin.HTTPStatusError(resp.Status, "1fichier")
		}
		return apiError(msg, resp.Status)
	}
	if out != nil {
		return resp.DecodeJSON(out)
	}
	return nil
}

func (h *Hoster) resolvePremium(ctx context.Context, link, password string, acc *plugin.Account) (plugin.Delivery, error) {
	req := map[string]any{"url": link, "single": 1}
	if password != "" {
		req["pass"] = password
	}
	var tok struct {
		URL string `json:"url"`
	}
	if err := h.callAPI(ctx, "/download/get_token.cgi", req, acc.APIKey, &tok); err != nil {
		return plugin.Delivery{}, err
	}
	if tok.URL == "" {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "1fichier n'a pas fourni de lien")
	}
	return plugin.Delivery{URL: tok.URL, Size: -1}, nil
}

// AccountInfo vérifie la clé d'API. L'API n'est ouverte qu'aux comptes abonnés : une clé acceptée
// vaut compte premium.
func (h *Hoster) AccountInfo(ctx context.Context, acc plugin.Account) (plugin.AccountStatus, error) {
	var info map[string]any
	if err := h.callAPI(ctx, "/user/info.cgi", map[string]any{}, acc.APIKey, &info); err != nil {
		return plugin.AccountStatus{}, err
	}
	st := plugin.AccountStatus{Premium: true}
	if email, ok := info["email"].(string); ok {
		st.Username = email
	}
	if offer, ok := info["offer"].(string); ok && offer != "" {
		st.Detail = "Offre " + offer
	}
	return st, nil
}

// ---------- Gratuit : page de téléchargement ----------

func (h *Hoster) page(ctx context.Context, client *http.Client, method, link string, form url.Values) (string, error) {
	resp, err := h.Web.Do(ctx, plugin.Request{
		Method: method, URL: link, Form: form, Client: client,
		Header: http.Header{"Accept-Language": {"en"}},
	})
	if err != nil {
		return "", err
	}
	if resp.Status == http.StatusNotFound {
		return "", plugin.Errorf(plugin.ErrOffline, "1fichier : fichier introuvable")
	}
	if resp.Status >= 400 {
		return "", plugin.HTTPStatusError(resp.Status, "1fichier")
	}
	return string(resp.Body), nil
}

// pageErrors détecte les situations bloquantes de la page gratuite.
func pageErrors(body string) error {
	switch {
	case offlineRe.MatchString(body):
		return plugin.Errorf(plugin.ErrOffline, "1fichier : le fichier n'existe plus")
	case premiumOnlyRe.MatchString(body):
		return plugin.Errorf(plugin.ErrPremium, "1fichier : téléchargement réservé aux abonnés")
	}
	if m := waitRe.FindStringSubmatch(body); m != nil {
		n, _ := strconv.Atoi(m[1])
		return plugin.WaitFor(time.Duration(max(n, 1))*time.Minute, "1fichier impose %d min d'attente entre deux colis", n)
	}
	if m := dlLimitRe.FindStringSubmatch(body); m != nil {
		n, _ := strconv.Atoi(m[1])
		return plugin.WaitFor(max(time.Duration(n)*time.Second, time.Minute), "1fichier fait patienter avant le téléchargement gratuit")
	}
	if oneAtATimeRe.MatchString(body) {
		return plugin.WaitFor(5*time.Minute, "1fichier : un seul fichier à la fois sans abonnement")
	}
	if maintenanceRe.MatchString(body) {
		return &plugin.Error{Kind: plugin.ErrTemporary, Wait: 5 * time.Minute, Msg: "1fichier est en maintenance ou surchargé"}
	}
	return nil
}

// browser crée un client avec ses propres cookies, page en anglais (cookie LG=en, comme pyLoad).
func (h *Hoster) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	if u, err := url.Parse(h.Site); err == nil {
		// Cookie envoyé par Fret à 1fichier (choix de langue), pas un cookie servi à un navigateur.
		jar.SetCookies(u, []*http.Cookie{{Name: "LG", Value: "en", Path: "/"}}) //nolint:gosec // voir ci-dessus
	}
	return &http.Client{Jar: jar, Timeout: 30 * time.Second}
}

// downloadForm trouve le formulaire de téléchargement : celui dont l'action vise l'identifiant du fichier.
func downloadForm(body, id string) (action string, inputs url.Values, ok bool) {
	for _, m := range formRe.FindAllStringSubmatch(body, -1) {
		a := html.UnescapeString(m[1])
		if strings.Contains(a, "?"+id) {
			return a, parseInputs(m[2]), true
		}
	}
	return "", nil, false
}

func (h *Hoster) resolveFree(ctx context.Context, link, id, password string) (plugin.Delivery, error) {
	client := h.browser()
	body, err := h.page(ctx, client, http.MethodGet, link, nil)
	if err != nil {
		return plugin.Delivery{}, err
	}
	if err := pageErrors(body); err != nil {
		return plugin.Delivery{}, err
	}
	name := pageName(body)

	action, inputs, ok := downloadForm(body, id)
	if !ok {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "1fichier : formulaire de téléchargement introuvable (page modifiée ?)")
	}
	if _, ok := inputs["pass"]; ok {
		if password == "" {
			return plugin.Delivery{}, plugin.Errorf(plugin.ErrPassword, "1fichier : ce fichier est protégé par un mot de passe")
		}
		inputs.Set("pass", password)
	}
	inputs.Del("save")
	inputs.Set("dl_no_ssl", "on")

	body, err = h.page(ctx, client, http.MethodPost, action, inputs)
	if err != nil {
		return plugin.Delivery{}, err
	}
	if err := pageErrors(body); err != nil {
		return plugin.Delivery{}, err
	}
	if badPassRe.MatchString(body) {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrPassword, "1fichier : mot de passe refusé")
	}
	lm := linkRe.FindStringSubmatch(body)
	if lm == nil {
		return plugin.Delivery{}, plugin.Errorf(plugin.ErrTemporary, "1fichier : lien de téléchargement introuvable (page modifiée ?)")
	}
	return plugin.Delivery{URL: html.UnescapeString(lm[1]), Filename: name, Size: pageSize(body), MaxSegments: 1}, nil
}

func parseInputs(form string) url.Values {
	v := url.Values{}
	for _, in := range inputRe.FindAllString(form, -1) {
		var name, value, typ string
		for _, a := range attrRe.FindAllStringSubmatch(in, -1) {
			switch strings.ToLower(a[1]) {
			case "name":
				name = html.UnescapeString(a[2])
			case "value":
				value = html.UnescapeString(a[2])
			case "type":
				typ = strings.ToLower(a[2])
			}
		}
		if name == "" || typ == "submit" && name == "save" {
			continue
		}
		v.Set(name, value)
	}
	return v
}

func pageName(body string) string {
	if m := nameRe.FindStringSubmatch(body); m != nil {
		return strings.TrimSpace(html.UnescapeString(m[1]))
	}
	return ""
}

func pageSize(body string) int64 {
	m := sizeRe.FindStringSubmatch(body)
	if m == nil {
		return -1
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if err != nil {
		return -1
	}
	mult := map[string]float64{"B": 1, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "TB": 1 << 40}[m[2]]
	return int64(f * mult)
}

// ---------- Interface Hoster ----------

// Resolve renvoie le lien direct : API avec un compte, page gratuite sinon.
func (h *Hoster) Resolve(ctx context.Context, link, password string, acc *plugin.Account) (plugin.Delivery, error) {
	c, id, err := h.canonical(link)
	if err != nil {
		return plugin.Delivery{}, err
	}
	if acc != nil {
		return h.resolvePremium(ctx, c, password, acc)
	}
	return h.resolveFree(ctx, c, id, password)
}

// Check lit la page du fichier : nom, poids, disponibilité. Une attente imposée ne dit rien du fichier.
func (h *Hoster) Check(ctx context.Context, link string) (plugin.FileInfo, error) {
	c, _, err := h.canonical(link)
	if err != nil {
		return plugin.FileInfo{}, err
	}
	body, err := h.page(ctx, h.browser(), http.MethodGet, c, nil)
	if plugin.KindOf(err) == plugin.ErrOffline {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	if err != nil {
		return plugin.FileInfo{}, err
	}
	if offlineRe.MatchString(body) {
		return plugin.FileInfo{Size: -1, Online: plugin.Offline}, nil
	}
	info := plugin.FileInfo{Name: pageName(body), Size: pageSize(body), Online: plugin.Unknown}
	if info.Name != "" {
		info.Online = plugin.Online
	}
	return info, nil
}

var _ plugin.Hoster = (*Hoster)(nil)

// String sert aux journaux.
func (h *Hoster) String() string { return fmt.Sprintf("plugin %s", h.Name()) }
