package viewer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"procwatch/internal/config"
	"procwatch/internal/jsonview"
	"procwatch/internal/mdview"
	"procwatch/internal/textview"
)

// ErrUnknownMethod signale une requete que la session ne traite pas.
var ErrUnknownMethod = errors.New("méthode inconnue")

// LocalPrefix precede les adresses des images locales servies a la page ;
// l'hote des fenetres les route vers Session.Image.
const LocalPrefix = "/local/"

// Settings sont les reglages transmis a la page.
type Settings struct {
	LineNumbers bool   `json:"numeros"`
	WordWrap    bool   `json:"retour"`
	Font        string `json:"police"`
	FontSize    int    `json:"taille"`
	Reload      bool   `json:"recharger"`
	MdOpen      string `json:"mdOuverture"`
	MdSync      bool   `json:"mdSynchro"`
	JSONOpen    string `json:"jsonOuverture"`
	JSONPanel   string `json:"jsonPanneau"`
	JSONIndent  int    `json:"jsonIndent"`
	NfoDark     bool   `json:"nfoSombre"`
}

// SettingsFrom traduit les reglages de la configuration.
func SettingsFrom(v config.ViewersConfig) Settings {
	return Settings{
		LineNumbers: v.LineNumbers, WordWrap: v.WordWrap, Font: v.Font, FontSize: v.FontSize,
		Reload: v.ReloadOnChange, MdOpen: v.Markdown.OpenMode, MdSync: v.Markdown.SyncScroll,
		JSONOpen: v.JSON.OpenMode, JSONPanel: v.JSON.SidePanel, JSONIndent: v.JSON.Indent,
		NfoDark: v.Text.NfoDark,
	}
}

// DefaultEncoding rend l'encodage d'ouverture d'un type de fichier.
func DefaultEncoding(kind Kind, v config.ViewersConfig) textview.Encoding {
	switch kind {
	case Text:
		return textview.Encoding(v.Text.TxtEncoding)
	case NFO:
		return textview.Encoding(v.Text.NfoEncoding)
	}
	return textview.Auto
}

// Session est une visionneuse ouverte : le fichier, la derniere version
// valide d'un JSON, les images locales servies. Elle traite les requetes de
// la page.
type Session struct {
	Doc      *Doc
	Detected bool

	// Settings rend les reglages courants (la configuration peut changer
	// pendant que la fenetre est ouverte).
	Settings func() Settings
	// OpenLink ouvre un autre document dans sa visionneuse ; Edit ouvre le
	// fichier dans l'editeur de Windows. Appeles depuis Handle : l'hote les
	// differe s'il le faut.
	OpenLink func(path string)
	Edit     func(path string)

	jsonRoot *jsonview.Node
	jsonText string
	jsonAt   time.Time
	images   map[string]string
}

// NewSession ouvre un fichier avec l'encodage prevu pour son type.
func NewSession(path string, v config.ViewersConfig) (*Session, error) {
	kind, ok := KindOf(path)
	if !ok {
		return nil, fmt.Errorf("%w : « %s »", ErrUnsupported, filepath.Base(path))
	}
	enc := DefaultEncoding(kind, v)
	doc, err := Open(path, enc)
	if err != nil {
		return nil, err
	}
	return &Session{Doc: doc, Detected: enc == textview.Auto, images: map[string]string{},
		Settings: func() Settings { return SettingsFrom(v) }}, nil
}

// Image sert une image locale du document, par le jeton de son adresse.
func (s *Session) Image(name string) ([]byte, bool) {
	path, ok := s.images[name]
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(path)
	return data, err == nil
}

// Info decrit le document pour la page.
func (s *Session) Info(withText bool) map[string]any {
	d := s.Doc
	m := map[string]any{
		"chemin":          d.Path,
		"nom":             filepath.Base(d.Path),
		"dossier":         filepath.Dir(d.Path) + string(filepath.Separator),
		"type":            string(d.Kind),
		"encodage":        string(d.Text.Encoding),
		"encodageLibelle": textview.Label(d.Text.Encoding, d.Text.BOM),
		"detecte":         s.Detected,
		"bom":             d.Text.BOM,
		"fdl":             d.Text.EOL.Label(),
		"mixte":           d.Text.Mixed,
		"lossy":           d.Text.Lossy,
		"binaire":         d.Text.Binary,
		"taille":          d.Bytes(),
		"tailleTexte":     Size(d.Bytes()),
	}
	if withText {
		m["texte"] = d.Text.Content
	}
	return m
}

func indentOf(n int) string {
	if n == 0 {
		return "\t"
	}
	return strings.Repeat(" ", n)
}

