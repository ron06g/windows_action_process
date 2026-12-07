// Package config definit le modele de donnees de ProcWatch ainsi que sa
// serialisation JSON. Il ne depend d'aucun autre package du projet et reste
// portable (aucun appel Windows) afin de pouvoir etre teste partout.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Bornes appliquees aux valeurs numeriques de la configuration.
const (
	DefaultPollIntervalSeconds = 2
	MinPollIntervalSeconds     = 0.5
	MaxPollIntervalSeconds     = 3600

	DefaultInitDelaySeconds = 10
	MinInitDelaySeconds     = 0
	MaxInitDelaySeconds     = 3600

	MaxScriptTimeoutSeconds = 86400

	// DefaultLogLevel desactive le journal : rien n'est ecrit sur le disque
	// tant que l'utilisateur ne choisit pas un niveau.
	DefaultLogLevel = "off"
)

// Config est le contenu de config.json.
//
// Les trois champs du cahier des charges (poll_interval_seconds,
// notifications_enabled, watchers) conservent leur nom exact ; les champs
// supplementaires sont optionnels et disposent tous d'une valeur par defaut,
// de sorte qu'un fichier minimaliste reste valide.
type Config struct {
	// PollIntervalSeconds est la periode de scrutation des processus. La valeur
	// est un nombre de secondes, fractionnaire depuis l'ajout de la page
	// d'options (0.5 au minimum) ; les fichiers ecrits avec un entier restent
	// valides tels quels.
	PollIntervalSeconds float64 `json:"poll_interval_seconds"`
	// DetectionMode choisit la strategie de detection : "polling" (scrutation
	// periodique, defaut) ou "events" (le systeme notifie les changements ;
	// quasi aucune activite en arriere-plan). Vide vaut "polling".
	DetectionMode DetectionMode `json:"detection_mode,omitempty"`
	// NotificationsEnabled active les bulles de notification Windows.
	NotificationsEnabled bool `json:"notifications_enabled"`
	// NotifyLifecycle affiche une bulle au demarrage et a la fermeture de
	// ProcWatch (par Quitter).
	NotifyLifecycle bool `json:"notify_lifecycle"`
	// MonitoringEnabled memorise l'etat de l'interrupteur global du menu.
	MonitoringEnabled bool `json:"monitoring_enabled"`
	// InitDelaySeconds est le delai de grace applique au demarrage de
	// l'application : si le processus cible n'est toujours pas detecte apres ce
	// delai, InitScript est execute. Surchargeable par regle.
	InitDelaySeconds int `json:"init_delay_seconds"`
	// FireOnInitialState declenche StartScript si le processus est deja present
	// au demarrage de la surveillance. Desactive par defaut : au demarrage, on
	// se contente de photographier l'etat courant sans rien executer.
	FireOnInitialState bool `json:"fire_on_initial_state"`
	// HideScriptWindows masque la console des scripts .bat / .cmd / .ps1.
	HideScriptWindows bool `json:"hide_script_windows"`
	// ScriptTimeoutSeconds borne la duree d'un script (0 = aucune limite).
	ScriptTimeoutSeconds int `json:"script_timeout_seconds"`
	// LogLevel vaut off (defaut : aucun journal, aucun fichier), debug,
	// info, warn ou error.
	LogLevel string `json:"log_level"`
	// TrayLeftClick choisit l'action du clic gauche sur l'icone de
	// notification. Vide vaut "main_window", le comportement historique.
	TrayLeftClick TrayAction `json:"tray_left_click,omitempty"`
	// IdeaList regle la liste d'idees ouverte depuis l'icone.
	IdeaList IdeaListConfig `json:"idealist"`
	// Hotkeys regle les raccourcis clavier globaux.
	Hotkeys HotkeysConfig `json:"hotkeys"`
	// Viewers regle les visionneuses (Markdown, JSON, texte, NFO).
	Viewers ViewersConfig `json:"viewers"`
	// Watchers est la liste des regles de surveillance.
	Watchers []Watcher `json:"watchers"`
}

