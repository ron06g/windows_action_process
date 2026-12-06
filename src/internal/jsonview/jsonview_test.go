package jsonview

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const sample = `{
  "poll_interval_seconds": 2,
  "detection_mode": "events",
  "watchers": [
    {
      "id": "rule-001",
      "name": "Steam Big Picture TV Switch",
      "start_script": "C:\\Tools\\tv_on.bat",
      "enabled": true
    },
    { "id": "rule-002", "name": "Sauvegarde au départ", "x": null, "y": -1.5e3 }
  ],
  "vide": {},
  "liste": []
}`

func TestParseValid(t *testing.T) {
	root, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if root.Kind != Object || len(root.Children) != 5 {
		t.Fatalf("racine : %+v", root)
	}
	w := root.Children[2]
	if w.Key != "watchers" || w.Kind != Array || w.Line != 4 || len(w.Children) != 2 {
		t.Fatalf("watchers : %+v", w)
	}
	script := w.Children[0].Children[2]
	if script.Key != "start_script" || script.Raw != `"C:\\Tools\\tv_on.bat"` || script.Line != 8 {
		t.Errorf("start_script : %+v", script)
	}

	// Tout ce qu'accepte encoding/json est accepte ici, et inversement.
	for _, s := range []string{`0`, `-0.5`, `1e10`, `"\u00e9\n"`, `[[]]`, `{"a":{"b":[1,{"c":null}]}}`, " \t\n true \r\n", `"😀"`} {
		if _, err := Parse(s); err != nil {
			t.Errorf("%q refuse : %v", s, err)
		}
		if !json.Valid([]byte(s)) {
			t.Errorf("%q : encoding/json le refuse", s)
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name      string
		text      string
		line, col int
		msg       string
		fix       string
	}{
		{"virgule manquante", "{\n  \"id\": \"a\",\n  \"name\": \"b\"\n  \"x\": 1\n}", 4, 3,
			"virgule attendue après la valeur de « name » (ligne 3)", "Ajouter la virgule"},
		{"virgule en trop", "{\"a\": 1,\n}", 1, 8, "virgule en trop avant « } »", "Retirer la virgule"},
		{"virgule en trop tableau", "[1, 2, ]", 1, 6, "virgule en trop avant « ] »", "Retirer la virgule"},
		{"virgule manquante tableau", "[1 2]", 1, 4, "virgule attendue après l'élément [0]", "Ajouter la virgule"},
		{"cle sans guillemets", "{name: 1}", 1, 2, "la clé « name » doit être entre guillemets doubles", ""},
		{"apostrophes", "{'a': 1}", 1, 2, "entre guillemets doubles", ""},
		{"deux-points", "{\"a\" 1}", 1, 6, "deux-points attendu après la clé « a »", "Ajouter les deux-points"},
		{"chaine non fermee", "{\"a\": \"abc\n}", 1, 7, "guillemet fermant manquant", "Fermer la chaîne"},
		{"objet non ferme", "{\"a\": [1, 2]", 1, 13, "« } » manquant pour l'objet ouvert ligne 1", "Fermer l'objet"},
		{"majuscules", "True", 1, 1, "s'écrit en minuscules : true", ""},
		{"mot inconnu", "[undefined]", 1, 2, "« undefined » n'est pas une valeur JSON", ""},
		{"nombre", "[01]", 1, 2, "nombre invalide « 01 »", ""},
		{"nombre 2", "[1.]", 1, 2, "nombre invalide « 1. »", ""},
		{"commentaire", "{ // note\n}", 1, 3, "commentaires", ""},
		{"echappement", `"a\x"`, 1, 3, "séquence d'échappement invalide « \\x »", ""},
		{"deux racines", "{} {}", 1, 4, "un seul élément racine", ""},
		{"vide", "  ", 1, 3, "document vide", ""},
		{"crochet", "{\"a\": 1]", 1, 8, "« ] » inattendu", ""},
		{"espace insecable", "{\u00a0}", 1, 2, "U+00A0", ""},
		// Colonne en unites UTF-16 : l'emoji compte double, comme dans la page.
		{"colonne utf-16", "[\"😀\" 1]", 1, 7, "virgule attendue", "Ajouter la virgule"},
	}
	for _, c := range cases {
		_, err := Parse(c.text)
		if err == nil {
			t.Errorf("%s : accepte", c.name)
			continue
		}
		if err.Line != c.line || err.Col != c.col || !strings.Contains(err.Message, c.msg) {
			t.Errorf("%s : %d:%d %q, attendu %d:%d contenant %q", c.name, err.Line, err.Col, err.Message, c.line, c.col, c.msg)
		}
		label := ""
		if err.Fix != nil {
			label = err.Fix.Label
		}
		if label != c.fix {
			t.Errorf("%s : correction %q, attendu %q", c.name, label, c.fix)
		}
		// Aucune entree invalide pour nous ne doit etre valide pour encoding/json.
		if json.Valid([]byte(c.text)) {
			t.Errorf("%s : encoding/json l'accepte", c.name)
		}
	}
}

// applyFix applique une correction comme le ferait la page.
func applyFix(text string, f *Fix) string {
	lines := strings.Split(text, "\n")
	l := lines[f.Line-1]
	units := []rune(l) // les cas testes n'ont que des caracteres du plan de base
	pos := f.Col - 1
	lines[f.Line-1] = string(units[:pos]) + f.Insert + string(units[pos+f.Delete:])
	return strings.Join(lines, "\n")
}

func TestFixesRepair(t *testing.T) {
	for _, text := range []string{
		"{\n  \"id\": \"a\",\n  \"name\": \"b\"\n  \"x\": 1\n}",
		"{\"a\": 1,\n}",
		"[1, 2, ]",
		"[1 2]",
		"{\"a\" 1}",
		"{\"a\": [1, 2]",
	} {
		_, err := Parse(text)
		if err == nil || err.Fix == nil {
			t.Fatalf("%q : pas de correction", text)
		}
		fixed := applyFix(text, err.Fix)
		if _, err2 := Parse(fixed); err2 != nil {
			t.Errorf("%q corrige en %q : %v", text, fixed, err2)
		}
	}
}

func TestFormatAndFolds(t *testing.T) {
	root, err := Parse(`{"a":1,"b":[true,null],"c":{},"d":{"name":"Zoé","e":"\u00e9"}}`)
	if err != nil {
		t.Fatal(err)
	}
	p := Format(root, "  ")
	want := `{
  "a": 1,
  "b": [
    true,
    null
  ],
  "c": {},
  "d": {
    "name": "Zoé",
    "e": "\u00e9"
  }
}`
	if p.Text() != want {
		t.Fatalf("Format :\n%s", p.Text())
	}
	wantFolds := []Fold{
		{Start: 2, End: 5, Summary: "2 éléments"},
		{Start: 7, End: 10, Summary: "2 clés · « Zoé »"},
		{Start: 0, End: 11, Summary: "4 clés"},
	}
	if !reflect.DeepEqual(p.Folds, wantFolds) {
		t.Errorf("replis : %+v", p.Folds)
	}
	if root.Children[3].PrettyLine != 8 || root.Children[1].Children[1].PrettyLine != 5 {
		t.Errorf("lignes lisibles : %d, %d", root.Children[3].PrettyLine, root.Children[1].Children[1].PrettyLine)
	}
	if got := Compact(root); got != `{"a":1,"b":[true,null],"c":{},"d":{"name":"Zoé","e":"\u00e9"}}` {
		t.Errorf("Compact : %s", got)
	}
	sorted := Compact(SortKeys(mustParse(t, `{"b":1,"a":{"z":0,"y":[{"d":1,"c":2}]}}`)))
	if sorted != `{"a":{"y":[{"c":2,"d":1}],"z":0},"b":1}` {
		t.Errorf("SortKeys : %s", sorted)
	}
	// La vue lisible est elle-meme un JSON valide, equivalent.
	if _, err := Parse(p.Text()); err != nil {
		t.Errorf("vue lisible invalide : %v", err)
	}
	if tab := Format(root, "\t").Lines[1]; tab != "\t\"a\": 1," {
		t.Errorf("tabulation : %q", tab)
	}
}

func mustParse(t *testing.T, s string) *Node {
	t.Helper()
	n, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTreeAndFind(t *testing.T) {
	root := mustParse(t, sample)
	Format(root, "  ")
	items, ok := Children(root, []int{2, 0})
	if !ok || len(items) != 4 {
		t.Fatalf("enfants : %v %+v", ok, items)
	}
	it := items[2]
	if it.Label != "start_script" || it.Path != "$.watchers[0].start_script" || it.Line != 8 || it.PrettyLine != 8 ||
		!reflect.DeepEqual(it.Indices, []int{2, 0, 2}) || it.Preview == "" {
		t.Errorf("element : %+v", it)
	}
	top, _ := Children(root, nil)
	if top[2].Hint != "" || top[2].Count != 2 || top[2].Kind != Array {
		t.Errorf("watchers : %+v", top[2])
	}
	w, _ := Children(root, []int{2})
	if w[1].Label != "[1]" || w[1].Hint != "Sauvegarde au départ" {
		t.Errorf("[1] : %+v", w[1])
	}
	if _, ok := Children(root, []int{9}); ok {
		t.Error("rang hors limites accepte")
	}

	found := Find(root, "NAME", 10)
	if len(found) != 2 || found[1].Path != "$.watchers[1].name" {
		t.Errorf("Find : %+v", found)
	}
	special := mustParse(t, `{"a b": {"c": 1}}`)
	if items, _ := Children(special, []int{0}); items[0].Path != `$["a b"].c` {
		t.Errorf("chemin : %s", items[0].Path)
	}
}

func TestStats(t *testing.T) {
	text := `{"a": "abc", "b": [1, 2, true, null], "c": {"a": "longue chaîne"}, "a": 0}`
	st := ComputeStats(text, mustParse(t, text))
	want := Stats{Bytes: len(text), Lines: 1, Chars: len([]rune(text)), Keys: 5, UniqueKeys: 3, Objects: 2, Arrays: 1,
		MaxDepth: 2, Strings: 2, Numbers: 3, Bools: 1, Nulls: 1, LongestString: 13, LongestPath: "$.c.a",
		Duplicates: []string{"$.a"}}
	if !reflect.DeepEqual(st, want) {
		t.Errorf("Stats =\n%+v\nattendu\n%+v", st, want)
	}
}
