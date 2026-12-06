//go:build windows

package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// createNoWindow empeche l'allocation d'une console pour un programme console.
const createNoWindow = 0x08000000

func comspecPath() string {
	if v := strings.TrimSpace(os.Getenv("COMSPEC")); v != "" {
		return v
	}
	if root := os.Getenv("SystemRoot"); root != "" {
		return filepath.Join(root, "System32", "cmd.exe")
	}
	return "cmd.exe"
}

func powershellPath() string {
	if root := os.Getenv("SystemRoot"); root != "" {
		p := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if fileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		return p
	}
	return "powershell.exe"
}

// buildCmd assemble la commande a partir du plan.
//
// La ligne de commande est imposee via SysProcAttr.CmdLine plutot que par
// Cmd.Args : c'est le seul moyen de maitriser exactement les guillemets
// attendus par cmd.exe /s /c.
//
// Le masquage n'est applique qu'aux interpreteurs (cmd.exe, powershell.exe).
// Un executable lance directement conserve son comportement d'affichage :
// masquer la fenetre d'une application graphique demandee par l'utilisateur
// serait un contresens.
//
// L'environnement est celui de ProcWatch, moins les variables imposees par la
// bibliotheque WebView2 (voir scriptEnv).
func buildCmd(plan Plan, hideWindow bool) *exec.Cmd {
	cmd := &exec.Cmd{
		Path: plan.Exe,
		Dir:  plan.WorkDir,
		Env:  scriptEnv(os.Environ()),
	}

	attr := &syscall.SysProcAttr{CmdLine: plan.CmdLine}
	if hideWindow && plan.Kind != KindDirect {
		attr.HideWindow = true
		attr.CreationFlags |= createNoWindow
	}
	cmd.SysProcAttr = attr

	return cmd
}