// ViewersConfig regle les visionneuses de fichiers.
type ViewersConfig struct {
	// LineNumbers affiche les numeros de ligne dans toutes les vues texte.
	LineNumbers bool `json:"line_numbers"`
	// WordWrap replie les lignes longues au lieu de les faire defiler.
	WordWrap bool   `json:"word_wrap"`
	Font     string `json:"font"`
	FontSize int    `json:"font_size"`
	// ReloadOnChange recharge un fichier modifie sur le disque, sauf si des
	// modifications sont en cours dans la fenetre.
	ReloadOnChange bool                 `json:"reload_on_change"`
	Markdown       MarkdownViewerConfig `json:"markdown"`
	JSON           JSONViewerConfig     `json:"json"`
	Text           TextViewerConfig     `json:"text"`
}

// MarkdownViewerConfig regle la visionneuse Markdown.
type MarkdownViewerConfig struct {
	// OpenMode : read (lecture), split (vue divisee) ou source (texte seul).
	OpenMode   string `json:"open_mode"`
	SyncScroll bool   `json:"sync_scroll"`
}

// JSONViewerConfig regle la visionneuse JSON.
type JSONViewerConfig struct {
	// OpenMode : pretty (lisible) ou raw (brut).
	OpenMode string `json:"open_mode"`
	// SidePanel : tree (arborescence), stats (statistiques) ou none.
	SidePanel string `json:"side_panel"`
	// Indent : 2 ou 4 espaces, 0 pour une tabulation.
	Indent int `json:"indent"`
}

// TextViewerConfig regle la visionneuse de texte et de NFO.
type TextViewerConfig struct {
	// TxtEncoding : auto, utf-8 ou windows-1252.
	TxtEncoding string `json:"txt_encoding"`
	// NfoEncoding : cp437, auto ou utf-8.
	NfoEncoding string `json:"nfo_encoding"`
	NfoDark     bool   `json:"nfo_dark"`
}

// Bornes et valeurs des visionneuses.
const (
	DefaultViewerFont     = "Cascadia Mono"
	DefaultViewerFontSize = 13
	MinViewerFontSize     = 8
	MaxViewerFontSize     = 32
)

// Valeurs admises des reglages a choix des visionneuses.
var (
	MarkdownOpenModes = []string{"read", "split", "source"}
	JSONOpenModes     = []string{"pretty", "raw"}
	JSONSidePanels    = []string{"tree", "stats", "none"}
	JSONIndents       = []int{2, 4, 0}
	TxtEncodings      = []string{"auto", "utf-8", "windows-1252"}
	NfoEncodings      = []string{"cp437", "auto", "utf-8"}
)

// defaultViewers rend les reglages livres des visionneuses.
func defaultViewers() ViewersConfig {
	return ViewersConfig{
		LineNumbers:    true,
		Font:           DefaultViewerFont,
		FontSize:       DefaultViewerFontSize,
		ReloadOnChange: true,
		Markdown:       MarkdownViewerConfig{OpenMode: "read", SyncScroll: true},
		JSON:           JSONViewerConfig{OpenMode: "pretty", SidePanel: "tree", Indent: 2},
		Text:           TextViewerConfig{TxtEncoding: "auto", NfoEncoding: "cp437", NfoDark: true},
	}
}

// normalize ramene les reglages des visionneuses dans leurs valeurs admises.
func (v *ViewersConfig) normalize() []string {
	var fixes []string
	def := defaultViewers()
	choice := func(name string, val *string, allowed []string, fallback string) {
		s := strings.ToLower(strings.TrimSpace(*val))
		for _, a := range allowed {
			if s == a {
				*val = s
				return
			}
		}
		if s != "" {
			fixes = append(fixes, fmt.Sprintf("viewers.%s=%q inconnu, %q applique", name, *val, fallback))
		}
		*val = fallback
	}
	v.Font = strings.TrimSpace(v.Font)
	if v.Font == "" {
		v.Font = def.Font
	}
	if v.FontSize < MinViewerFontSize || v.FontSize > MaxViewerFontSize {
		fixes = append(fixes, fmt.Sprintf("viewers.font_size=%d hors bornes [%d..%d], ramene a %d",
			v.FontSize, MinViewerFontSize, MaxViewerFontSize, def.FontSize))
		v.FontSize = def.FontSize
	}
	choice("markdown.open_mode", &v.Markdown.OpenMode, MarkdownOpenModes, def.Markdown.OpenMode)
	choice("json.open_mode", &v.JSON.OpenMode, JSONOpenModes, def.JSON.OpenMode)
	choice("json.side_panel", &v.JSON.SidePanel, JSONSidePanels, def.JSON.SidePanel)
	if v.JSON.Indent != 2 && v.JSON.Indent != 4 && v.JSON.Indent != 0 {
		fixes = append(fixes, fmt.Sprintf("viewers.json.indent=%d invalide (2, 4 ou 0 pour une tabulation), ramene a 2", v.JSON.Indent))
		v.JSON.Indent = def.JSON.Indent
	}
	choice("text.txt_encoding", &v.Text.TxtEncoding, TxtEncodings, def.Text.TxtEncoding)
	choice("text.nfo_encoding", &v.Text.NfoEncoding, NfoEncodings, def.Text.NfoEncoding)
	return fixes
}

