// Package viewer gere le fichier ouvert dans une visionneuse : type d'apres
// l'extension, lecture et decodage, enregistrement atomique dans
// l'encodage d'origine, detection d'une modification sur le disque,
// resolution des liens et des images relatifs.
//
// Portable et teste. Les messages d'erreur sont affiches dans la page : ils
// sont accentues.
package viewer

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"procwatch/internal/textview"
)

// Kind est le type de visionneuse d'un fichier.
type Kind string

const (
	Markdown Kind = "markdown"
	JSON     Kind = "json"
	Text     Kind = "texte"
	NFO      Kind = "nfo"
)

// Label rend le nom du type, pour le titre des fenetres.
func (k Kind) Label() string {
	switch k {
	case Markdown:
		return "Markdown"
	case JSON:
		return "JSON"
	case NFO:
		return "NFO"
	}
	return "Texte"
}

var kinds = map[string]Kind{
	".md": Markdown, ".markdown": Markdown,
	".json": JSON,
	".txt":  Text, ".log": Text,
	".nfo": NFO, ".diz": NFO,
}

// Extensions sont les extensions ouvertes par les visionneuses.
func Extensions() []string {
	return []string{".md", ".markdown", ".json", ".txt", ".log", ".nfo", ".diz"}
}

// KindOf rend le type de visionneuse d'un fichier d'apres son extension.
func KindOf(path string) (Kind, bool) {
	k, ok := kinds[strings.ToLower(filepath.Ext(path))]
	return k, ok
}

// MaxSize est la taille maximale d'un fichier ouvert : au-dela, la fenetre
// deviendrait inutilisable.
const MaxSize = 50 << 20

// Erreurs d'ouverture et d'enregistrement.
var (
	ErrUnsupported   = errors.New("type de fichier non pris en charge par les visionneuses")
	ErrChangedOnDisk = errors.New("le fichier a été modifié sur le disque depuis son ouverture")
)

// Doc est un fichier ouvert.
type Doc struct {
	Path string
	Kind Kind
	Text textview.Text

	raw  []byte
	size int64
	mod  time.Time
}

// Open lit un fichier et le decode avec l'encodage demande (Auto : detecte).
func Open(path string, enc textview.Encoding) (*Doc, error) {
	kind, ok := KindOf(path)
	if !ok {
		return nil, fmt.Errorf("%w : « %s »", ErrUnsupported, filepath.Base(path))
	}
	d := &Doc{Path: path, Kind: kind}
	if err := d.load(enc); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Doc) load(enc textview.Encoding) error {
	info, err := os.Stat(d.Path)
	if err != nil {
		return fmt.Errorf("lecture de « %s » impossible : %w", filepath.Base(d.Path), err)
	}
	if info.IsDir() {
		return fmt.Errorf("« %s » est un dossier", filepath.Base(d.Path))
	}
	if info.Size() > MaxSize {
		return fmt.Errorf("fichier trop volumineux (%s) : les visionneuses ouvrent jusqu'à %s", Size(info.Size()), Size(MaxSize))
	}
	raw, err := os.ReadFile(d.Path)
	if err != nil {
		return fmt.Errorf("lecture de « %s » impossible : %w", filepath.Base(d.Path), err)
	}
	t, err := textview.Decode(raw, enc)
	if err != nil {
		return err
	}
	d.raw, d.Text, d.size, d.mod = raw, t, info.Size(), info.ModTime()
	return nil
}

// Size rend la taille d'un fichier pour l'affichage : « 1,2 Ko ».
func Size(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d octets", n)
	case n < 1024*1024:
		return strings.Replace(fmt.Sprintf("%.1f Ko", float64(n)/1024), ".", ",", 1)
	default:
		return strings.Replace(fmt.Sprintf("%.1f Mo", float64(n)/(1024*1024)), ".", ",", 1)
	}
}

// Bytes rend la taille du fichier tel qu'il est sur le disque.
func (d *Doc) Bytes() int64 { return d.size }

// Recode redecode le fichier avec un autre encodage.
func (d *Doc) Recode(enc textview.Encoding) error {
	t, err := textview.Decode(d.raw, enc)
	if err != nil {
		return err
	}
	d.Text = t
	return nil
}

