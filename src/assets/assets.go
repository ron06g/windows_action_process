// Package assets expose les ressources statiques embarquees dans le binaire.
//
// icon.png est charge a l'execution pour l'icone de la zone de notification ;
// icon.ico et les icones des types de fichiers (type_*.ico) sont compilees
// dans l'executable par rsrc (voir _compilation.bat), dans l'ordre des rangs
// ci-dessous : l'explorateur et les fenetres les designent par ce rang.
//
// Tous ces fichiers sont generes par tools/make_icon.ps1.
package assets

import _ "embed"

// IconPNG contient l'icone applicative 32x32 au format PNG.
//
//go:embed icon.png
var IconPNG []byte

// Rangs des icones dans l'executable ("chemin,rang" pour l'explorateur).
// L'ordre est celui de la liste ICONS de _compilation.bat.
const (
	IconApp      = 0 // icon.ico
	IconMarkdown = 1 // type_md.ico
	IconJSON     = 2 // type_json.ico
	IconText     = 3 // type_txt.ico
	IconNFO      = 4 // type_nfo.ico
)
