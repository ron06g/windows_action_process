// Package executor transforme la chaine saisie par l'utilisateur en un
// processus Windows correctement lance, et l'execute sans jamais bloquer
// l'appelant.
//
// La construction de la ligne de commande (command.go) est volontairement
// separee de son execution (runner.go) : c'est la partie delicate - guillemets,
// chemins avec espaces, interpretation par cmd.exe - et elle est entierement
// couverte par des tests unitaires portables.
package executor

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

// Kind decrit la maniere de lancer la commande.
type Kind int

const (
	// KindDirect : executable lance directement par CreateProcess.
	KindDirect Kind = iota
	// KindCmd : passe par cmd.exe (scripts .bat/.cmd et commandes internes).
	KindCmd
	// KindPowerShell : passe par powershell.exe -File (scripts .ps1).
	KindPowerShell
)

func (k Kind) String() string {
	switch k {
	case KindCmd:
		return "cmd"
	case KindPowerShell:
		return "powershell"
	default:
		return "direct"
	}
}

// ErrEmptyCommand signale une commande vide.
var ErrEmptyCommand = errors.New("commande vide")

// Plan est le resultat de l'analyse d'une commande : tout ce dont
// CreateProcess a besoin.
type Plan struct {
	Kind Kind
	// Exe est le chemin de l'executable reellement lance (lpApplicationName).
	Exe string
	// CmdLine est la ligne de commande complete, argv[0] inclus, telle qu'elle
	// sera transmise a CreateProcess (lpCommandLine).
	CmdLine string
	// WorkDir est le repertoire de travail applique au processus.
	WorkDir string
	// Target est le fichier vise par la commande, s'il a pu etre resolu.
	Target string
}

// Resolver contient les dependances systeme de l'analyse. Les tests en
// fournissent une version simulee ; l'application utilise DefaultResolver.
type Resolver struct {
	FileExists func(path string) bool
	LookPath   func(name string) (string, error)
	Comspec    string
	PowerShell string
}

// DefaultResolver s'appuie sur le systeme de fichiers et le PATH reels.
func DefaultResolver() *Resolver {
	return &Resolver{
		FileExists: fileExists,
		LookPath:   exec.LookPath,
		Comspec:    comspecPath(),
		PowerShell: powershellPath(),
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// BuildPlan analyse la commande saisie par l'utilisateur.
//
// Trois formes sont acceptees :
//   - un chemin de fichier seul               C:\Tools\tv_on.bat
//   - un chemin suivi d'arguments             "C:\Mes outils\x.exe" -quiet
//   - une ligne de commande shell quelconque  taskkill /IM steam.exe /F
//
// workDir, s'il est vide, prend la valeur du repertoire du fichier cible ; le
// script peut ainsi referencer ses propres fichiers en chemin relatif.
func (r *Resolver) BuildPlan(command, workDir string) (Plan, error) {
	raw := strings.TrimSpace(command)
	if raw == "" {
		return Plan{}, ErrEmptyCommand
	}

	exePart, argsPart := splitCommand(raw, r.FileExists)
	resolved, ok := r.resolve(exePart)

	plan := Plan{WorkDir: workDir}

	if !ok {
		// Ni fichier ni programme du PATH : commande interne (echo, start,
		// timeout...) ou executable introuvable. cmd.exe tranchera et son
		// message d'erreur sera capture dans le journal.
		plan.Kind = KindCmd
		plan.Exe = r.comspec()
		plan.CmdLine = quoteArg(plan.Exe) + " /s /c " + `"` + raw + `"`
		return plan, nil
	}

	plan.Target = resolved
	if plan.WorkDir == "" {
		plan.WorkDir = dirOf(resolved)
	}

	switch strings.ToLower(extOf(resolved)) {
	case ".bat", ".cmd":
		plan.Kind = KindCmd
		plan.Exe = r.comspec()
		// Forme canonique acceptee par cmd.exe /s : la totalite de la commande
		// est encadree de guillemets, le chemin conserve les siens.
		inner := quoteArg(resolved)
		if argsPart != "" {
			inner += " " + argsPart
		}
		plan.CmdLine = quoteArg(plan.Exe) + " /s /c " + `"` + inner + `"`

	case ".ps1":
		plan.Kind = KindPowerShell
		plan.Exe = r.powershell()
		plan.CmdLine = quoteArg(plan.Exe) +
			" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File " + quoteArg(resolved)
		if argsPart != "" {
			plan.CmdLine += " " + argsPart
		}

	default:
		plan.Kind = KindDirect
		plan.Exe = resolved
		plan.CmdLine = quoteArg(resolved)
		if argsPart != "" {
			plan.CmdLine += " " + argsPart
		}
	}

	return plan, nil
}

func (r *Resolver) resolve(exePart string) (string, bool) {
	if exePart == "" {
		return "", false
	}
	if r.FileExists != nil && r.FileExists(exePart) {
		return exePart, true
	}
	if r.LookPath != nil {
		if p, err := r.LookPath(exePart); err == nil {
			return p, true
		}
	}
	return "", false
}

func (r *Resolver) comspec() string {
	if r.Comspec != "" {
		return r.Comspec
	}
	return "cmd.exe"
}

func (r *Resolver) powershell() string {
	if r.PowerShell != "" {
		return r.PowerShell
	}
	return "powershell.exe"
}

// splitCommand separe l'executable de ses arguments.
//
// Windows autorise les espaces dans les chemins sans guillemets ; on retient
// donc le plus long prefixe qui correspond a un fichier existant, exactement
// comme le fait l'explorateur. A defaut, on s'arrete au premier espace.
func splitCommand(s string, exists func(string) bool) (exe, args string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}

	if s[0] == '"' {
		if end := strings.IndexByte(s[1:], '"'); end >= 0 {
			return s[1 : end+1], strings.TrimSpace(s[end+2:])
		}
		return strings.Trim(s, `"`), ""
	}

	if exists != nil {
		if exists(s) {
			return s, ""
		}
		best := ""
		for i := 0; i < len(s); i++ {
			if s[i] != ' ' {
				continue
			}
			candidate := strings.TrimRight(s[:i], " ")
			if candidate != "" && exists(candidate) {
				best = candidate
			}
		}
		if best != "" {
			return best, strings.TrimSpace(s[len(best):])
		}
	}

	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], strings.TrimSpace(s[i+1:])
	}
	return s, ""
}

// quoteArg protege un argument selon les regles d'analyse de CommandLineToArgvW
// (doublement des antislash precedant un guillemet).
func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\v\"") {
		return s
	}

	var b strings.Builder
	b.Grow(len(s) + 8)
	b.WriteByte('"')

	slashes := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			slashes++
		case '"':
			for ; slashes >= 0; slashes-- {
				b.WriteByte('\\')
			}
			slashes = 0
			b.WriteByte('"')
			continue
		default:
			slashes = 0
		}
		b.WriteByte(c)
	}
	for ; slashes > 0; slashes-- {
		b.WriteByte('\\')
	}

	b.WriteByte('"')
	return b.String()
}

func extOf(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		if j := strings.LastIndexAny(path, `\/`); j > i {
			return ""
		}
		return path[i:]
	}
	return ""
}

func dirOf(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i > 0 {
		return path[:i]
	}
	return ""
}
