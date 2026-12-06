//go:build windows

package hotkeys

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"procwatch/internal/config"
)

var (
	procSendInput                = user32.NewProc("SendInput")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procMapVirtualKeyW           = user32.NewProc("MapVirtualKeyW")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
)

const (
	inputKeyboard    = 1
	keyeventfKeyUp   = 0x0002
	keyeventfUnicode = 0x0004

	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12
	vkLWin    = 0x5B
	vkRWin    = 0x5C
	// vkMask n'est attribuee a aucune touche : l'injecter ne produit rien,
	// sinon d'interrompre la sequence "Alt seul" ou "Win seul".
	vkMask = 0xE8

	mapvkVKToVSC  = 0
	mapvkVKToChar = 2

	// releaseTimeout borne l'attente du relachement des touches du raccourci.
	releaseTimeout = 3 * time.Second
	releasePoll    = 10 * time.Millisecond
	// inputChunk borne le nombre d'evenements par appel a SendInput.
	inputChunk = 256
)

// Erreurs de saisie, presentees a l'utilisateur (bulle de notification).
var (
	ErrKeysHeld       = errors.New("les touches du raccourci sont restées enfoncées : saisie abandonnée")
	ErrElevatedTarget = errors.New("la fenêtre au premier plan est lancée en administrateur : Windows y bloque la saisie simulée (sauf si ProcWatch l'est aussi)")
)

// keyboardInput reproduit la structure INPUT de type clavier (agencement
// 64 bits : type, alignement, KEYBDINPUT, complement jusqu'a la taille de
// l'union, dictee par MOUSEINPUT).
type keyboardInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

func keyEvent(vk, scan uint16, flags uint32) keyboardInput {
	return keyboardInput{typ: inputKeyboard, vk: vk, scan: scan, flags: flags}
}

func scanCode(vk uint16) uint16 {
	r, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkVKToVSC)
	return uint16(r)
}

func keyDown(vk uint16) keyboardInput { return keyEvent(vk, scanCode(vk), 0) }
func keyUp(vk uint16) keyboardInput   { return keyEvent(vk, scanCode(vk), keyeventfKeyUp) }

func sendInputs(in []keyboardInput) error {
	if size := unsafe.Sizeof(keyboardInput{}); size != 40 {
		return fmt.Errorf("saisie simulée non prise en charge sur cette architecture (INPUT de %d octets)", size)
	}
	for len(in) > 0 {
		n := min(len(in), inputChunk)
		r, _, err := procSendInput.Call(uintptr(n), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
		if int(r) != n {
			return fmt.Errorf("saisie simulée interrompue (%d/%d) : %w", r, n, err)
		}
		in = in[n:]
	}
	return nil
}

// maskModifiers intercale une touche neutre pendant qu'Alt ou Win est
// enfonce : a leur relachement, Windows n'ouvre ni la barre de menus de la
// fenetre active, ni le menu Demarrer.
func maskModifiers() {
	_ = sendInputs([]keyboardInput{keyEvent(vkMask, 0, 0), keyEvent(vkMask, 0, keyeventfKeyUp)})
}

func keyIsDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

// waitRelease attend que l'utilisateur ait relache les modificateurs et la
// touche du raccourci. Sans cette attente, le texte injecte se combinerait
// avec eux (Ctrl+lettre, Alt+lettre...).
func waitRelease(vk uint16, timeout time.Duration) bool {
	keys := []uint16{vkShift, vkControl, vkMenu, vkLWin, vkRWin, vk}
	deadline := time.Now().Add(timeout)
	for {
		held := false
		for _, k := range keys {
			if keyIsDown(k) {
				held = true
				break
			}
		}
		if !held {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(releasePoll)
	}
}

var selfElevated = sync.OnceValue(func() bool {
	return windows.GetCurrentProcessToken().IsElevated()
})

// foregroundElevated indique une fenetre au premier plan qui appartient a un
// processus eleve alors que ProcWatch ne l'est pas : Windows (UIPI) y ecarte
// en silence toute saisie simulee. Un jeton illisible est attribue a un
// processus eleve, cas de loin le plus courant.
func foregroundElevated() bool {
	if selfElevated() {
		return false
	}
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer tok.Close()
	return tok.IsElevated()
}

// typingMu evite que deux saisies declenchees coup sur coup s'entremelent.
var typingMu sync.Mutex

// Type saisit le texte d'un raccourci dans la fenetre au premier plan. A
// appeler hors du fil des raccourcis : la fonction attend que l'utilisateur
// ait relache les touches.
func (m *Manager) Type(h config.Hotkey, now time.Time) error {
	typingMu.Lock()
	defer typingMu.Unlock()

	c, err := ParseCombo(h.Keys)
	if err != nil {
		return err
	}
	if !waitRelease(c.VK, releaseTimeout) {
		return ErrKeysHeld
	}
	if foregroundElevated() {
		return ErrElevatedTarget
	}

	// Ouverture et fermeture du presse-papier doivent se faire depuis le
	// meme fil systeme.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	owner := m.window()
	text, err := Expand(h.Text, now, func() (string, error) { return readClipboardText(owner) })
	if err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	if h.Method == config.TypePaste {
		err := pasteText(owner, text)
		if !errors.Is(err, errClipboardTooLarge) {
			return err
		}
		m.log.Info("presse-papier trop volumineux pour etre preserve : frappe simulee a la place")
	}
	return typeStrokes(Strokes(text))
}

func typeStrokes(strokes []Stroke) error {
	in := make([]keyboardInput, 0, 2*len(strokes))
	for _, s := range strokes {
		if s.VK != 0 {
			in = append(in, keyDown(s.VK), keyUp(s.VK))
			continue
		}
		in = append(in,
			keyEvent(0, s.Unit, keyeventfUnicode),
			keyEvent(0, s.Unit, keyeventfUnicode|keyeventfKeyUp))
	}
	return sendInputs(in)
}

// KeyChar rend le caractere produit par une touche sur le clavier courant,
// sans modificateur (0 s'il n'y en a pas). Une touche morte (accent
// circonflexe) rend son accent.
func KeyChar(vk uint16) rune {
	r, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkVKToChar)
	return rune(r & 0xFFFF)
}
