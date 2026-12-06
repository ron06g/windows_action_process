package webui

import (
	"embed"
	"io/fs"
)

//go:embed assets
var embedded embed.FS

// Assets expose les pages et ressources embarquees, racine au dossier assets.
func Assets() fs.FS {
	sub, err := fs.Sub(embedded, "assets")
	if err != nil {
		// Impossible : le dossier est embarque a la compilation.
		panic(err)
	}
	return sub
}
