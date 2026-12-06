//go:build windows

package hotkeys

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procEnumClipboardFormats       = user32.NewProc("EnumClipboardFormats")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")

	gdi32                 = windows.NewLazySystemDLL("gdi32.dll")
	procCopyEnhMetaFileW  = gdi32.NewProc("CopyEnhMetaFileW")
	procDeleteEnhMetaFile = gdi32.NewProc("DeleteEnhMetaFile")
)

const (
	cfUnicodeText = 13
	cfEnhMetaFile = 14
	gmemMoveable  = 0x0002

	// pasteSettle laisse a l'application le temps de lire le presse-papier
	// apres Ctrl+V, avant que son contenu precedent ne soit restaure. Aucun
	// signal ne dit quand elle l'a lu.
	pasteSettle = 400 * time.Millisecond
	// maxSaved borne le contenu precedent conserve en memoire (une capture
	// d'ecran pese quelques Mo).
	maxSaved = 64 << 20
)

var errClipboardTooLarge = errors.New("presse-papier trop volumineux pour être préservé")

// excludeFormat demande aux observateurs du presse-papier d'ignorer un
// contenu ; c'est le premier des privacyFormats.
const excludeFormat = "ExcludeClipboardContentFromMonitorProcessing"

// pointerAt convertit une adresse rendue par l'API en pointeur, sans la
// conversion directe uintptr -> unsafe.Pointer que go vet signale.
func pointerAt(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func openClipboard(owner uintptr) error {
	for i := 0; ; i++ {
		r, _, err := procOpenClipboard.Call(owner)
		if r != 0 {
			return nil
		}
		if i == 20 {
			return fmt.Errorf("presse-papier occupé par une autre application : %w", err)
		}
		// Une autre application le detient brievement (gestionnaire
		// d'historique, copie en cours).
		time.Sleep(15 * time.Millisecond)
	}
}

func closeClipboard() { procCloseClipboard.Call() }

func clipboardSequence() uintptr {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return r
}

// readClipboardText rend le texte du presse-papier ("" s'il n'en contient
// pas).
func readClipboardText(owner uintptr) (string, error) {
	if err := openClipboard(owner); err != nil {
		return "", err
	}
	defer closeClipboard()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", nil
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	return windows.UTF16ToString(unsafe.Slice((*uint16)(pointerAt(p)), size/2)), nil
}

// clipItem est un format sauvegarde : un bloc de memoire copie, ou, pour un
// metafichier ameliore (images vectorielles d'Office), une copie du
// metafichier.
type clipItem struct {
	format uint32
	name   string
	data   []byte
	emf    uintptr
}

// release libere un metafichier sauvegarde qui n'a pas ete rendu au
// presse-papier.
func (it *clipItem) release() {
	if it.emf != 0 {
		procDeleteEnhMetaFile.Call(it.emf)
		it.emf = 0
	}
}

func releaseAll(items []clipItem) {
	for i := range items {
		items[i].release()
	}
}

// gdiFormat designe les formats dont la donnee n'est pas un bloc de memoire
// globale (images GDI, metafichiers...) : ils ne se copient pas tels quels.
// Leurs equivalents sont conserves (CF_DIB pour une image, le metafichier
// ameliore pour un dessin) et Windows regenere les autres a partir d'eux.
func gdiFormat(f uint32) bool {
	switch f {
	case 2, 3, 9, 14, 0x80, 0x82, 0x83, 0x8E:
		return true
	}
	return f >= 0x300 && f <= 0x3FF
}

// saveClipboard copie le contenu du presse-papier, deja ouvert.
func saveClipboard() ([]clipItem, error) {
	var items []clipItem
	total := 0
	var f uintptr
	for {
		f, _, _ = procEnumClipboardFormats.Call(f)
		if f == 0 {
			break
		}
		if f == cfEnhMetaFile {
			if h, _, _ := procGetClipboardData.Call(f); h != 0 {
				if cp, _, _ := procCopyEnhMetaFileW.Call(h, 0); cp != 0 {
					items = append(items, clipItem{format: cfEnhMetaFile, emf: cp})
				}
			}
			continue
		}
		if gdiFormat(uint32(f)) {
			continue
		}
		h, _, _ := procGetClipboardData.Call(f)
		if h == 0 {
			continue
		}
		size, _, _ := procGlobalSize.Call(h)
		if size == 0 {
			continue
		}
		if total += int(size); total > maxSaved {
			releaseAll(items)
			return nil, errClipboardTooLarge
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			continue
		}
		data := make([]byte, size)
		copy(data, unsafe.Slice((*byte)(pointerAt(p)), size))
		procGlobalUnlock.Call(h)
		items = append(items, clipItem{format: uint32(f), data: data})
	}
	return items, nil
}

// setClipboardBytes place une donnee dans le presse-papier, deja ouvert et
// vide. En cas de succes, le bloc de memoire appartient au systeme.
func setClipboardBytes(format uint32, data []byte) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(max(len(data), 1)))
	if h == 0 {
		return fmt.Errorf("allocation pour le presse-papier : %w", err)
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("allocation pour le presse-papier : %w", err)
	}
	copy(unsafe.Slice((*byte)(pointerAt(p)), len(data)), data)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(uintptr(format), h); r == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("écriture dans le presse-papier : %w", err)
	}
	return nil
}

