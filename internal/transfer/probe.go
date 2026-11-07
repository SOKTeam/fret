// Package transfer télécharge un fichier en HTTP : sonde, segments parallèles, reprise, limite de débit.
// Il ne connaît ni la base ni le quai : l'appelant lui fournit l'état des segments et récupère la progression.
package transfer

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// Info décrit un fichier distant.
type Info struct {
	URL          string // URL finale, après redirections
	Size         int64  // -1 si inconnue
	AcceptRanges bool   // le serveur accepte les requêtes partielles (reprise et segments possibles)
	Filename     string // nom proposé par le serveur (Content-Disposition) ou tiré de l'URL, non nettoyé
	ContentType  string // type annoncé par le serveur
}

// Probe interroge le serveur avec une requête « Range: bytes=0-0 » : une réponse 206 indique le support
// des plages et donne la taille ; une réponse 200 donne la taille sans plages. Le corps n'est pas lu.
func (c *Client) Probe(ctx context.Context, rawURL string) (Info, error) {
	req, err := c.newRequest(ctx, rawURL)
	if err != nil {
		return Info{}, err
	}
	req.Header.Set("Range", "bytes=0-0")

	resp, err := c.http.Do(req)
	if err != nil {
		return Info{}, temporary(fmt.Errorf("connexion : %w", err))
	}
	defer drainClose(resp)

	if err := statusError(resp); err != nil {
		return Info{}, err
	}

	info := Info{URL: resp.Request.URL.String(), Size: -1, ContentType: resp.Header.Get("Content-Type")}
	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, _, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if ok && start == 0 && total >= 0 {
			info.AcceptRanges = true
			info.Size = total
		}
	case http.StatusOK:
		info.Size = resp.ContentLength
	default:
		return Info{}, permanent(fmt.Errorf("réponse inattendue du serveur : %s", resp.Status))
	}
	info.Filename = filenameFrom(resp)
	return info, nil
}

// statusError classe les codes d'erreur HTTP : lien mort, refus définitif ou problème passager.
func statusError(resp *http.Response) error {
	code := resp.StatusCode
	switch {
	case code < 400:
		return nil
	case code == http.StatusNotFound || code == http.StatusGone || code == http.StatusUnavailableForLegalReasons:
		return &Error{Kind: KindOffline, Err: fmt.Errorf("le serveur ne trouve plus le fichier (%s)", resp.Status)}
	case code == http.StatusTooManyRequests || code == http.StatusRequestTimeout || code >= 500:
		return temporary(fmt.Errorf("le serveur est indisponible pour l'instant (%s)", resp.Status))
	case code == http.StatusRequestedRangeNotSatisfiable:
		return &Error{Kind: KindRange, Err: fmt.Errorf("plage refusée par le serveur (%s)", resp.Status)}
	default:
		return &Error{Kind: KindOffline, Err: fmt.Errorf("le serveur refuse l'accès (%s)", resp.Status)}
	}
}

// parseContentRange lit « bytes 0-0/1234 ». total vaut -1 si le serveur l'indique « * ».
func parseContentRange(h string) (start, end, total int64, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(h), "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	rng, size, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, 0, false
	}
	a, b, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, 0, false
	}
	var err error
	if start, err = strconv.ParseInt(a, 10, 64); err != nil {
		return 0, 0, 0, false
	}
	if end, err = strconv.ParseInt(b, 10, 64); err != nil || end < start {
		return 0, 0, 0, false
	}
	if size == "*" {
		return start, end, -1, true
	}
	if total, err = strconv.ParseInt(size, 10, 64); err != nil || total <= end {
		return 0, 0, 0, false
	}
	return start, end, total, true
}

// filenameFrom lit Content-Disposition (filename* puis filename), sinon le dernier segment de l'URL.
func filenameFrom(resp *http.Response) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		// mime.ParseMediaType décode filename* (RFC 5987) et le préfère à filename.
		if _, params, err := mime.ParseMediaType(cd); err == nil && params["filename"] != "" {
			return params["filename"]
		}
	}
	return filenameFromURL(resp.Request.URL)
}

func filenameFromURL(u *url.URL) string {
	name := path.Base(u.Path)
	if name == "/" || name == "." {
		return ""
	}
	return name
}

// FilenameFromURL renvoie le nom suggéré par une URL brute (dernier segment du chemin), ou "".
func FilenameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return filenameFromURL(u)
}

// ErrorKind classe les erreurs pour décider de la suite : nouvel essai, retour expéditeur…
type ErrorKind int

const (
	KindTemporary ErrorKind = iota // réseau, 5xx, 429 : réessayer plus tard
	KindOffline                    // 404, 410, 403… : lien mort
	KindPermanent                  // réponse incohérente : inutile de réessayer tel quel
	KindRange                      // le serveur refuse la plage demandée : recommencer sans reprise
)

// Error est une erreur de transfert classée.
type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func temporary(err error) error { return &Error{Kind: KindTemporary, Err: err} }
func permanent(err error) error { return &Error{Kind: KindPermanent, Err: err} }

// KindOf renvoie la classe d'une erreur ; une erreur non classée est considérée temporaire.
func KindOf(err error) ErrorKind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindTemporary
}
