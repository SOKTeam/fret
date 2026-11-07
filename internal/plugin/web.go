package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxBody borne la lecture des réponses d'API et des pages (pas de fichier ici, seulement du JSON ou du HTML).
const maxBody = 4 << 20

// Web est un client HTTP pour les API des services : délais courts, User-Agent de Fret.
type Web struct {
	Client    *http.Client
	UserAgent string
}

// NewWeb crée un client avec un délai global de 30 s par requête.
func NewWeb(userAgent string) *Web {
	return &Web{Client: &http.Client{Timeout: 30 * time.Second}, UserAgent: userAgent}
}

// Request décrit un appel.
type Request struct {
	Method string
	URL    string
	Bearer string     // clé d'API, envoyée en « Authorization: Bearer »
	Form   url.Values // corps application/x-www-form-urlencoded
	JSON   any        // corps JSON
	Header http.Header
	Client *http.Client // client particulier (cookies), sinon celui de Web
}

// Response est une réponse lue en entier.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	URL    *url.URL // URL finale, après redirections
}

// Do exécute la requête. Les erreurs réseau sont temporaires ; le statut HTTP est laissé à l'appelant.
func (w *Web) Do(ctx context.Context, r Request) (*Response, error) {
	var body io.Reader
	ctype := ""
	switch {
	case r.Form != nil:
		body = strings.NewReader(r.Form.Encode())
		ctype = "application/x-www-form-urlencoded"
	case r.JSON != nil:
		b, err := json.Marshal(r.JSON)
		if err != nil {
			return nil, err
		}
		body = strings.NewReader(string(b))
		ctype = "application/json"
	}
	method := r.Method
	if method == "" {
		method = http.MethodGet
		if body != nil {
			method = http.MethodPost
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, r.URL, body)
	if err != nil {
		return nil, Errorf(ErrPermanent, "requête invalide : %v", err)
	}
	for k, vs := range r.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if r.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+r.Bearer)
	}
	if w.UserAgent != "" && req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", w.UserAgent)
	}
	client := w.Client
	if r.Client != nil {
		client = r.Client
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Kind: ErrTemporary, Msg: "service injoignable", Err: stripURL(err)}
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, &Error{Kind: ErrTemporary, Msg: "réponse interrompue", Err: stripURL(err)}
	}
	return &Response{Status: resp.StatusCode, Header: resp.Header, Body: b, URL: resp.Request.URL}, nil
}

// DecodeJSON lit le corps JSON d'une réponse.
func (r *Response) DecodeJSON(v any) error {
	if err := json.Unmarshal(r.Body, v); err != nil {
		return Errorf(ErrTemporary, "réponse illisible du service (HTTP %d)", r.Status)
	}
	return nil
}

// stripURL retire l'URL d'une erreur réseau : elle peut contenir une clé d'API ou un jeton.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s : %w", ue.Op, ue.Err)
	}
	return err
}

// HTTPStatusError classe un statut HTTP inattendu d'API.
func HTTPStatusError(status int, service string) error {
	switch {
	case status == http.StatusUnauthorized:
		return Errorf(ErrAuth, "%s refuse la clé d'API (HTTP %d)", service, status)
	case status == http.StatusTooManyRequests:
		return &Error{Kind: ErrTemporary, Wait: time.Minute, Msg: fmt.Sprintf("%s demande de ralentir (HTTP 429)", service)}
	case status >= 500:
		return Errorf(ErrTemporary, "%s est indisponible (HTTP %d)", service, status)
	default:
		return Errorf(ErrTemporary, "%s a répondu HTTP %d", service, status)
	}
}
