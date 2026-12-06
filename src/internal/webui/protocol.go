// Package webui heberge les fenetres d'interface ecrites en HTML, affichees
// par WebView2, le moteur web integre a Windows.
//
// Les pages sont embarquees dans l'executable et servies sous une origine
// interne ; aucune requete ne quitte le poste. Elles dialoguent avec Go par
// messages JSON : requetes de la page (avec reponse) et evenements pousses
// par Go.
//
// Ce fichier contient la partie portable du paquet : protocole de messages et
// regles d'acces aux ressources. Elle se teste sans Windows ; l'hebergement
// lui-meme vit dans les fichiers *_windows.go.
package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// Origin est l'origine sous laquelle les pages sont servies. Le domaine
// .localhost ne quitte jamais le poste (RFC 6761) et WebView2 le traite comme
// un contexte securise ; chaque requete vers lui est de toute facon
// interceptee et servie depuis l'executable.
const Origin = "http://procwatch.localhost"

const originHost = "procwatch.localhost"

// ContentSecurityPolicy accompagne chaque ressource servie : scripts et styles
// de l'origine interne uniquement, aucune connexion, aucun cadre, aucun
// formulaire envoye. Les styles en ligne restent permis, les scripts en ligne
// non.
const ContentSecurityPolicy = "default-src 'none'; script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'none'; frame-src 'none'; object-src 'none'; " +
	"base-uri 'none'; form-action 'none'"

// Request est un message envoye par une page : `id` correle la reponse.
type Request struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type response struct {
	ID    int64  `json:"id"`
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type event struct {
	Event string `json:"event"`
	Data  any    `json:"data,omitempty"`
}

// ErrUnknownMethod signale une requete qu'aucun gestionnaire ne traite.
var ErrUnknownMethod = errors.New("methode inconnue")

// MethodModified est traitee par webui lui-meme : la page y signale (donnee
// booleenne) qu'elle contient des modifications non enregistrees, ce qui
// declenche une confirmation si l'utilisateur ferme la fenetre.
const MethodModified = "webui.modifie"

// LocalPrefix precede, dans l'adresse d'une ressource, celles que la fenetre
// sert elle-meme (WindowSpec.Resource) au lieu des ressources embarquees.
const LocalPrefix = "local/"

// MethodClose est traitee par webui lui-meme : la page demande la fermeture
// de sa fenetre (touche Echap d'une fenetre volante, par exemple).
const MethodClose = "webui.fermer"

// ParseRequest decode un message recu d'une page.
func ParseRequest(raw string) (Request, error) {
	var r Request
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return Request{}, fmt.Errorf("message illisible : %w", err)
	}
	if r.ID <= 0 {
		return Request{}, errors.New("message sans identifiant de requete")
	}
	if strings.TrimSpace(r.Method) == "" {
		return Request{}, errors.New("message sans methode")
	}
	return r, nil
}

// EncodeResponse produit la reponse a une requete : donnees en cas de
// succes, message d'erreur sinon.
func EncodeResponse(id int64, data any, err error) (string, error) {
	r := response{ID: id, OK: err == nil}
	if err != nil {
		r.Error = err.Error()
	} else {
		r.Data = data
	}
	b, mErr := json.Marshal(r)
	if mErr != nil {
		// Des donnees non serialisables sont une erreur de programmation :
		// la page recoit quand meme une reponse, pour ne pas attendre.
		b, _ = json.Marshal(response{ID: id, Error: "reponse non serialisable : " + mErr.Error()})
		return string(b), mErr
	}
	return string(b), nil
}

// EncodeEvent produit un evenement pousse vers une page.
func EncodeEvent(name string, data any) (string, error) {
	b, err := json.Marshal(event{Event: name, Data: data})
	if err != nil {
		return "", fmt.Errorf("evenement %q non serialisable : %w", name, err)
	}
	return string(b), nil
}

// AssetPath convertit l'adresse d'une ressource interne en chemin dans les
// ressources embarquees. Toute autre adresse, ou tout chemin qui tenterait de
// sortir du dossier des ressources, est refuse.
func AssetPath(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || !isInternal(u) {
		return "", false
	}
	p := strings.TrimPrefix(u.Path, "/")
	if p == "" || strings.Contains(p, `\`) {
		return "", false
	}
	if clean := path.Clean(p); clean != p || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return p, true
}

// IsInternalURL indique si une navigation reste dans les pages de ProcWatch.
func IsInternalURL(uri string) bool {
	if uri == "about:blank" {
		return true
	}
	u, err := url.Parse(uri)
	return err == nil && isInternal(u)
}

// IsExternalWebURL indique une adresse web externe, que ProcWatch confie au
// navigateur par defaut au lieu de l'afficher.
func IsExternalWebURL(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && !isInternal(u)
}

func isInternal(u *url.URL) bool {
	return strings.EqualFold(u.Scheme, "http") && strings.EqualFold(u.Host, originHost)
}

// ContentType donne le type MIME d'une ressource d'apres son extension.
func ContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	default:
		return "application/octet-stream"
	}
}

// ResponseHeaders compose les en-tetes d'une ressource servie, au format
// attendu par WebView2 (lignes separees par CRLF).
func ResponseHeaders(name string) string {
	return strings.Join([]string{
		"Content-Type: " + ContentType(name),
		"Content-Security-Policy: " + ContentSecurityPolicy,
		"Cache-Control: no-store",
		"X-Content-Type-Options: nosniff",
	}, "\r\n")
}
