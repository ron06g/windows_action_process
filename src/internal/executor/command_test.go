package executor

import (
	"errors"
	"strings"
	"testing"
)

const (
	testComspec    = `C:\Windows\System32\cmd.exe`
	testPowerShell = `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`
)

func testResolver(existing ...string) *Resolver {
	files := make(map[string]bool, len(existing))
	for _, f := range existing {
		files[f] = true
	}
	return &Resolver{
		FileExists: func(p string) bool { return files[p] },
		LookPath: func(n string) (string, error) {
			if files[n] {
				return n, nil
			}
			return "", errors.New("introuvable")
		},
		Comspec:    testComspec,
		PowerShell: testPowerShell,
	}
}

func TestBuildPlanEmptyCommand(t *testing.T) {
	if _, err := testResolver().BuildPlan("   ", ""); !errors.Is(err, ErrEmptyCommand) {
		t.Fatalf("erreur = %v, attendu ErrEmptyCommand", err)
	}
}

func TestBuildPlanBatchScript(t *testing.T) {
	script := `C:\Tools\tv_on.bat`
	plan, err := testResolver(script).BuildPlan(script, "")
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}

	if plan.Kind != KindCmd {
		t.Fatalf("mode = %v, attendu KindCmd", plan.Kind)
	}
	if plan.Exe != testComspec {
		t.Fatalf("executable = %q", plan.Exe)
	}
	want := testComspec + ` /s /c "` + script + `"`
	if plan.CmdLine != want {
		t.Fatalf("ligne de commande :\n  obtenu  %s\n  attendu %s", plan.CmdLine, want)
	}
	if plan.WorkDir != `C:\Tools` {
		t.Fatalf("repertoire de travail = %q", plan.WorkDir)
	}
}

func TestBuildPlanQuotedPathWithArguments(t *testing.T) {
	script := `C:\Mes Outils\tv on.bat`
	plan, err := testResolver(script).BuildPlan(`"`+script+`" -quiet`, "")
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}

	// La forme attendue par cmd.exe /s : guillemets externes conserves autour
	// de l'ensemble, guillemets internes autour du chemin.
	want := testComspec + ` /s /c ""` + script + `" -quiet"`
	if plan.CmdLine != want {
		t.Fatalf("ligne de commande :\n  obtenu  %s\n  attendu %s", plan.CmdLine, want)
	}
}

func TestBuildPlanUnquotedPathWithSpaces(t *testing.T) {
	script := `C:\Mes Outils\tv on.bat`
	plan, err := testResolver(script).BuildPlan(script, "")
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}
	if !strings.Contains(plan.CmdLine, `""`+script+`""`) {
		t.Fatalf("le chemin avec espaces doit rester protege : %s", plan.CmdLine)
	}
}

func TestBuildPlanPowerShell(t *testing.T) {
	script := `C:\Tools\switch.ps1`
	plan, err := testResolver(script).BuildPlan(script, "")
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}
	if plan.Kind != KindPowerShell {
		t.Fatalf("mode = %v, attendu KindPowerShell", plan.Kind)
	}
	for _, expected := range []string{"-NoProfile", "-ExecutionPolicy Bypass", "-File", script} {
		if !strings.Contains(plan.CmdLine, expected) {
			t.Fatalf("%q absent de la ligne de commande : %s", expected, plan.CmdLine)
		}
	}
}

func TestBuildPlanDirectExecutable(t *testing.T) {
	exe := `C:\Program Files\App\app.exe`
	plan, err := testResolver(exe).BuildPlan(`"`+exe+`" --start`, "")
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}
	if plan.Kind != KindDirect {
		t.Fatalf("mode = %v, attendu KindDirect", plan.Kind)
	}
	if plan.Exe != exe {
		t.Fatalf("executable = %q", plan.Exe)
	}
	want := `"` + exe + `" --start`
	if plan.CmdLine != want {
		t.Fatalf("ligne de commande = %s, attendu %s", plan.CmdLine, want)
	}
}

func TestBuildPlanUnknownCommandFallsBackToShell(t *testing.T) {
	plan, err := testResolver().BuildPlan(`taskkill /IM steam.exe /F`, "")
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}
	if plan.Kind != KindCmd {
		t.Fatalf("mode = %v, attendu KindCmd", plan.Kind)
	}
	want := testComspec + ` /s /c "taskkill /IM steam.exe /F"`
	if plan.CmdLine != want {
		t.Fatalf("ligne de commande = %s, attendu %s", plan.CmdLine, want)
	}
}

func TestBuildPlanExplicitWorkDirWins(t *testing.T) {
	script := `C:\Tools\tv_on.bat`
	plan, err := testResolver(script).BuildPlan(script, `D:\data`)
	if err != nil {
		t.Fatalf("BuildPlan : %v", err)
	}
	if plan.WorkDir != `D:\data` {
		t.Fatalf("repertoire de travail = %q", plan.WorkDir)
	}
}

func TestSplitCommand(t *testing.T) {
	exists := func(p string) bool { return p == `C:\Mes Outils\a b.exe` }

	cases := []struct {
		in       string
		wantExe  string
		wantArgs string
	}{
		{`C:\a.exe`, `C:\a.exe`, ``},
		{`C:\a.exe -x -y`, `C:\a.exe`, `-x -y`},
		{`"C:\a b.exe" -x`, `C:\a b.exe`, `-x`},
		{`C:\Mes Outils\a b.exe`, `C:\Mes Outils\a b.exe`, ``},
		{`C:\Mes Outils\a b.exe --flag`, `C:\Mes Outils\a b.exe`, `--flag`},
		{`echo bonjour`, `echo`, `bonjour`},
	}

	for _, tc := range cases {
		exe, args := splitCommand(tc.in, exists)
		if exe != tc.wantExe || args != tc.wantArgs {
			t.Fatalf("splitCommand(%q) = (%q, %q), attendu (%q, %q)",
				tc.in, exe, args, tc.wantExe, tc.wantArgs)
		}
	}
}

func TestQuoteArg(t *testing.T) {
	cases := map[string]string{
		`simple`:            `simple`,
		`C:\a\b.exe`:        `C:\a\b.exe`,
		`C:\a b\c.exe`:      `"C:\a b\c.exe"`,
		``:                  `""`,
		`avec"guillemet`:    `"avec\"guillemet"`,
		`fin\`:              `fin\`,
		`C:\dossier avec\\`: `"C:\dossier avec\\\\"`,
	}
	for in, want := range cases {
		if got := quoteArg(in); got != want {
			t.Fatalf("quoteArg(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestLimitedBuffer(t *testing.T) {
	b := &limitedBuffer{max: 8}
	if _, err := b.Write([]byte("0123456789")); err != nil {
		t.Fatalf("Write : %v", err)
	}
	out := b.String()
	if !strings.HasPrefix(out, "01234567") {
		t.Fatalf("contenu tronque incorrect : %q", out)
	}
	if !strings.Contains(out, "tronquee") {
		t.Fatal("la troncature doit etre signalee")
	}
}
