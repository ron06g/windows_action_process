//go:build windows

package proc

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"syscall"
	"unsafe"

	"github.com/shirou/gopsutil/v3/process"
	"golang.org/x/sys/windows"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
)

// systemProber interroge le noyau Windows.
//
// L'enumeration des processus s'appuie sur Toolhelp32 : elle est peu couteuse
// et n'exige aucun privilege particulier. La lecture des lignes de commande,
// elle, ouvre chaque processus vise ; elle n'est donc effectuee qu'a la demande
// et son resultat est mis en cache pour toute la duree de vie du processus
// observe.
type systemProber struct {
	log *slog.Logger

	mu    sync.Mutex
	cache map[int32]cmdlineEntry

	// L'enumeration des fenetres reutilise une unique fonction de rappel :
	// windows.NewCallback alloue un tremplin qui n'est jamais libere, en creer
	// un par appel epuiserait le quota du processus.
	windowsMu  sync.Mutex
	windowsCB  uintptr
	windowsBuf []Window
}

type cmdlineEntry struct {
	value string
	err   error
}

// NewSystemProber construit l'inventaire natif Windows.
func NewSystemProber(log *slog.Logger) Prober {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	p := &systemProber{log: log, cache: make(map[int32]cmdlineEntry, 256)}
	p.windowsCB = windows.NewCallback(p.collectWindow)
	return p
}

// List enumere les processus via un instantane Toolhelp32.
func (p *systemProber) List() ([]Process, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("instantane des processus : %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := windows.Process32First(snapshot, &entry); err != nil {
		if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
			return nil, nil
		}
		return nil, fmt.Errorf("lecture du premier processus : %w", err)
	}

	out := make([]Process, 0, 320)
	alive := make(map[int32]struct{}, 320)

	for {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if name != "" {
			pid := int32(entry.ProcessID)
			out = append(out, Process{
				PID:       pid,
				Name:      name,
				ParentPID: int32(entry.ParentProcessID),
			})
			alive[pid] = struct{}{}
		}

		if err := windows.Process32Next(snapshot, &entry); err != nil {
			if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
				break
			}
			// L'instantane est fige : une erreur ici est anormale mais ne doit
			// pas interrompre la surveillance, on exploite ce qui a ete lu.
			p.log.Warn("parcours de la liste des processus interrompu", "erreur", err)
			break
		}
	}

	p.evict(alive)
	return out, nil
}

// Cmdline retourne la ligne de commande d'un processus, avec mise en cache.
//
// Un echec (processus protege, elevation requise, processus deja termine) est
// memorise au meme titre qu'un succes : reessayer a chaque cycle couterait du
// temps processeur pour rien.
func (p *systemProber) Cmdline(pid int32) (string, error) {
	p.mu.Lock()
	entry, cached := p.cache[pid]
	p.mu.Unlock()
	if cached {
		return entry.value, entry.err
	}

	value, err := readCmdline(pid)
	if err != nil {
		p.log.Debug("ligne de commande illisible", "pid", pid, "erreur", err)
	}

	p.mu.Lock()
	p.cache[pid] = cmdlineEntry{value: value, err: err}
	p.mu.Unlock()

	return value, err
}

// Windows enumere les fenetres de premier niveau visibles et titrees.
func (p *systemProber) Windows() ([]Window, error) {
	p.windowsMu.Lock()
	defer p.windowsMu.Unlock()

	p.windowsBuf = p.windowsBuf[:0]

	if err := windows.EnumWindows(p.windowsCB, nil); err != nil && len(p.windowsBuf) == 0 {
		return nil, fmt.Errorf("enumeration des fenetres : %w", err)
	}

	out := make([]Window, len(p.windowsBuf))
	copy(out, p.windowsBuf)
	return out, nil
}

// collectWindow est la fonction de rappel de EnumWindows. Elle retourne
// toujours 1 pour poursuivre l'enumeration.
func (p *systemProber) collectWindow(hwnd windows.HWND, _ uintptr) uintptr {
	if !windows.IsWindowVisible(hwnd) {
		return 1
	}
	title := windowText(hwnd)
	if title == "" {
		return 1
	}

	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
		return 1
	}

	p.windowsBuf = append(p.windowsBuf, Window{PID: int32(pid), Title: title})
	return 1
}

func windowText(hwnd windows.HWND) string {
	length, _, _ := procGetWindowTextLengthW.Call(uintptr(hwnd))
	if length == 0 {
		return ""
	}

	buf := make([]uint16, length+1)
	copied, _, _ := procGetWindowTextW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if copied == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:copied])
}

func readCmdline(pid int32) (string, error) {
	handle, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	line, err := handle.Cmdline()
	if err != nil {
		return "", err
	}
	return line, nil
}

// evict purge les entrees de cache dont le PID a disparu, afin d'eviter toute
// confusion en cas de reutilisation d'identifiant par le systeme.
func (p *systemProber) evict(alive map[int32]struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for pid := range p.cache {
		if _, ok := alive[pid]; !ok {
			delete(p.cache, pid)
		}
	}
}