// HotkeysConfig regle les raccourcis clavier globaux : actifs quelle que soit
// la fenetre au premier plan.
type HotkeysConfig struct {
	// Enabled coupe tous les raccourcis d'un coup, sans les supprimer.
	Enabled bool     `json:"enabled"`
	Items   []Hotkey `json:"items"`
}

// HotkeyKind est la nature de l'action d'un raccourci.
type HotkeyKind string

const (
	// HotkeyRun lance une commande, analysee comme les scripts des regles.
	HotkeyRun HotkeyKind = "run"
	// HotkeyType saisit un texte dans la fenetre au premier plan.
	HotkeyType HotkeyKind = "type"
	// HotkeyAction declenche une action de ProcWatch (voir AppAction).
	HotkeyAction HotkeyKind = "action"
)

// TypeMethod choisit la facon de saisir le texte d'un raccourci.
type TypeMethod string

const (
	// TypeKeystrokes simule la frappe caractere par caractere : fonctionne
	// partout, independamment de la disposition du clavier. Vide vaut
	// "keystrokes".
	TypeKeystrokes TypeMethod = "keystrokes"
	// TypePaste colle le texte via le presse-papier (plus rapide pour un long
	// texte), puis restaure le contenu precedent du presse-papier.
	TypePaste TypeMethod = "paste"
)

// AppAction est une action de ProcWatch declenchable par un raccourci.
type AppAction string

const (
	ActionIdeaList         AppAction = "idealist"
	ActionOptions          AppAction = "options"
	ActionMainWindow       AppAction = "main_window"
	ActionToggleMonitoring AppAction = "toggle_monitoring"
)

// Known indique une action prise en charge.
func (a AppAction) Known() bool {
	switch a {
	case ActionIdeaList, ActionOptions, ActionMainWindow, ActionToggleMonitoring:
		return true
	}
	return false
}

// Hotkey est un raccourci clavier global et son action.
type Hotkey struct {
	ID string `json:"id"`
	// Keys est la combinaison au format canonique, lisible et modifiable a la
	// main : modificateurs Ctrl, Alt, Shift, Win puis la touche, par exemple
	// "Ctrl+Alt+Win+0" (voir hotkeys.ParseCombo).
	Keys string `json:"keys"`
	// Label est la combinaison telle que l'utilisateur l'a tapee, pour
	// l'affichage : "Ctrl+Win+AltGr+@" s'inscrit "Ctrl+Alt+Win+0" sur un
	// clavier AZERTY (AltGr vaut Ctrl+Alt pour Windows).
	Label string     `json:"label,omitempty"`
	Kind  HotkeyKind `json:"kind"`
	// Command est la commande lancee (Kind "run").
	Command string `json:"command,omitempty"`
	// Text est le texte saisi (Kind "type"), variables comprises : {date},
	// {heure}, {presse-papier}.
	Text   string     `json:"text,omitempty"`
	Method TypeMethod `json:"method,omitempty"`
	// Action est l'action de ProcWatch declenchee (Kind "action").
	Action AppAction `json:"action,omitempty"`
	// Enabled desactive le raccourci sans le supprimer. Absent du JSON, le
	// raccourci est actif.
	Enabled bool `json:"enabled"`
}