// Handle traite une requete de la page.
func (s *Session) Handle(method string, data json.RawMessage) (any, error) {
	switch method {
	case "viewer.lire":
		m := s.Info(true)
		encs := make([]map[string]string, 0, len(textview.Choices))
		for _, e := range textview.Choices {
			encs = append(encs, map[string]string{"id": string(e), "libelle": textview.Label(e, false)})
		}
		m["encodages"] = encs
		m["reglages"] = s.Settings()
		return m, nil

	case "viewer.encodage":
		var req struct {
			Encodage string `json:"encodage"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		if err := s.Doc.Recode(textview.Encoding(req.Encodage)); err != nil {
			return nil, err
		}
		s.Detected = false
		return s.Info(true), nil

	case "viewer.enregistrer":
		var req struct {
			Texte  string `json:"texte"`
			Forcer bool   `json:"forcer"`
			// Encodage, s'il est donne, remplace celui du fichier.
			Encodage string `json:"encodage"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		if req.Encodage != "" {
			prev, bom := s.Doc.Text.Encoding, s.Doc.Text.BOM
			if err := s.Doc.SetEncoding(textview.Encoding(req.Encodage)); err != nil {
				return nil, err
			}
			if err := s.Doc.Save(req.Texte, req.Forcer); err != nil {
				s.Doc.Text.Encoding, s.Doc.Text.BOM = prev, bom
				return nil, err
			}
			s.Detected = false
			return s.Info(false), nil
		}
		if err := s.Doc.Save(req.Texte, req.Forcer); err != nil {
			return nil, err
		}
		return s.Info(false), nil

	case "viewer.recharger":
		if err := s.Doc.Reload(); err != nil {
			return nil, err
		}
		return s.Info(true), nil

	case "viewer.markdown":
		var req struct {
			Texte string `json:"texte"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		return mdview.Render([]byte(req.Texte), mdview.Options{LocalImage: s.localImage})

	case "viewer.json":
		var req struct {
			Texte   string `json:"texte"`
			Lisible bool   `json:"lisible"`
			Panneau string `json:"panneau"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		return s.AnalyzeJSON(req.Texte, req.Lisible, req.Panneau), nil

	case "viewer.jsonEnfants":
		var req struct {
			Indices []int `json:"indices"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		items := []jsonview.Item{}
		if s.jsonRoot != nil {
			if c, ok := jsonview.Children(s.jsonRoot, req.Indices); ok {
				items = c
			}
		}
		return items, nil

	case "viewer.jsonFiltre":
		var req struct {
			Texte string `json:"texte"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		items := []jsonview.Item{}
		if s.jsonRoot != nil && req.Texte != "" {
			if f := jsonview.Find(s.jsonRoot, req.Texte, 300); f != nil {
				items = f
			}
		}
		return items, nil

	case "viewer.jsonTransformer":
		var req struct {
			Texte     string `json:"texte"`
			Operation string `json:"operation"`
			Indent    int    `json:"indent"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		return Transform(req.Texte, req.Operation, req.Indent)

	case "viewer.lien":
		var req struct {
			Href string `json:"href"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		path, err := LinkPath(s.Doc.Path, req.Href)
		if err != nil {
			return nil, err
		}
		if s.OpenLink != nil {
			s.OpenLink(path)
		}
		return nil, nil

	case "viewer.externe":
		if s.Edit != nil {
			s.Edit(s.Doc.Path)
		}
		return nil, nil
	}
	return nil, fmt.Errorf("%w : %s", ErrUnknownMethod, method)
}

// localImage donne une adresse opaque a une image locale du document : un
// jeton par fichier, pour que ni « .. » ni un espace ne passent dans l'adresse.
func (s *Session) localImage(dest string) string {
	p, ok := ImagePath(s.Doc.Path, dest)
	if !ok {
		return ""
	}
	for t, q := range s.images {
		if q == p {
			return LocalPrefix + t
		}
	}
	if len(s.images) > 1000 {
		s.images = map[string]string{}
	}
	token := fmt.Sprintf("img-%d%s", len(s.images), strings.ToLower(filepath.Ext(p)))
	s.images[token] = p
	return LocalPrefix + token
}

// Transform met en forme un JSON : formater, compacter ou trier les cles.
func Transform(text, operation string, indent int) (map[string]string, error) {
	root, perr := jsonview.Parse(text)
	if perr != nil {
		return nil, fmt.Errorf("corrigez d'abord l'erreur : %s", perr.Error())
	}
	switch operation {
	case "formater":
		return map[string]string{"texte": jsonview.Format(root, indentOf(indent)).Text()}, nil
	case "compacter":
		return map[string]string{"texte": jsonview.Compact(root)}, nil
	case "trier":
		return map[string]string{"texte": jsonview.Format(jsonview.SortKeys(root), indentOf(indent)).Text()}, nil
	}
	return nil, fmt.Errorf("opération inconnue : « %s »", operation)
}

// AnalyzeJSON verifie le texte d'un JSON et rend ce que la page affiche :
// vue lisible, statistiques ou racine de l'arborescence selon le panneau.
// Arborescence et statistiques restent celles de la derniere version
// valide pendant que l'utilisateur corrige une erreur.
func (s *Session) AnalyzeJSON(text string, pretty bool, panel string) map[string]any {
	res := map[string]any{}
	root, perr := jsonview.Parse(text)
	fresh := false
	if perr != nil {
		res["valide"] = false
		res["erreur"] = perr
	} else {
		res["valide"] = true
		fresh = s.jsonRoot == nil || s.jsonText != text
		s.jsonRoot, s.jsonText, s.jsonAt = root, text, time.Now()
		// Format renseigne aussi la ligne lisible de chaque noeud, dont
		// l'arborescence a besoin pour s'y rendre.
		p := jsonview.Format(root, indentOf(s.Settings().JSONIndent))
		if pretty {
			res["lisible"] = p
		}
	}
	if s.jsonRoot != nil {
		res["valideLe"] = s.jsonAt.UnixMilli()
		switch panel {
		case "stats":
			res["stats"] = jsonview.ComputeStats(s.jsonText, s.jsonRoot)
		case "tree":
			children, _ := jsonview.Children(s.jsonRoot, nil)
			res["racine"] = map[string]any{"item": jsonview.Root(s.jsonRoot), "enfants": children}
			res["racineNouvelle"] = fresh
		}
	}
	return res
}
