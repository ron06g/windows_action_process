//go:build windows

package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/lxn/walk"

	"procwatch/assets"
)

// loadIcon decode l'icone embarquee et la convertit en icone Windows.
//
// L'icone du fichier .exe, elle, provient du fichier rsrc.syso genere a la
// compilation : ce sont deux mecanismes distincts alimentes par la meme source
// (tools/make_icon.ps1).
func loadIcon() (*walk.Icon, error) {
	img, err := png.Decode(bytes.NewReader(assets.IconPNG))
	if err != nil {
		return nil, fmt.Errorf("decodage de l'icone embarquee : %w", err)
	}
	return iconFromImage(img)
}

func iconFromImage(img image.Image) (*walk.Icon, error) {
	icon, err := walk.NewIconFromImageForDPI(img, 96)
	if err != nil {
		return nil, fmt.Errorf("creation de l'icone : %w", err)
	}
	return icon, nil
}