// UnmarshalJSON donne a Enabled la valeur true lorsque la cle est absente,
// comme pour les regles.
func (h *Hotkey) UnmarshalJSON(data []byte) error {
	type alias Hotkey
	tmp := alias{Enabled: true}
	if err := json.Unmarshal(data, &tmp); err != nil {
		return err
	}
	*h = Hotkey(tmp)
	return nil
}

// NewHotkeyID genere un identifiant de raccourci libre au format "hk-001".
func NewHotkeyID(items []Hotkey) string {
	used := make(map[string]bool, len(items))
	for _, h := range items {
		used[strings.ToLower(h.ID)] = true
	}
	for i := 1; i <= 9999; i++ {
		id := fmt.Sprintf("hk-%03d", i)
		if !used[id] {
			return id
		}
	}
	return fmt.Sprintf("hk-%d", time.Now().UnixNano())
}

// IdeaListConfig regle IdeaList : une liste d'idees par fichier .md, un
// onglet par fichier.
type IdeaListConfig struct {
	// Enabled : desactivee, IdeaList n'est ni chargee ni proposee.
	Enabled bool `json:"enabled"`
	// Files sont les fichiers de liste, dans l'ordre des onglets. Un fichier
	// place dans un dossier synchronise (Google Drive, OneDrive) se partage
	// entre postes sans autre mecanisme.
	Files []string `json:"files"`
	// CloseOnBlur ferme la fenetre quand elle perd le focus, comme les
	// fenetres de la zone de notification de Windows.
	CloseOnBlur bool `json:"close_on_blur"`
	// NotifyExternal affiche une bulle quand un fichier de liste est modifie
	// hors d'IdeaList (autre poste, editeur, client de synchronisation).
	NotifyExternal bool `json:"notify_external"`
}

// TrayAction est l'action declenchee par un clic sur l'icone de notification.
type TrayAction string

const (
	// TrayMainWindow ouvre la fenetre principale (regles).
	TrayMainWindow TrayAction = "main_window"
	// TrayOptions ouvre la page d'options.
	TrayOptions TrayAction = "options"
	// TrayIdeaList ouvre IdeaList.
	TrayIdeaList TrayAction = "idealist"
	// TrayNone ne fait rien : seul le clic droit (menu) reste actif.
	TrayNone TrayAction = "none"
)

// Normalized ramene une valeur libre a l'une des actions connues.
func (t TrayAction) Normalized() TrayAction {
	switch TrayAction(strings.ToLower(strings.TrimSpace(string(t)))) {
	case TrayOptions:
		return TrayOptions
	case TrayIdeaList:
		return TrayIdeaList
	case TrayNone:
		return TrayNone
	default:
		return TrayMainWindow
	}
}

// DetectionMode est la strategie de veille du moteur.
type DetectionMode string

const (
	// DetectPolling scrute l'inventaire des processus a intervalle fixe.
	// Comportement historique, applique quand la cle est absente.
	DetectPolling DetectionMode = "polling"
	// DetectEvents s'appuie sur les notifications du systeme (WMI pour les
	// processus, hooks WinEvent pour les fenetres) : le moteur ne travaille
	// qu'aux changements, un balayage de securite espace le reste.
	DetectEvents DetectionMode = "events"
)

// Normalized ramene une valeur libre, saisie a la main dans le JSON, a l'un
// des deux modes connus.
func (m DetectionMode) Normalized() DetectionMode {
	if DetectionMode(strings.ToLower(strings.TrimSpace(string(m)))) == DetectEvents {
		return DetectEvents
	}
	return DetectPolling
}

// Label retourne le libelle affiche dans l'interface et le journal.
func (m DetectionMode) Label() string {
	if m.Normalized() == DetectEvents {
		return "evenements Windows"
	}
	return "scrutation periodique"
}

// InitCondition decide du sort du script d'initialisation lorsque la fenetre
// d'initialisation arrive a echeance, au demarrage de ProcWatch.
type InitCondition string

const (
	// InitIfAbsent ne declenche le script que si le processus est toujours
	// absent. Comportement historique, applique quand la cle est absente.
	InitIfAbsent InitCondition = "absent"
	// InitAlways declenche le script quel que soit l'etat du processus.
	InitAlways InitCondition = "always"
	// InitIfRunning ne declenche le script que si le processus est present.
	InitIfRunning InitCondition = "running"
)

