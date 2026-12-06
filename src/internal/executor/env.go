package executor

import "strings"

// webview2Overrides sont les variables que la bibliotheque WebView2
// (webviewloader) impose au processus ProcWatch des son chargement, pour se
// proteger des surcharges d'environnement et de registre. Transmises telles
// quelles, elles neutraliseraient aussi les reglages WebView2 (strategies de
// groupe comprises) des applications que lancent les scripts : elles sont
// donc retirees de l'environnement des scripts, qui retrouvent le
// comportement par defaut.
var webview2Overrides = []string{
	"WEBVIEW2_PIPE_FOR_SCRIPT_DEBUGGER",
	"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS",
	"WEBVIEW2_RELEASE_CHANNEL_PREFERENCE",
	"WEBVIEW2_BROWSER_EXECUTABLE_FOLDER",
	"WEBVIEW2_USER_DATA_FOLDER",
}

// scriptEnv rend l'environnement transmis aux scripts : celui de ProcWatch,
// moins les variables imposees par la bibliotheque WebView2.
func scriptEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if !isWebView2Override(key) {
			out = append(out, kv)
		}
	}
	return out
}

func isWebView2Override(key string) bool {
	for _, k := range webview2Overrides {
		// Les noms de variables ne distinguent pas la casse sous Windows.
		if strings.EqualFold(key, k) {
			return true
		}
	}
	return false
}
