//go:build windows

package fileassoc

import (
	"testing"
)

// Les tests ecrivent sous HKCU\Software\ProcWatch-essai, jamais dans les
// vraies associations, et nettoient en partant.
func sandbox(t *testing.T) {
	t.Helper()
	const base = `Software\ProcWatch-essai`
	root = base + `\`
	notify = func() {}
	t.Cleanup(func() {
		_ = deleteTree(base)
		root = ``
	})
}

func TestRegisterStateUnregister(t *testing.T) {
	sandbox(t)
	const exe = `C:\Outils\ProcWatch\ProcWatch.exe`
	md, _ := Find("md")

	if st := StateOf(md); st.Proposed || st.Default {
		t.Fatalf("etat initial : %+v", st)
	}
	if err := Register(md, exe); err != nil {
		t.Fatal(err)
	}
	if st := StateOf(md); !st.Proposed || st.Default {
		t.Fatalf("apres inscription : %+v", st)
	}
	if v, _ := getString(classes(`ProcWatch.md\shell\open\command`), ""); v != `"C:\Outils\ProcWatch\ProcWatch.exe" "%1"` {
		t.Errorf("commande : %q", v)
	}
	if !hasValue(classes(`.markdown\OpenWithProgids`), "ProcWatch.md") {
		t.Error(".markdown absent de « Ouvrir avec »")
	}
	if v, _ := getString(root+registered, AppName); v != capabilities {
		t.Errorf("RegisteredApplications : %q", v)
	}
	if v, _ := getString(classes(`ProcWatch.md\DefaultIcon`), ""); v != `"C:\Outils\ProcWatch\ProcWatch.exe",1` {
		t.Errorf("icone du type : %q", v)
	}

	// Aucun choix de l'utilisateur : association directe.
	direct, err := SetDefault(md, exe)
	if err != nil || !direct {
		t.Fatalf("SetDefault : %v %v", direct, err)
	}
	if st := StateOf(md); !st.Default {
		t.Errorf("par defaut non signale : %+v", st)
	}

	// Choix deja fait par l'utilisateur (autre application) : Windows le
	// protege, il faut passer par les parametres.
	nfo, _ := Find("nfo")
	if err := setString(root+fileExts+`.nfo\UserChoice`, "ProgId", "Applications\\notepad.exe"); err != nil {
		t.Fatal(err)
	}
	direct, err = SetDefault(nfo, exe)
	if err != nil || direct {
		t.Fatalf("SetDefault protege : %v %v", direct, err)
	}
	if st := StateOf(nfo); !st.Proposed || st.Default {
		t.Errorf("nfo : %+v", st)
	}
	if v, ok := getString(classes(".nfo"), ""); ok && v != "" {
		t.Errorf("association forcee malgre le choix de l'utilisateur : %q", v)
	}

	if err := Unregister(exe); err != nil {
		t.Fatal(err)
	}
	if st := StateOf(md); st.Proposed || st.Default {
		t.Errorf("apres retrait : %+v", st)
	}
	if v, ok := getString(classes(".md"), ""); ok && v != "" {
		t.Errorf("association par defaut laissee : %q", v)
	}
	if hasValue(root+registered, AppName) {
		t.Error("RegisteredApplications laisse")
	}
}

// Inscription d'avant les icones par type : l'icone de l'application est
// remplacee par celle du type, seulement pour les types de cet executable.
func TestRefreshIcons(t *testing.T) {
	sandbox(t)
	const exe = `C:\Outils\ProcWatch\ProcWatch.exe`
	const other = `D:\Essai\ProcWatch.exe`
	md, _ := Find("md")
	nfo, _ := Find("nfo")
	if err := Register(md, exe); err != nil {
		t.Fatal(err)
	}
	if err := Register(nfo, other); err != nil {
		t.Fatal(err)
	}
	_ = setString(classes(`ProcWatch.md\DefaultIcon`), "", `"`+exe+`",0`)
	_ = setString(classes(`ProcWatch.nfo\DefaultIcon`), "", `"`+other+`",0`)

	changed, err := RefreshIcons(exe)
	if err != nil || !changed {
		t.Fatalf("RefreshIcons : %v %v", changed, err)
	}
	if v, _ := getString(classes(`ProcWatch.md\DefaultIcon`), ""); v != `"`+exe+`",1` {
		t.Errorf("md : %q", v)
	}
	if v, _ := getString(classes(`ProcWatch.nfo\DefaultIcon`), ""); v != `"`+other+`",0` {
		t.Errorf("type d'un autre executable modifie : %q", v)
	}
	if changed, _ := RefreshIcons(exe); changed {
		t.Error("seconde passe : changement signale sans raison")
	}
}