// privacyFormats demandent a Windows de ne garder le contenu ni dans
// l'historique du presse-papier (Win+V), ni dans sa synchronisation entre
// appareils : le texte saisi ne fait qu'y transiter.
var privacyFormats = sync.OnceValue(func() []clipItem {
	var out []clipItem
	for _, f := range []struct {
		name string
		data []byte
	}{
		{excludeFormat, []byte{0}},
		{"CanIncludeInClipboardHistory", []byte{0, 0, 0, 0}},
		{"CanUploadToCloudClipboard", []byte{0, 0, 0, 0}},
	} {
		name, _ := windows.UTF16PtrFromString(f.name)
		if id, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name))); id != 0 {
			out = append(out, clipItem{format: uint32(id), name: f.name, data: f.data})
		}
	}
	return out
})

func utf16Bytes(s string) []byte {
	units := append(utf16.Encode([]rune(s)), 0)
	return unsafe.Slice((*byte)(unsafe.Pointer(&units[0])), 2*len(units))
}

// pasteText colle un texte par le presse-papier puis lui rend son contenu
// precedent, sauf si une autre application l'a modifie entre-temps.
func pasteText(owner uintptr, text string) error {
	if err := openClipboard(owner); err != nil {
		return err
	}
	saved, err := saveClipboard()
	if err != nil {
		closeClipboard()
		return err
	}
	procEmptyClipboard.Call()
	err = setClipboardBytes(cfUnicodeText, utf16Bytes(CRLF(text)))
	for _, it := range privacyFormats() {
		_ = setClipboardBytes(it.format, it.data)
	}
	closeClipboard()
	if err != nil {
		_ = restoreClipboard(owner, saved)
		return err
	}
	seq := clipboardSequence()

	if err := sendInputs([]keyboardInput{keyDown(vkControl), keyDown('V'), keyUp('V'), keyUp(vkControl)}); err != nil {
		_ = restoreClipboard(owner, saved)
		return err
	}
	time.Sleep(pasteSettle)
	if clipboardSequence() != seq {
		// Une autre application a ecrit dans le presse-papier : son contenu
		// l'emporte sur l'ancien.
		releaseAll(saved)
		return nil
	}
	return restoreClipboard(owner, saved)
}

// restoreClipboard remet un contenu sauvegarde. Le seul marqueur ajoute
// demande aux observateurs du presse-papier (historique Win+V,
// synchronisation) d'ignorer ce changement : le contenu y figure deja depuis
// la copie d'origine.
func restoreClipboard(owner uintptr, saved []clipItem) error {
	defer releaseAll(saved)
	if err := openClipboard(owner); err != nil {
		return err
	}
	defer closeClipboard()
	procEmptyClipboard.Call()
	if len(saved) == 0 {
		return nil
	}
	present := map[uint32]bool{}
	var firstErr error
	for i := range saved {
		it := &saved[i]
		var err error
		if it.emf != 0 {
			// En cas de succes, le metafichier appartient au systeme.
			if r, _, e := procSetClipboardData.Call(cfEnhMetaFile, it.emf); r != 0 {
				it.emf = 0
			} else {
				err = fmt.Errorf("écriture dans le presse-papier : %w", e)
			}
		} else {
			err = setClipboardBytes(it.format, it.data)
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
		present[it.format] = true
	}
	if ex := privacyFormats(); len(ex) > 0 && ex[0].name == excludeFormat && !present[ex[0].format] {
		_ = setClipboardBytes(ex[0].format, ex[0].data)
	}
	return firstErr
}
