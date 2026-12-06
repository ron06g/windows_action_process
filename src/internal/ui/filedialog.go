//go:build windows

package ui

import (
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
)

// chooseListFile demande un fichier de liste .md, existant ou a creer : la
// boite "Enregistrer sous" accepte les deux, sans demander de confirmation
// pour un fichier existant (il n'est pas ecrase, seulement choisi).
func chooseListFile(owner win.HWND) (string, bool) {
	buf := make([]uint16, 4096)
	filter := utf16.Encode([]rune("Listes Markdown (*.md)\x00*.md;*.markdown\x00Tous les fichiers (*.*)\x00*.*\x00\x00"))
	title, _ := syscall.UTF16PtrFromString("Choisir ou créer un fichier de liste")
	defExt, _ := syscall.UTF16PtrFromString("md")

	ofn := win.OPENFILENAME{
		HwndOwner:   owner,
		LpstrFilter: &filter[0],
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  title,
		LpstrDefExt: defExt,
		Flags:       win.OFN_EXPLORER | win.OFN_PATHMUSTEXIST | win.OFN_NOCHANGEDIR | win.OFN_HIDEREADONLY,
	}
	ofn.LStructSize = uint32(unsafe.Sizeof(ofn))
	if !win.GetSaveFileName(&ofn) {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}
