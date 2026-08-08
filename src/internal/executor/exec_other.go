//go:build !windows

package executor

import "os/exec"

// Ces implementations n'existent que pour permettre la compilation et
// l'execution des tests unitaires hors Windows.

func comspecPath() string { return "/bin/sh" }

func powershellPath() string { return "/usr/bin/pwsh" }

func buildCmd(plan Plan, _ bool) *exec.Cmd {
	cmd := exec.Command("/bin/sh", "-c", plan.CmdLine)
	cmd.Dir = plan.WorkDir
	return cmd
}
