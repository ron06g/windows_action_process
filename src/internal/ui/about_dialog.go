//go:build windows

package ui

import (
	"fmt"
	"runtime"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/appinfo"
)

// runAboutDialog affiche la version et les emplacements utiles au support.
func runAboutDialog(owner walk.Form, deps Deps, icon *walk.Icon) {
	var (
		dlg  *walk.Dialog
		okPB *walk.PushButton
	)

	cfg := deps.Store.Config()
	details := fmt.Sprintf(
		"Version       : %s\r\n"+
			"Compile avec  : %s\r\n"+
			"\r\n"+
			"Configuration : %s\r\n"+
			"Journal       : %s\r\n"+
			"Executable    : %s\r\n"+
			"\r\n"+
			"Intervalle    : %d s\r\n"+
			"Regles        : %d\r\n"+
			"Delai d'init  : %d s",
		appinfo.FullVersion(),
		runtime.Version(),
		deps.Store.Path(),
		orDash(deps.LogPath),
		deps.ExePath,
		cfg.PollIntervalSeconds,
		len(cfg.Watchers),
		cfg.InitDelaySeconds,
	)

	_, _ = (Dialog{
		AssignTo:      &dlg,
		Title:         "A propos de " + appinfo.Name,
		Icon:          iconProp(icon),
		DefaultButton: &okPB,
		MinSize:       Size{Width: 520, Height: 300},
		Layout:        VBox{},
		Children: []Widget{
			Label{Text: appinfo.Name + " " + appinfo.FullVersion()},
			Label{Text: appinfo.Description},
			TextEdit{Text: details, ReadOnly: true, StretchFactor: 3},
			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					HSpacer{},
					PushButton{AssignTo: &okPB, Text: "Fermer", MinSize: Size{Width: 100},
						OnClicked: func() { dlg.Accept() }},
				},
			},
		},
	}).Run(owner)
}
