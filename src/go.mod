module procwatch

go 1.21

// Les versions exactes des dependances sont resolues au premier build par
// `go mod tidy` (declenche automatiquement par _compilation.bat lorsque
// go.sum est absent), puis figees ici pour garantir des builds reproductibles.
//
// Dependances directes attendues :
//   github.com/lxn/walk              -> systray (NotifyIcon), fenetres, dialogues natifs
//   github.com/lxn/win               -> bindings Win32 utilises par walk
//   github.com/shirou/gopsutil/v3    -> lecture des lignes de commande des processus
//   golang.org/x/sys                 -> API Windows (Toolhelp32, registre, mutex)
