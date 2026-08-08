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

// systemProber interroge le noyau Windows.
//
// L'enumeration s'appuie sur Toolhelp32 : elle est peu couteuse et n'exige
// aucun privilege particulier. La lecture des lignes de commande, elle, ouvre
// chaque processus vise ; elle n'est donc effectuee qu'a la demande et son
// resultat est mis en cache pour toute la duree de vie du processus observe.
type systemProber struct {
	log *slog.Logger

	mu    sync.Mutex
	cache map[int32]cmdlineEntry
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
	return &systemProber{log: log, cache: make(map[int32]cmdlineEntry, 256)}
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
			out = append(out, Process{PID: pid, Name: name})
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