// Normalized ramene une valeur libre, saisie a la main dans le JSON, a l'une
// des trois conditions connues.
func (c InitCondition) Normalized() InitCondition {
	switch InitCondition(strings.ToLower(strings.TrimSpace(string(c)))) {
	case InitAlways:
		return InitAlways
	case InitIfRunning:
		return InitIfRunning
	default:
		return InitIfAbsent
	}
}

// Label retourne le libelle affiche dans l'interface et le journal.
func (c InitCondition) Label() string {
	switch c.Normalized() {
	case InitAlways:
		return "a chaque demarrage"
	case InitIfRunning:
		return "si le processus est en cours"
	default:
		return "si le processus est absent"
	}
}

// Watcher est une regle de surveillance : un processus cible et les scripts a
// declencher sur ses transitions d'etat.
type Watcher struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ProcessName string `json:"process_name"`
	// CmdFilter restreint la detection aux processus dont la ligne de commande
	// contient ce texte (insensible a la casse). Prefixe par "re:", le reste
	// est interprete comme une expression reguliere.
	CmdFilter string `json:"cmd_filter,omitempty"`
	// WindowTitle restreint la detection aux processus possedant au moins une
	// fenetre dont le titre correspond. Meme convention que CmdFilter :
	// sous-chaine insensible a la casse, ou expression reguliere avec "re:".
	WindowTitle string `json:"window_title,omitempty"`
	// InitScript est execute une seule fois, InitDelaySeconds apres le
	// demarrage de ProcWatch, selon la condition InitCondition.
	InitScript string `json:"init_script,omitempty"`
	// InitCondition choisit le cas de declenchement de InitScript. Vide vaut
	// "absent", le comportement historique.
	InitCondition InitCondition `json:"init_condition,omitempty"`
	// StartScript est execute a l'apparition du processus.
	StartScript string `json:"start_script"`
	// StopScript est execute a sa disparition.
	StopScript string `json:"stop_script"`
	// InitDelaySeconds surcharge le delai global pour cette regle (0 = global).
	InitDelaySeconds int `json:"init_delay_seconds,omitempty"`
	// Enabled desactive la regle sans la supprimer. Absent du JSON, la regle
	// est consideree comme active.
	Enabled bool `json:"enabled"`
}

// UnmarshalJSON donne a Enabled la valeur true lorsque la cle est absente du
// fichier, afin qu'une regle saisie a la main ne soit pas silencieusement
// inactive.
func (w *Watcher) UnmarshalJSON(data []byte) error {
	type alias Watcher
	tmp := alias{Enabled: true}
	if err := json.Unmarshal(data, &tmp); err != nil {
		return err
	}
	*w = Watcher(tmp)
	return nil
}

// Default retourne la configuration livree a la premiere execution.
func Default() Config {
	return Config{
		PollIntervalSeconds:  DefaultPollIntervalSeconds,
		NotificationsEnabled: true,
		NotifyLifecycle:      true,
		MonitoringEnabled:    true,
		InitDelaySeconds:     DefaultInitDelaySeconds,
		FireOnInitialState:   false,
		HideScriptWindows:    true,
		ScriptTimeoutSeconds: 0,
		LogLevel:             DefaultLogLevel,
		IdeaList:             IdeaListConfig{Files: []string{}, CloseOnBlur: true, NotifyExternal: true},
		// Actifs par defaut : un raccourci ajoute dans les options fonctionne
		// sans autre manipulation. Sans raccourci, rien n'est charge.
		Hotkeys:  HotkeysConfig{Enabled: true, Items: []Hotkey{}},
		Viewers:  defaultViewers(),
		Watchers: []Watcher{},
	}
}

// Clone retourne une copie profonde, indispensable pour diffuser la
// configuration a plusieurs goroutines sans partage de memoire.
func (c Config) Clone() Config {
	out := c
	out.Watchers = append([]Watcher(nil), c.Watchers...)
	out.IdeaList.Files = append([]string(nil), c.IdeaList.Files...)
	out.Hotkeys.Items = append([]Hotkey(nil), c.Hotkeys.Items...)
	return out
}

