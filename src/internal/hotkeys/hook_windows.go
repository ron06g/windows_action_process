//go:build windows

package hotkeys

import (
	"fmt"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Crochet clavier bas niveau, pour les seules combinaisons que l'Explorateur
// intercepte malgre RegisterHotKey (voir Combo.ShellReserved). Un crochet
// voit chaque touche du systeme : il n'est pose que si une telle combinaison
// est active, ou pendant la saisie d'une combinaison dans les options (sans
// lui, ces combinaisons n'y parviendraient pas), et retire sinon.

var (
	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procToUnicodeEx         = user32.NewProc("ToUnicodeEx")
	procGetKeyboardLayout   = user32.NewProc("GetKeyboardLayout")
)

const (
	whKeyboardLL = 13

	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105

	// wmHookHotkey signale au fil des raccourcis une combinaison reconnue par
	// le crochet : l'action est traitee hors du rappel, qui doit rendre la
	// main au plus vite (Windows retire un crochet trop lent).
	wmHookHotkey = 0x8000 + 2 // WM_APP + 2
	// wmHookCapture signale une combinaison interceptee pendant la saisie.
	wmHookCapture = 0x8000 + 3

	vkLControl = 0xA2
	vkRControl = 0xA3
	vkRMenu    = 0xA5
	// fakeCtrlScan est le code de balayage du Ctrl gauche que Windows simule
	// avec AltGr : il distingue ce Ctrl d'un Ctrl reellement enfonce.
	fakeCtrlScan = 0x21D
)

// kbdLLHookStruct reproduit KBDLLHOOKSTRUCT.
type kbdLLHookStruct struct {
	vkCode    uint32
	scanCode  uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

// hookCallback est l'unique tremplin du processus : windows.NewCallback
// alloue une structure jamais liberee.
var hookCallback = windows.NewCallback(onKeyboardHook)

// hookOwner est le gestionnaire dont le crochet est pose. Le rappel tourne sur
// le fil de ce gestionnaire (celui qui a pose le crochet et pompe ses
// messages).
var hookOwner atomic.Pointer[Manager]

func onKeyboardHook(code, wparam, lparam uintptr) uintptr {
	// Parametre 32 bits : moitie haute du registre indefinie (convention x64).
	if int32(uint32(code)) >= 0 {
		if m := hookOwner.Load(); m != nil && m.hookKey(uint32(wparam), (*kbdLLHookStruct)(pointerAt(lparam))) {
			return 1
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, code, wparam, lparam)
	return r
}

// currentMods lit l'etat des modificateurs. Dans le crochet, l'etat des
// touches enfoncees avant la touche courante est a jour.
func currentMods() uint32 {
	var mods uint32
	if keyIsDown(vkControl) {
		mods |= ModCtrl
	}
	if keyIsDown(vkMenu) {
		mods |= ModAlt
	}
	if keyIsDown(vkShift) {
		mods |= ModShift
	}
	if keyIsDown(vkLWin) || keyIsDown(vkRWin) {
		mods |= ModWin
	}
	return mods
}

// hookKey decide du sort d'une touche vue par le crochet : true l'avale.
// Une combinaison reconnue est avalee (appui, repetitions et relachement de
// sa touche), puis signalee au fil des raccourcis.
func (m *Manager) hookKey(msg uint32, k *kbdLLHookStruct) bool {
	vk := uint16(k.vkCode)
	down := msg == wmKeyDown || msg == wmSysKeyDown
	if (vk == vkLControl || vk == vkRControl) && k.scanCode != fakeCtrlScan {
		m.ctrlHeld[vk] = down
	}
	switch msg {
	case wmKeyUp, wmSysKeyUp:
		if m.hookHeld[vk] {
			delete(m.hookHeld, vk)
			return true
		}
		return false
	case wmKeyDown, wmSysKeyDown:
	default:
		return false
	}
	if m.capturing {
		return m.captureKey(vk, uint16(k.scanCode))
	}
	ids := m.hookKeys[vk]
	if len(ids) == 0 {
		return false
	}
	if m.hookHeld[vk] {
		return true // repetition automatique : un seul declenchement
	}
	mods := currentMods()
	for _, id := range ids {
		if m.registered[id].combo.Mods == mods {
			m.hookHeld[vk] = true
			procPostMessageW.Call(m.hwnd, wmHookHotkey, uintptr(id), 0)
			return true
		}
	}
	return false
}

// captureKey intercepte, pendant la saisie d'une combinaison, celles que
// l'Explorateur avalerait avant la page.
func (m *Manager) captureKey(vk, scan uint16) bool {
	mods := currentMods()
	if !(Combo{Mods: mods, VK: vk}).ShellReserved() {
		return false
	}
	if m.hookHeld[vk] {
		return true
	}
	m.hookHeld[vk] = true

	k := CapturedKey{Ctrl: mods&ModCtrl != 0, Alt: mods&ModAlt != 0, Shift: mods&ModShift != 0, Win: true, VK: vk}
	// AltGr : Alt droit accompagne du Ctrl gauche simule par Windows.
	altGr := keyIsDown(vkRMenu) && k.Ctrl
	if m.ctrlHeld[vkLControl] || m.ctrlHeld[vkRControl] || (k.Ctrl && !altGr) {
		k.Libelles = append(k.Libelles, "Ctrl")
	}
	k.Libelles = append(k.Libelles, "Win")
	if altGr {
		k.Libelles = append(k.Libelles, "AltGr")
	} else if k.Alt {
		k.Libelles = append(k.Libelles, "Alt")
	}
	if k.Shift {
		k.Libelles = append(k.Libelles, "Maj")
	}
	k.Caractere = producedChar(vk, scan, k.Ctrl && k.Alt, k.Shift)
	m.captured = &k
	procPostMessageW.Call(m.hwnd, wmHookCapture, 0, 0)
	return true
}

// producedChar rend le caractere que produirait la touche sur le clavier de
// la fenetre active, avec AltGr (Ctrl+Alt) et Maj : « @ » pour AltGr+0 sur un
// clavier AZERTY. Vide pour une touche qui ne produit pas de caractere.
func producedChar(vk, scan uint16, altGr, shift bool) string {
	var state [256]byte
	if shift {
		state[vkShift] = 0x80
	}
	if altGr {
		state[vkControl], state[vkMenu] = 0x80, 0x80
	}
	fg, _, _ := procGetForegroundWindow.Call()
	tid, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	layout, _, _ := procGetKeyboardLayout.Call(tid)
	var buf [8]uint16
	// Drapeau 4 : l'etat des touches mortes du clavier n'est pas modifie.
	n, _, _ := procToUnicodeEx.Call(uintptr(vk), uintptr(scan), uintptr(unsafe.Pointer(&state[0])),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 4, layout)
	if int32(uint32(n)) <= 0 || buf[0] < ' ' {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// setHook pose ou retire le crochet.
func (m *Manager) setHook(on bool) error {
	if on == (m.hook != 0) {
		return nil
	}
	if !on {
		procUnhookWindowsHookEx.Call(m.hook)
		m.hook = 0
		hookOwner.CompareAndSwap(m, nil)
		clear(m.hookHeld)
		clear(m.ctrlHeld)
		return nil
	}
	inst, _, _ := procGetModuleHandleW.Call(0)
	hookOwner.Store(m)
	h, _, err := procSetWindowsHookExW.Call(whKeyboardLL, hookCallback, inst, 0)
	if h == 0 {
		hookOwner.CompareAndSwap(m, nil)
		return fmt.Errorf("crochet clavier refusé par Windows : %w", err)
	}
	m.hook = h
	return nil
}
