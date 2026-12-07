// Package options fait le lien entre la page d'options et la configuration :
// valeurs presentees a la page, modifications rapportees par elle.
//
// Il est portable et se teste sans Windows. L'affichage (webui) et le
// demarrage automatique (registre) restent dans ui ; ce paquet ne fait que
// traduire et valider.
//
// Les messages d'erreur sont des libelles d'interface, affiches tels quels
// dans la page : ils sont accentues.
package options

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"procwatch/internal/config"
	"procwatch/internal/hotkeys"
)

// Autostart est le mode de demarrage automatique choisi dans la page.
type Autostart string

const (
	// AutostartUser : a l'ouverture de la session de l'utilisateur courant.
	AutostartUser Autostart = "session"
	// AutostartMachine : a l'ouverture de toutes les sessions du poste.
	AutostartMachine Autostart = "machine"
	// AutostartNone : lancement a la main seulement.
	AutostartNone Autostart = "aucun"
)

// Valid indique un mode connu.
func (a Autostart) Valid() bool {
	return a == AutostartUser || a == AutostartMachine || a == AutostartNone
}

// AutostartFrom deduit le mode des inscriptions trouvees dans le registre.
// L'inscription machine l'emporte : c'est elle qui lance ProcWatch pour tous.
func AutostartFrom(userOn, machineOn bool) Autostart {
	switch {
	case machineOn:
		return AutostartMachine
	case userOn:
		return AutostartUser
	default:
		return AutostartNone
	}
}

// AutostartStatus decrit, pour la page, l'etat du demarrage automatique.
type AutostartStatus struct {
	// Etat vaut ok, neutre, attente, attention ou erreur.
	Etat  string `json:"etat"`
	Texte string `json:"texte"`
	// Cle designe l'inscription dans le registre, pour information.
	Cle string `json:"cle,omitempty"`
	// Reparer propose de reinscrire ProcWatch (inscription incoherente).
	Reparer bool `json:"reparer,omitempty"`
}

// Registered est l'etat lu dans les deux cles Run du registre.
type Registered struct {
	UserOn, MachineOn           bool
	UserCommand, MachineCommand string
}