// PollInterval retourne la periode de scrutation sous forme de duree.
func (c Config) PollInterval() time.Duration {
	return time.Duration(c.PollIntervalSeconds * float64(time.Second))
}

// ScriptTimeout retourne la limite de duree des scripts (0 = illimite).
func (c Config) ScriptTimeout() time.Duration {
	return time.Duration(c.ScriptTimeoutSeconds) * time.Second
}

// InitDelayFor retourne le delai de grace applicable a une regle donnee.
func (c Config) InitDelayFor(w Watcher) time.Duration {
	d := w.InitDelaySeconds
	if d <= 0 {
		d = c.InitDelaySeconds
	}
	if d < MinInitDelaySeconds {
		d = DefaultInitDelaySeconds
	}
	return time.Duration(d) * time.Second
}

// IndexByID retourne la position d'une regle, ou -1.
func (c Config) IndexByID(id string) int {
	for i := range c.Watchers {
		if c.Watchers[i].ID == id {
			return i
		}
	}
	return -1
}

// FindByID retourne une copie de la regle demandee.
func (c Config) FindByID(id string) (Watcher, bool) {
	if i := c.IndexByID(id); i >= 0 {
		return c.Watchers[i], true
	}
	return Watcher{}, false
}

// Upsert remplace la regle de meme identifiant, ou l'ajoute a la fin.
func (c *Config) Upsert(w Watcher) {
	if i := c.IndexByID(w.ID); i >= 0 {
		c.Watchers[i] = w
		return
	}
	c.Watchers = append(c.Watchers, w)
}

// Remove supprime une regle et indique si elle existait.
func (c *Config) Remove(id string) bool {
	i := c.IndexByID(id)
	if i < 0 {
		return false
	}
	c.Watchers = append(c.Watchers[:i], c.Watchers[i+1:]...)
	return true
}

// NewID genere un identifiant libre au format "rule-001".
func (c Config) NewID() string {
	used := make(map[string]bool, len(c.Watchers))
	for _, w := range c.Watchers {
		used[strings.ToLower(w.ID)] = true
	}
	for i := 1; i <= 9999; i++ {
		id := fmt.Sprintf("rule-%03d", i)
		if !used[id] {
			return id
		}
	}
	return fmt.Sprintf("rule-%d", time.Now().UnixNano())
}

