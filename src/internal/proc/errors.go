package proc

import "errors"

// ErrEmptyProcessName est retournee lorsqu'une regle ne designe aucun processus.
var ErrEmptyProcessName = errors.New("nom de processus vide")

// ErrUnsupportedPlatform est retournee par l'inventaire sur les systemes autres
// que Windows (le code non graphique reste compilable et testable partout).
var ErrUnsupportedPlatform = errors.New("inventaire des processus disponible uniquement sous Windows")
