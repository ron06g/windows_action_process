//go:build windows

package executor

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRunSyncDoesNotWaitForResidentProgram protege la borne cmd.WaitDelay.
//
// Un script qui lance un programme avec "start /B" lui transmet par heritage
// les sorties standard, donc le tuyau de capture. Sans la borne, l'attente ne
// s'achevait qu'a la fermeture du programme lance : le bouton "Tester" restait
// muet jusqu'a ce que l'utilisateur quitte l'application demarree.
func TestRunSyncDoesNotWaitForResidentProgram(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "resident.bat")

	// ping tient lieu de programme resident : plusieurs secondes de vie, et il
	// ecrit sur la sortie standard, donc il la detient reellement.
	body := "@echo off\r\nstart \"\" /B ping -n 5 127.0.0.1\r\n"
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatalf("ecriture du script : %v", err)
	}

	r := New(nil, 0)

	// Le repertoire de travail est impose hors du dossier temporaire du test :
	// le programme resident en herite et empecherait sinon son nettoyage.
	spec := Spec{Command: script, WorkDir: os.TempDir(), HideWindow: true}

	started := time.Now()
	res := r.RunSync(context.Background(), spec)
	elapsed := time.Since(started)

	if res.Err != nil {
		t.Fatalf("execution en echec : %v", res.Err)
	}
	if !res.Detached {
		t.Fatal("le script laisse un programme resident : Detached attendu")
	}
	if elapsed > 3*time.Second {
		t.Fatalf("RunSync a attendu la fin du programme resident (%s)", elapsed)
	}
}

// OnDone recoit le resultat d'une execution asynchrone : un programme
// introuvable passe par cmd.exe, qui demarre, et l'erreur n'est connue qu'a
// la fin.
func TestRunReportsResult(t *testing.T) {
	r := New(nil, 0)
	done := make(chan Result, 1)
	r.Run(context.Background(), Spec{
		Command:    `C:\introuvable\absent.exe /x`,
		HideWindow: true,
		OnDone:     func(res Result) { done <- res },
	})
	select {
	case res := <-done:
		if res.Err == nil || res.Output == "" {
			t.Fatalf("echec attendu avec le message de cmd.exe : %+v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnDone non appele")
	}
}
