//go:build !windows

package main

import (
	"fmt"
	"os"
)

// ProcWatch s'appuie sur les API de la zone de notification Windows et sur
// Toolhelp32. Les paquets internes non graphiques restent toutefois
// compilables et testables sur les autres systemes.
func main() {
	fmt.Fprintln(os.Stderr, "ProcWatch fonctionne uniquement sous Windows.")
	os.Exit(1)
}