// Normalize corrige en place les valeurs hors bornes et retourne la liste des
// corrections effectuees, destinee au journal. Un fichier legerement invalide
// ne doit jamais empecher l'application de demarrer.
func (c *Config) Normalize() []string {
	var fixes []string

	if c.PollIntervalSeconds < MinPollIntervalSeconds || c.PollIntervalSeconds > MaxPollIntervalSeconds {
		fixes = append(fixes, fmt.Sprintf("poll_interval_seconds=%g hors bornes [%g..%g], ramene a %g",
			c.PollIntervalSeconds, float64(MinPollIntervalSeconds), float64(MaxPollIntervalSeconds), float64(DefaultPollIntervalSeconds)))
		c.PollIntervalSeconds = DefaultPollIntervalSeconds
	}
	switch m := DetectionMode(strings.ToLower(strings.TrimSpace(string(c.DetectionMode)))); m {
	case "":
		// Cle absente : la scrutation par defaut s'applique sans l'ecrire.
	case DetectPolling, DetectEvents:
		c.DetectionMode = m
	default:
		fixes = append(fixes, fmt.Sprintf("detection_mode=%q inconnu, scrutation appliquee", string(c.DetectionMode)))
		c.DetectionMode = ""
	}
	if c.InitDelaySeconds < MinInitDelaySeconds || c.InitDelaySeconds > MaxInitDelaySeconds {
		fixes = append(fixes, fmt.Sprintf("init_delay_seconds=%d hors bornes [%d..%d], ramene a %d",
			c.InitDelaySeconds, MinInitDelaySeconds, MaxInitDelaySeconds, DefaultInitDelaySeconds))
		c.InitDelaySeconds = DefaultInitDelaySeconds
	}
	if c.ScriptTimeoutSeconds < 0 || c.ScriptTimeoutSeconds > MaxScriptTimeoutSeconds {
		fixes = append(fixes, fmt.Sprintf("script_timeout_seconds=%d invalide, ramene a 0 (illimite)", c.ScriptTimeoutSeconds))
		c.ScriptTimeoutSeconds = 0
	}
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "off", "debug", "info", "warn", "warning", "error":
		c.LogLevel = strings.ToLower(strings.TrimSpace(c.LogLevel))
	case "":
		c.LogLevel = DefaultLogLevel
	default:
		fixes = append(fixes, fmt.Sprintf("log_level=%q inconnu, ramene a %q", c.LogLevel, DefaultLogLevel))
		c.LogLevel = DefaultLogLevel
	}
	switch a := TrayAction(strings.ToLower(strings.TrimSpace(string(c.TrayLeftClick)))); a {
	case "":
		// Cle absente : l'action historique s'applique sans l'ecrire.
	case TrayMainWindow, TrayOptions, TrayIdeaList, TrayNone:
		c.TrayLeftClick = a
	default:
		fixes = append(fixes, fmt.Sprintf("tray_left_click=%q inconnu, %q applique", string(c.TrayLeftClick), string(TrayMainWindow)))
		c.TrayLeftClick = ""
	}
	// Fichiers d'IdeaList : chemins vides et doublons retires (sans
	// distinction de casse, comme le systeme de fichiers).
	files := make([]string, 0, len(c.IdeaList.Files))
	seenFiles := map[string]bool{}
	for _, f := range c.IdeaList.Files {
		f = strings.TrimSpace(f)
		if f == "" || seenFiles[strings.ToLower(f)] {
			continue
		}
		seenFiles[strings.ToLower(f)] = true
		files = append(files, f)
	}
	if len(files) != len(c.IdeaList.Files) {
		fixes = append(fixes, "idealist.files : chemins vides ou en double retires")
	}
	c.IdeaList.Files = files

	fixes = append(fixes, c.Hotkeys.normalize()...)
	fixes = append(fixes, c.Viewers.normalize()...)

	if c.Watchers == nil {
		c.Watchers = []Watcher{}
	}

	seen := make(map[string]bool, len(c.Watchers))
	for i := range c.Watchers {
		w := &c.Watchers[i]

		w.ID = strings.TrimSpace(w.ID)
		w.Name = strings.TrimSpace(w.Name)
		w.ProcessName = strings.TrimSpace(w.ProcessName)
		w.CmdFilter = strings.TrimSpace(w.CmdFilter)
		w.WindowTitle = strings.TrimSpace(w.WindowTitle)
		w.InitScript = strings.TrimSpace(w.InitScript)
		w.StartScript = strings.TrimSpace(w.StartScript)
		w.StopScript = strings.TrimSpace(w.StopScript)

		if w.ID == "" || seen[strings.ToLower(w.ID)] {
			old := w.ID
			w.ID = c.NewID()
			// NewID s'appuie sur la liste courante : on marque immediatement.
			fixes = append(fixes, fmt.Sprintf("regle %d : identifiant %q absent ou duplique, remplace par %q", i+1, old, w.ID))
		}
		seen[strings.ToLower(w.ID)] = true

		if w.Name == "" {
			w.Name = w.ProcessName
			if w.Name == "" {
				w.Name = w.ID
			}
		}
		switch cond := InitCondition(strings.ToLower(strings.TrimSpace(string(w.InitCondition)))); cond {
		case "":
			// Cle absente : la condition par defaut s'applique sans l'ecrire.
		case InitIfAbsent, InitAlways, InitIfRunning:
			w.InitCondition = cond
		default:
			fixes = append(fixes, fmt.Sprintf("regle %q : init_condition=%q inconnu, %q applique",
				w.Name, string(w.InitCondition), string(InitIfAbsent)))
			w.InitCondition = InitIfAbsent
		}
		if w.InitDelaySeconds < 0 || w.InitDelaySeconds > MaxInitDelaySeconds {
			fixes = append(fixes, fmt.Sprintf("regle %q : init_delay_seconds=%d invalide, delai global applique", w.Name, w.InitDelaySeconds))
			w.InitDelaySeconds = 0
		}
		if w.ProcessName == "" {
			fixes = append(fixes, fmt.Sprintf("regle %q : process_name vide, regle desactivee", w.Name))
			w.Enabled = false
		}
	}

	return fixes
}

