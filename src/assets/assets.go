// Package assets expose les ressources statiques embarquees dans le binaire.
//
// icon.png est charge a l'execution pour l'icone de la zone de notification ;
// icon.ico est compile dans l'executable par rsrc (voir _compilation.bat) pour
// l'icone du fichier .exe lui-meme.
//
// Les deux fichiers sont generes par tools/make_icon.ps1.
package assets

import _ "embed"

// IconPNG contient l'icone applicative 32x32 au format PNG.
//
//go:embed icon.png
var IconPNG []byte