// SetEncoding change l'encodage d'enregistrement (sans BOM) : pour sauver un
// texte que l'encodage d'origine ne sait pas representer.
func (d *Doc) SetEncoding(enc textview.Encoding) error {
	if !enc.Valid() || enc == textview.Auto {
		return fmt.Errorf("encodage d'enregistrement inconnu : « %s »", enc)
	}
	d.Text.Encoding, d.Text.BOM = enc, false
	return nil
}

// Changed indique que le fichier a change sur le disque depuis sa lecture
// ou son dernier enregistrement (taille ou date de modification).
func (d *Doc) Changed() bool {
	info, err := os.Stat(d.Path)
	if err != nil {
		return true
	}
	return info.Size() != d.size || !info.ModTime().Equal(d.mod)
}

// Reload relit le fichier en gardant l'encodage courant.
func (d *Doc) Reload() error { return d.load(d.Text.Encoding) }

// Save enregistre un texte dans l'encodage, la BOM et les fins de ligne du
// fichier. Si le fichier a change sur le disque depuis sa lecture, rien
// n'est ecrit (ErrChangedOnDisk) sauf avec force.
func (d *Doc) Save(content string, force bool) error {
	if !force && d.Changed() {
		return ErrChangedOnDisk
	}
	data, err := textview.Encode(content, d.Text.Encoding, d.Text.BOM, d.Text.EOL)
	if err != nil {
		return err
	}
	if err := writeAtomic(d.Path, data); err != nil {
		return err
	}
	info, err := os.Stat(d.Path)
	if err != nil {
		return err
	}
	d.raw, d.size, d.mod = data, info.Size(), info.ModTime()
	d.Text.Content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	d.Text.Lossy, d.Text.Mixed = false, false
	return nil
}

// writeAtomic ecrit dans un fichier temporaire du meme dossier puis le
// renomme : jamais de fichier a moitie ecrit, et aucun .bak laisse a cote
// (le dossier peut etre synchronise ou partage).
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("écriture impossible dans « %s » : %w", dir, err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("écriture de « %s » : %w", filepath.Base(path), err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("remplacement de « %s » : %w", filepath.Base(path), err)
	}
	return nil
}

// imageExts sont les seules extensions servies comme images locales.
var imageExts = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml", ".bmp": "image/bmp", ".ico": "image/x-icon",
}

// ImageType rend le type MIME d'une image locale, ou false si l'extension
// n'est pas celle d'une image.
func ImageType(path string) (string, bool) {
	t, ok := imageExts[strings.ToLower(filepath.Ext(path))]
	return t, ok
}

// relativeTarget resout une destination relative (lien ou image) ecrite dans
// le document : fragment retire, %20 decodes, separateurs Windows.
func relativeTarget(docPath, dest string) (string, bool) {
	dest, _, _ = strings.Cut(dest, "#")
	dest, _, _ = strings.Cut(dest, "?")
	if dest == "" || strings.Contains(dest, ":") || strings.HasPrefix(dest, "/") || strings.HasPrefix(dest, `\`) {
		return "", false
	}
	if u, err := url.PathUnescape(dest); err == nil {
		dest = u
	}
	return filepath.Join(filepath.Dir(docPath), filepath.FromSlash(dest)), true
}

// ImagePath rend le fichier designe par une image relative du document, s'il
// a une extension d'image.
func ImagePath(docPath, dest string) (string, bool) {
	p, ok := relativeTarget(docPath, dest)
	if !ok {
		return "", false
	}
	if _, ok := ImageType(p); !ok {
		return "", false
	}
	return p, true
}

// LinkPath rend le fichier designe par un lien relatif du document, s'il
// existe et s'ouvre dans une visionneuse. Un lien vers tout autre fichier
// n'est pas suivi : il pourrait lancer un programme.
func LinkPath(docPath, href string) (string, error) {
	p, ok := relativeTarget(docPath, href)
	if !ok {
		return "", fmt.Errorf("lien non suivi : « %s »", href)
	}
	if _, ok := KindOf(p); !ok {
		return "", fmt.Errorf("lien non suivi : seuls les fichiers .md, .json, .txt et .nfo s'ouvrent dans ProcWatch")
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("fichier introuvable : « %s »", filepath.Base(p))
	}
	return p, nil
}