// DescribeAutostart deduit le mode inscrit et sa description. expected est
// la commande que ProcWatch inscrirait aujourd'hui : une inscription qui en
// differe (executable deplace, autre configuration) est signalee.
func DescribeAutostart(r Registered, expected, name string) (Autostart, AutostartStatus) {
	mode := AutostartFrom(r.UserOn, r.MachineOn)
	switch {
	case r.UserOn && r.MachineOn:
		return mode, AutostartStatus{Etat: "attention", Reparer: true,
			Texte: "Inscrit deux fois (session et poste) : ProcWatch serait lancé deux fois."}
	case mode == AutostartNone:
		return mode, AutostartStatus{Etat: "neutre", Texte: "Aucun lancement automatique"}
	}

	key, command := `HKCU\…\Run\`+name, r.UserCommand
	if mode == AutostartMachine {
		key, command = `HKLM\…\Run\`+name, r.MachineCommand
	}
	if !strings.EqualFold(strings.TrimSpace(command), strings.TrimSpace(expected)) {
		return mode, AutostartStatus{Etat: "attention", Cle: key, Reparer: true,
			Texte: "L'inscription ne lance pas cet exécutable : à réinscrire."}
	}
	return mode, AutostartStatus{Etat: "ok", Cle: key, Texte: "✓ En place sur ce poste"}
}

// AutostartPending decrit l'attente de l'invite d'elevation (UAC).
func AutostartPending(name string) AutostartStatus {
	return AutostartStatus{Etat: "attente", Cle: `HKLM\…\Run\` + name,
		Texte: "En attente de l'élévation (invite Windows)…"}
}

// AutostartFailure decrit un echec d'inscription.
func AutostartFailure(err error) AutostartStatus {
	return AutostartStatus{Etat: "erreur", Texte: "✕ " + err.Error()}
}

// AutostartRefused decrit le refus de l'invite d'elevation.
func AutostartRefused() AutostartStatus {
	return AutostartStatus{Etat: "attention",
		Texte: "Élévation refusée : le démarrage pour toutes les sessions n'a pas été modifié."}
}

// Values sont les reglages presentes a la page.
type Values struct {
	Demarrage           Autostart   `json:"demarrage"`
	ClicGauche          string      `json:"clicGauche"`
	Notifications       bool        `json:"notifications"`
	NotifDemarrage      bool        `json:"notifDemarrage"`
	Detection           string      `json:"detection"`
	Intervalle          float64     `json:"intervalle"`
	DelaiInit           int         `json:"delaiInit"`
	DeclencherSiPresent bool        `json:"declencherSiPresent"`
	MasquerConsoles     bool        `json:"masquerConsoles"`
	DureeMaxScript      int         `json:"dureeMaxScript"`
	NiveauJournal       string      `json:"niveauJournal"`
	IdeaList            bool        `json:"idealist"`
	IdeaListFichiers    []string    `json:"idealistFichiers"`
	IdeaListFermer      bool        `json:"idealistFermer"`
	IdeaListNotif       bool        `json:"idealistNotif"`
	Raccourcis          bool        `json:"raccourcis"`
	RaccourcisListe     []Raccourci `json:"raccourcisListe"`
	VisNumeros          bool        `json:"visNumeros"`
	VisRetour           bool        `json:"visRetour"`
	VisPolice           string      `json:"visPolice"`
	VisTaille           int         `json:"visTaille"`
	VisRecharger        bool        `json:"visRecharger"`
	MdOuverture         string      `json:"mdOuverture"`
	MdSynchro           bool        `json:"mdSynchro"`
	JSONOuverture       string      `json:"jsonOuverture"`
	JSONPanneau         string      `json:"jsonPanneau"`
	JSONIndent          int         `json:"jsonIndent"`
	TxtEncodage         string      `json:"txtEncodage"`
	NfoEncodage         string      `json:"nfoEncodage"`
	NfoSombre           bool        `json:"nfoSombre"`
}

// Raccourci est un raccourci clavier tel que la page l'affiche et le modifie.
// Type, methode et action portent les valeurs de la configuration (run, type,
// action ; keystrokes, paste ; idealist...).
type Raccourci struct {
	ID       string `json:"id"`
	Touches  string `json:"touches"`
	Libelle  string `json:"libelle"`
	Type     string `json:"type"`
	Commande string `json:"commande"`
	Texte    string `json:"texte"`
	Methode  string `json:"methode"`
	Action   string `json:"action"`
	Actif    bool   `json:"actif"`
}

// FromConfig construit les valeurs presentees a partir de la configuration
// et du mode de demarrage automatique inscrit.
func FromConfig(cfg config.Config, autostart Autostart) Values {
	return Values{
		Demarrage:           autostart,
		ClicGauche:          string(cfg.TrayLeftClick.Normalized()),
		Notifications:       cfg.NotificationsEnabled,
		NotifDemarrage:      cfg.NotifyLifecycle,
		Detection:           string(cfg.DetectionMode.Normalized()),
		Intervalle:          cfg.PollIntervalSeconds,
		DelaiInit:           cfg.InitDelaySeconds,
		DeclencherSiPresent: cfg.FireOnInitialState,
		MasquerConsoles:     cfg.HideScriptWindows,
		DureeMaxScript:      cfg.ScriptTimeoutSeconds,
		NiveauJournal:       logLevel(cfg.LogLevel),
		IdeaList:            cfg.IdeaList.Enabled,
		IdeaListFichiers:    append([]string{}, cfg.IdeaList.Files...),
		IdeaListFermer:      cfg.IdeaList.CloseOnBlur,
		IdeaListNotif:       cfg.IdeaList.NotifyExternal,
		Raccourcis:          cfg.Hotkeys.Enabled,
		RaccourcisListe:     shortcutsFrom(cfg.Hotkeys.Items),
		VisNumeros:          cfg.Viewers.LineNumbers,
		VisRetour:           cfg.Viewers.WordWrap,
		VisPolice:           cfg.Viewers.Font,
		VisTaille:           cfg.Viewers.FontSize,
		VisRecharger:        cfg.Viewers.ReloadOnChange,
		MdOuverture:         cfg.Viewers.Markdown.OpenMode,
		MdSynchro:           cfg.Viewers.Markdown.SyncScroll,
		JSONOuverture:       cfg.Viewers.JSON.OpenMode,
		JSONPanneau:         cfg.Viewers.JSON.SidePanel,
		JSONIndent:          cfg.Viewers.JSON.Indent,
		TxtEncodage:         cfg.Viewers.Text.TxtEncoding,
		NfoEncodage:         cfg.Viewers.Text.NfoEncoding,
		NfoSombre:           cfg.Viewers.Text.NfoDark,
	}
}

func shortcutsFrom(items []config.Hotkey) []Raccourci {
	out := make([]Raccourci, 0, len(items))
	for _, h := range items {
		label := h.Label
		if label == "" {
			// Raccourci saisi a la main dans le fichier.
			label = h.Keys
			if c, err := hotkeys.ParseCombo(h.Keys); err == nil {
				label = hotkeys.DisplayLabel(c, nil)
			}
		}
		method := string(h.Method)
		if method == "" {
			method = string(config.TypeKeystrokes)
		}
		out = append(out, Raccourci{
			ID: h.ID, Touches: h.Keys, Libelle: label, Type: string(h.Kind),
			Commande: h.Command, Texte: h.Text, Methode: method, Action: string(h.Action),
			Actif: h.Enabled,
		})
	}
	return out
}

// hotkeysFrom traduit la liste de la page en raccourcis de la configuration.
// Les champs sans rapport avec le type d'action sont vides, pour que le
// fichier reste lisible ; un raccourci nouveau recoit son identifiant.
func hotkeysFrom(list []Raccourci) []config.Hotkey {
	out := make([]config.Hotkey, 0, len(list))
	for _, r := range list {
		h := config.Hotkey{
			ID: strings.TrimSpace(r.ID), Keys: r.Touches, Label: strings.TrimSpace(r.Libelle),
			Kind: config.HotkeyKind(r.Type), Enabled: r.Actif,
		}
		switch h.Kind {
		case config.HotkeyRun:
			h.Command = strings.TrimSpace(r.Commande)
		case config.HotkeyType:
			h.Text = r.Texte
			h.Method = config.TypeMethod(r.Methode)
		case config.HotkeyAction:
			h.Action = config.AppAction(r.Action)
		}
		if h.ID == "" {
			h.ID = config.NewHotkeyID(out)
		}
		out = append(out, h)
	}
	return out
}

// logLevel ramene l'alias "warning", admis dans le fichier, a "warn".
func logLevel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "warning" {
		return "warn"
	}
	if s == "" {
		return config.DefaultLogLevel
	}
	return s
}

// Patch porte les seuls reglages modifies dans la page ; un champ absent
// (nil) est inchange.
type Patch struct {
	Demarrage           *Autostart   `json:"demarrage,omitempty"`
	ClicGauche          *string      `json:"clicGauche,omitempty"`
	Notifications       *bool        `json:"notifications,omitempty"`
	NotifDemarrage      *bool        `json:"notifDemarrage,omitempty"`
	Detection           *string      `json:"detection,omitempty"`
	Intervalle          *float64     `json:"intervalle,omitempty"`
	DelaiInit           *int         `json:"delaiInit,omitempty"`
	DeclencherSiPresent *bool        `json:"declencherSiPresent,omitempty"`
	MasquerConsoles     *bool        `json:"masquerConsoles,omitempty"`
	DureeMaxScript      *int         `json:"dureeMaxScript,omitempty"`
	NiveauJournal       *string      `json:"niveauJournal,omitempty"`
	IdeaList            *bool        `json:"idealist,omitempty"`
	IdeaListFichiers    *[]string    `json:"idealistFichiers,omitempty"`
	IdeaListFermer      *bool        `json:"idealistFermer,omitempty"`
	IdeaListNotif       *bool        `json:"idealistNotif,omitempty"`
	Raccourcis          *bool        `json:"raccourcis,omitempty"`
	RaccourcisListe     *[]Raccourci `json:"raccourcisListe,omitempty"`
	VisNumeros          *bool        `json:"visNumeros,omitempty"`
	VisRetour           *bool        `json:"visRetour,omitempty"`
	VisPolice           *string      `json:"visPolice,omitempty"`
	VisTaille           *int         `json:"visTaille,omitempty"`
	VisRecharger        *bool        `json:"visRecharger,omitempty"`
	MdOuverture         *string      `json:"mdOuverture,omitempty"`
	MdSynchro           *bool        `json:"mdSynchro,omitempty"`
	JSONOuverture       *string      `json:"jsonOuverture,omitempty"`
	JSONPanneau         *string      `json:"jsonPanneau,omitempty"`
	JSONIndent          *int         `json:"jsonIndent,omitempty"`
	TxtEncodage         *string      `json:"txtEncodage,omitempty"`
	NfoEncodage         *string      `json:"nfoEncodage,omitempty"`
	NfoSombre           *bool        `json:"nfoSombre,omitempty"`
}

// TouchesConfig indique si le patch modifie la configuration. Le demarrage
// automatique, qui vit dans le registre, n'en fait pas partie.
func (p Patch) TouchesConfig() bool {
	return p.ClicGauche != nil || p.Notifications != nil || p.NotifDemarrage != nil || p.Detection != nil ||
		p.Intervalle != nil || p.DelaiInit != nil || p.DeclencherSiPresent != nil ||
		p.MasquerConsoles != nil || p.DureeMaxScript != nil || p.NiveauJournal != nil ||
		p.IdeaList != nil || p.IdeaListFichiers != nil || p.IdeaListFermer != nil || p.IdeaListNotif != nil ||
		p.Raccourcis != nil || p.RaccourcisListe != nil || p.touchesViewers()
}

func (p Patch) touchesViewers() bool {
	return p.VisNumeros != nil || p.VisRetour != nil || p.VisPolice != nil || p.VisTaille != nil ||
		p.VisRecharger != nil || p.MdOuverture != nil || p.MdSynchro != nil || p.JSONOuverture != nil ||
		p.JSONPanneau != nil || p.JSONIndent != nil || p.TxtEncodage != nil || p.NfoEncodage != nil || p.NfoSombre != nil
}

// applyViewers applique les reglages des visionneuses, valides un a un.
func (p Patch) applyViewers(v *config.ViewersConfig) error {
	choice := func(val *string, allowed []string, label string, dst *string) error {
		if val == nil {
			return nil
		}
		for _, a := range allowed {
			if *val == a {
				*dst = a
				return nil
			}
		}
		return fmt.Errorf("%s inconnu : « %s »", label, *val)
	}
	setBool := func(val *bool, dst *bool) {
		if val != nil {
			*dst = *val
		}
	}
	setBool(p.VisNumeros, &v.LineNumbers)
	setBool(p.VisRetour, &v.WordWrap)
	setBool(p.VisRecharger, &v.ReloadOnChange)
	setBool(p.MdSynchro, &v.Markdown.SyncScroll)
	setBool(p.NfoSombre, &v.Text.NfoDark)
	if p.VisPolice != nil {
		f := strings.TrimSpace(*p.VisPolice)
		if f == "" || len(f) > 64 {
			return fmt.Errorf("nom de police invalide : « %s »", *p.VisPolice)
		}
		v.Font = f
	}
	if p.VisTaille != nil {
		if *p.VisTaille < config.MinViewerFontSize || *p.VisTaille > config.MaxViewerFontSize {
			return fmt.Errorf("la taille du texte doit être comprise entre %d et %d", config.MinViewerFontSize, config.MaxViewerFontSize)
		}
		v.FontSize = *p.VisTaille
	}
	if p.JSONIndent != nil {
		if *p.JSONIndent != 2 && *p.JSONIndent != 4 && *p.JSONIndent != 0 {
			return fmt.Errorf("indentation inconnue : %d", *p.JSONIndent)
		}
		v.JSON.Indent = *p.JSONIndent
	}
	for _, c := range []error{
		choice(p.MdOuverture, config.MarkdownOpenModes, "affichage Markdown", &v.Markdown.OpenMode),
		choice(p.JSONOuverture, config.JSONOpenModes, "affichage JSON", &v.JSON.OpenMode),
		choice(p.JSONPanneau, config.JSONSidePanels, "panneau JSON", &v.JSON.SidePanel),
		choice(p.TxtEncodage, config.TxtEncodings, "encodage des .txt", &v.Text.TxtEncoding),
		choice(p.NfoEncodage, config.NfoEncodings, "encodage des .nfo", &v.Text.NfoEncoding),
	} {
		if c != nil {
			return c
		}
	}
	return nil
}

// ValidateAutostart verifie le mode de demarrage demande, s'il y en a un.
func (p Patch) ValidateAutostart() error {
	if p.Demarrage != nil && !p.Demarrage.Valid() {
		return fmt.Errorf("mode de démarrage automatique inconnu : « %s »", *p.Demarrage)
	}
	return nil
}

// Apply valide le patch puis l'applique a la configuration. Rien n'est
// modifie si une seule valeur est invalide : la page affiche l'erreur et
// l'utilisateur corrige.
func (p Patch) Apply(cfg *config.Config) error {
	next := cfg.Clone()

	if p.ClicGauche != nil {
		a := config.TrayAction(*p.ClicGauche)
		if a.Normalized() != a {
			return fmt.Errorf("action de clic inconnue : « %s »", *p.ClicGauche)
		}
		next.TrayLeftClick = a
	}
	if p.Notifications != nil {
		next.NotificationsEnabled = *p.Notifications
	}
	if p.NotifDemarrage != nil {
		next.NotifyLifecycle = *p.NotifDemarrage
	}
	if p.Detection != nil {
		m := config.DetectionMode(*p.Detection)
		if m != config.DetectPolling && m != config.DetectEvents {
			return fmt.Errorf("mode de détection inconnu : « %s »", *p.Detection)
		}
		next.DetectionMode = m
	}
	if p.Intervalle != nil {
		v := *p.Intervalle
		if v < config.MinPollIntervalSeconds || v > config.MaxPollIntervalSeconds {
			return fmt.Errorf("l'intervalle de scrutation doit être compris entre %s et %s secondes",
				frenchNumber(config.MinPollIntervalSeconds), frenchNumber(config.MaxPollIntervalSeconds))
		}
		next.PollIntervalSeconds = v
	}
	if p.DelaiInit != nil {
		v := *p.DelaiInit
		if v < config.MinInitDelaySeconds || v > config.MaxInitDelaySeconds {
			return fmt.Errorf("le délai d'initialisation doit être compris entre %d et %d secondes",
				config.MinInitDelaySeconds, config.MaxInitDelaySeconds)
		}
		next.InitDelaySeconds = v
	}
	if p.DeclencherSiPresent != nil {
		next.FireOnInitialState = *p.DeclencherSiPresent
	}
	if p.MasquerConsoles != nil {
		next.HideScriptWindows = *p.MasquerConsoles
	}
	if p.DureeMaxScript != nil {
		v := *p.DureeMaxScript
		if v < 0 || v > config.MaxScriptTimeoutSeconds {
			return fmt.Errorf("la durée maximale d'un script doit être comprise entre 0 (illimitée) et %d secondes",
				config.MaxScriptTimeoutSeconds)
		}
		next.ScriptTimeoutSeconds = v
	}
	if p.NiveauJournal != nil {
		switch v := *p.NiveauJournal; v {
		case "off", "debug", "info", "warn", "error":
			next.LogLevel = v
		default:
			return fmt.Errorf("niveau de journal inconnu : « %s »", v)
		}
	}
	if p.IdeaList != nil {
		next.IdeaList.Enabled = *p.IdeaList
	}
	if p.IdeaListFermer != nil {
		next.IdeaList.CloseOnBlur = *p.IdeaListFermer
	}
	if p.IdeaListNotif != nil {
		next.IdeaList.NotifyExternal = *p.IdeaListNotif
	}
	if p.IdeaListFichiers != nil {
		files, err := validateListFiles(*p.IdeaListFichiers)
		if err != nil {
			return err
		}
		next.IdeaList.Files = files
	}
	if p.Raccourcis != nil {
		next.Hotkeys.Enabled = *p.Raccourcis
	}
	if p.RaccourcisListe != nil {
		items, err := hotkeys.Validate(hotkeysFrom(*p.RaccourcisListe))
		if err != nil {
			return err
		}
		next.Hotkeys.Items = items
	}
	if err := p.applyViewers(&next.Viewers); err != nil {
		return err
	}

	*cfg = next
	return nil
}

// validateListFiles verifie les fichiers d'IdeaList : chemins complets vers
// des fichiers Markdown, sans doublon.
func validateListFiles(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, f := range in {
		f = strings.TrimSpace(f)
		if !filepath.IsAbs(f) {
			return nil, fmt.Errorf("chemin incomplet : « %s »", f)
		}
		if ext := strings.ToLower(filepath.Ext(f)); ext != ".md" && ext != ".markdown" {
			return nil, fmt.Errorf("« %s » n'est pas un fichier Markdown (.md)", filepath.Base(f))
		}
		if seen[strings.ToLower(f)] {
			return nil, fmt.Errorf("« %s » figure deux fois dans la liste", filepath.Base(f))
		}
		seen[strings.ToLower(f)] = true
		out = append(out, f)
	}
	return out, nil
}

// frenchNumber ecrit un nombre avec la virgule decimale.
func frenchNumber(v float64) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', -1, 64), ".", ",", 1)
}
