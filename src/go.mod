module procwatch

go 1.25.0

// Les versions exactes des dependances sont resolues au premier build par
// `go mod tidy` (declenche automatiquement par _compilation.bat lorsque
// go.sum est absent), puis figees ici pour garantir des builds reproductibles.
//
// Dependances directes attendues :
//   github.com/lxn/walk              -> systray (NotifyIcon), fenetres, dialogues natifs
//   github.com/lxn/win               -> bindings Win32 utilises par walk
//   github.com/shirou/gopsutil/v3    -> lecture des lignes de commande des processus
//   github.com/go-ole/go-ole         -> souscription WMI du mode evenements
//   github.com/wailsapp/go-webview2  -> fenetres web : chargeur WebView2 (webviewloader)
//                                       et pont COM (combridge) ; pas pkg/webview2 ni edge
//   golang.org/x/sys                 -> API Windows (Toolhelp32, registre, mutex)
//   github.com/yuin/goldmark         -> rendu Markdown des visionneuses (extensions GitHub)
//   golang.org/x/text                -> encodages des visionneuses (Windows-1252, CP437) ;
//                                       v0.41 au plus : les suivantes exigent Go 1.26

require (
	github.com/go-ole/go-ole v1.2.6
	github.com/lxn/walk v0.0.0-20210112085537-c389da54e794
	github.com/lxn/win v0.0.0-20210218163916-a377121e959e
	github.com/shirou/gopsutil/v3 v3.24.5
	github.com/wailsapp/go-webview2 v1.0.23
	github.com/yuin/goldmark v1.8.7
	golang.org/x/sys v0.47.0
	golang.org/x/text v0.41.0
)

require (
	github.com/jchv/go-winloader v0.0.0-20210711035445-715c2860da7e // indirect
	github.com/lufia/plan9stats v0.0.0-20211012122336-39d0f177ccd0 // indirect
	github.com/power-devops/perfstat v0.0.0-20210106213030-5aafc221ea8c // indirect
	github.com/shoenig/go-m1cpu v0.1.6 // indirect
	github.com/tklauser/go-sysconf v0.3.12 // indirect
	github.com/tklauser/numcpus v0.6.1 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	gopkg.in/Knetic/govaluate.v3 v3.0.0 // indirect
)
