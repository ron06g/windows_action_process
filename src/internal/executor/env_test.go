package executor

import (
	"reflect"
	"testing"
)

func TestScriptEnvRemovesWebView2Overrides(t *testing.T) {
	in := []string{
		"=C:=C:\\Outils",
		"PATH=C:\\Windows",
		"WEBVIEW2_RELEASE_CHANNEL_PREFERENCE=0",
		"webview2_user_data_folder=",
		"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=",
		"WEBVIEW2_DEFAULT_BACKGROUND_COLOR=0",
		"USERPROFILE=C:\\Users\\test",
	}
	want := []string{
		"=C:=C:\\Outils",
		"PATH=C:\\Windows",
		"WEBVIEW2_DEFAULT_BACKGROUND_COLOR=0",
		"USERPROFILE=C:\\Users\\test",
	}
	if got := scriptEnv(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("scriptEnv =\n%q\nattendu\n%q", got, want)
	}
}
