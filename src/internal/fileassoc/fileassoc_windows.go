//go:build windows

package fileassoc

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// root precede tous les chemins du registre : vide en service, un dossier
// d'essai dans les tests (qui ne touchent jamais les vraies associations).
var root = ``

// notify previent l'explorateur d'un changement d'associations ; remplace par
// rien dans les tests.
var notify = func() {
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	const shcneAssocChanged = 0x08000000
	shell32.NewProc("SHChangeNotify").Call(shcneAssocChanged, 0, 0, 0)
}

func classes(sub string) string { return root + `Software\Classes\` + sub }

const (
	capabilities = `Software\ProcWatch\Capabilities`
	registered   = `Software\RegisteredApplications`
	fileExts     = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\`
)

func appKey(exe string) string { return classes(`Applications\` + filepath.Base(exe)) }

func setString(path, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("registre %s : %w", path, err)
	}
	defer k.Close()
	if err := k.SetStringValue(name, value); err != nil {
		return fmt.Errorf("registre %s : %w", path, err)
	}
	return nil
}

func getString(path, name string) (string, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	return v, err == nil
}

func hasValue(path, name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetValue(name, nil)
	return err == nil
}

func deleteValue(path, name string) {
	if k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue(name)
		k.Close()
	}
}

// deleteTree supprime une cle et ses sous-cles.
func deleteTree(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	subs, _ := k.ReadSubKeyNames(-1)
	k.Close()
	for _, s := range subs {
		if err := deleteTree(path + `\` + s); err != nil {
			return err
		}
	}
	err = registry.DeleteKey(registry.CURRENT_USER, path)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// Register inscrit ProcWatch pour un groupe : type de fichier (ProgID),
// presence dans « Ouvrir avec », declaration des capacites pour la page des
// applications par defaut.
func Register(g Group, exe string) error {
	cmd := Command(exe)
	icon := IconValue(g, exe)
	steps := []struct{ path, name, value string }{
		{classes(g.ProgID), "", g.Description},
		{classes(g.ProgID), "FriendlyTypeName", g.Description},
		{classes(g.ProgID + `\DefaultIcon`), "", icon},
		{classes(g.ProgID + `\shell\open\command`), "", cmd},
		{appKey(exe), "FriendlyAppName", AppName},
		{appKey(exe) + `\shell\open\command`, "", cmd},
		{root + capabilities, "ApplicationName", AppName},
		{root + capabilities, "ApplicationDescription", "Visionneuses Markdown, JSON, texte et NFO de ProcWatch"},
		{root + registered, AppName, capabilities},
	}
	for _, ext := range g.Exts {
		steps = append(steps,
			struct{ path, name, value string }{classes(ext + `\OpenWithProgids`), g.ProgID, ""},
			struct{ path, name, value string }{appKey(exe) + `\SupportedTypes`, ext, ""},
			struct{ path, name, value string }{root + capabilities + `\FileAssociations`, ext, g.ProgID},
		)
	}
	for _, s := range steps {
		if err := setString(s.path, s.name, s.value); err != nil {
			return err
		}
	}
	notify()
	return nil
}

// RefreshIcons remet a jour l'icone des types deja inscrits par cet
// executable (une inscription faite avant les icones par type pointait sur
// celle de l'application). Un type inscrit par un autre executable (autre
// copie, instance d'essai) n'est pas touche. Rend vrai si l'explorateur a
// ete prevenu d'un changement.
func RefreshIcons(exe string) (bool, error) {
	changed := false
	for _, g := range Groups {
		cmd, ok := getString(classes(g.ProgID+`\shell\open\command`), "")
		if !ok || !strings.EqualFold(cmd, Command(exe)) {
			continue
		}
		want := IconValue(g, exe)
		if cur, _ := getString(classes(g.ProgID+`\DefaultIcon`), ""); strings.EqualFold(cur, want) {
			continue
		}
		if err := setString(classes(g.ProgID+`\DefaultIcon`), "", want); err != nil {
			return changed, err
		}
		changed = true
	}
	if changed {
		notify()
	}
	return changed, nil
}

// userChoice rend le choix enregistre par l'utilisateur pour une extension
// (ProgID), s'il y en a un.
func userChoice(ext string) (string, bool) {
	return getString(root+fileExts+ext+`\UserChoice`, "ProgId")
}

// StateOf rend l'etat d'un groupe.
func StateOf(g Group) State {
	var st State
	if _, ok := getString(classes(g.ProgID+`\shell\open\command`), ""); ok {
		st.Proposed = true
		for _, ext := range g.Exts {
			if !hasValue(classes(ext+`\OpenWithProgids`), g.ProgID) {
				st.Proposed = false
			}
		}
	}
	ext := g.Exts[0]
	if choice, ok := userChoice(ext); ok {
		st.Default = strings.EqualFold(choice, g.ProgID)
	} else if v, ok := getString(classes(ext), ""); ok {
		st.Default = strings.EqualFold(v, g.ProgID)
	}
	return st
}

// SetDefault inscrit le groupe puis en fait l'application par defaut si
// Windows le permet (aucun choix enregistre par l'utilisateur) : direct vaut
// alors true. Sinon, l'appelant ouvre la page des parametres (SettingsURI).
func SetDefault(g Group, exe string) (direct bool, err error) {
	if err := Register(g, exe); err != nil {
		return false, err
	}
	for _, ext := range g.Exts {
		if _, ok := userChoice(ext); ok {
			return false, nil
		}
	}
	for _, ext := range g.Exts {
		if err := setString(classes(ext), "", g.ProgID); err != nil {
			return false, err
		}
	}
	notify()
	return true, nil
}

// Unregister retire toute inscription de ProcWatch. Les associations
// choisies par l'utilisateur dans les parametres de Windows ne sont pas
// touchees : Windows les ignore une fois le type de fichier disparu.
func Unregister(exe string) error {
	var firstErr error
	keep := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for _, g := range Groups {
		keep(deleteTree(classes(g.ProgID)))
		for _, ext := range g.Exts {
			deleteValue(classes(ext+`\OpenWithProgids`), g.ProgID)
			if v, ok := getString(classes(ext), ""); ok && strings.EqualFold(v, g.ProgID) {
				deleteValue(classes(ext), "")
			}
		}
	}
	keep(deleteTree(classes(`Applications\ProcWatch.exe`)))
	if exe != "" {
		keep(deleteTree(appKey(exe)))
	}
	keep(deleteTree(root + capabilities))
	deleteValue(root+registered, AppName)
	notify()
	return firstErr
}