// normalize corrige les raccourcis sans jamais en supprimer : un raccourci
// incoherent est desactive, l'utilisateur le retrouve dans les options. La
// combinaison elle-meme n'est verifiee qu'a l'enregistrement aupres de
// Windows (paquet hotkeys), qui signale l'erreur ligne par ligne.
func (h *HotkeysConfig) normalize() []string {
	var fixes []string
	if h.Items == nil {
		h.Items = []Hotkey{}
	}
	seen := make(map[string]bool, len(h.Items))
	for i := range h.Items {
		k := &h.Items[i]
		k.ID = strings.TrimSpace(k.ID)
		k.Keys = strings.TrimSpace(k.Keys)
		k.Label = strings.TrimSpace(k.Label)
		k.Command = strings.TrimSpace(k.Command)
		k.Action = AppAction(strings.ToLower(strings.TrimSpace(string(k.Action))))
		// Le texte a saisir garde ses espaces : ils font partie de la saisie.

		name := k.Label
		if name == "" {
			name = k.Keys
		}
		if name == "" {
			name = fmt.Sprintf("n°%d", i+1)
		}

		if k.ID == "" || seen[strings.ToLower(k.ID)] {
			old := k.ID
			k.ID = NewHotkeyID(h.Items)
			fixes = append(fixes, fmt.Sprintf("raccourci %s : identifiant %q absent ou duplique, remplace par %q", name, old, k.ID))
		}
		seen[strings.ToLower(k.ID)] = true

		switch kind := HotkeyKind(strings.ToLower(strings.TrimSpace(string(k.Kind)))); kind {
		case HotkeyRun, HotkeyType, HotkeyAction:
			k.Kind = kind
		default:
			if k.Enabled {
				fixes = append(fixes, fmt.Sprintf("raccourci %s : kind=%q inconnu, raccourci desactive", name, string(k.Kind)))
				k.Enabled = false
			}
		}
		switch m := TypeMethod(strings.ToLower(strings.TrimSpace(string(k.Method)))); m {
		case "", TypeKeystrokes, TypePaste:
			k.Method = m
		default:
			fixes = append(fixes, fmt.Sprintf("raccourci %s : method=%q inconnu, frappe simulee appliquee", name, string(k.Method)))
			k.Method = ""
		}
		if k.Kind == HotkeyAction && !k.Action.Known() && k.Enabled {
			fixes = append(fixes, fmt.Sprintf("raccourci %s : action=%q inconnue, raccourci desactive", name, string(k.Action)))
			k.Enabled = false
		}
		if k.Keys == "" && k.Enabled {
			fixes = append(fixes, fmt.Sprintf("raccourci %s : combinaison absente, raccourci desactive", name))
			k.Enabled = false
		}
	}
	return fixes
}

// Erreurs de validation retournees a l'interface graphique.
var (
	ErrNameRequired    = errors.New("le nom de la regle est obligatoire")
	ErrProcessRequired = errors.New("le nom du processus est obligatoire")
	ErrNoAction        = errors.New("renseignez au moins un script (init, start ou stop)")
	ErrBadFilter       = errors.New("le filtre d'arguments est une expression reguliere invalide")
)

// Validate applique les regles de saisie strictes du formulaire.
// Normalize reste tolerant ; Validate ne l'est pas.
func (w Watcher) Validate() error {
	if strings.TrimSpace(w.Name) == "" {
		return ErrNameRequired
	}
	if strings.TrimSpace(w.ProcessName) == "" {
		return ErrProcessRequired
	}
	if strings.TrimSpace(w.InitScript) == "" &&
		strings.TrimSpace(w.StartScript) == "" &&
		strings.TrimSpace(w.StopScript) == "" {
		return ErrNoAction
	}
	return nil
}

// ProcessBaseName retourne le nom de processus sans son chemin, afin que
// "C:\Program Files\Steam\steam.exe" et "steam.exe" s'affichent de la meme
// facon dans l'interface.
func (w Watcher) ProcessBaseName() string {
	name := strings.Trim(strings.TrimSpace(w.ProcessName), `"`)
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSpace(name)
}
