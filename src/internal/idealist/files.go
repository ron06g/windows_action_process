package idealist

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// File est un fichier de liste lu sur le disque.
type File struct {
	Path string
	Doc  *Document
	// Sum identifie le contenu lu : un fichier dont l'empreinte a change a
	// ete modifie ailleurs depuis la derniere lecture.
	Sum [32]byte
}

// Read lit un fichier de liste. Un fichier absent donne un document vide
// portant le nom du fichier : il sera cree a la premiere idee.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &File{Path: path, Doc: New(BaseName(path))}, nil
	}
	if err != nil {
		return nil, err
	}
	doc, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return &File{Path: path, Doc: doc, Sum: sha256.Sum256(data)}, nil
}

// Changed indique si le fichier sur le disque differe de la version lue.
func (f *File) Changed() bool {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return !os.IsNotExist(err) || f.Sum != [32]byte{}
	}
	return sha256.Sum256(data) != f.Sum
}

// Save ecrit le document de facon atomique : fichier temporaire dans le meme
// dossier, puis renommage. Pas de copie .bak : dans un dossier synchronise,
// elle serait partagee avec tous les postes.
func (f *File) Save() error {
	data := f.Doc.Bytes()
	dir := filepath.Dir(f.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("création du dossier %s : %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(f.Path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("écriture impossible dans %s : %w", dir, err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("écriture de %s : %w", f.Path, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("écriture de %s : %w", f.Path, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("écriture de %s : %w", f.Path, err)
	}
	if err := os.Rename(name, f.Path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("remplacement de %s : %w", f.Path, err)
	}
	f.Sum = sha256.Sum256(data)
	return nil
}

// BaseName rend le nom du fichier sans extension.
func BaseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// DisplayName est le nom de l'onglet : le titre du fichier, sinon son nom.
func DisplayName(doc *Document, path string) string {
	if doc != nil && strings.TrimSpace(doc.Title) != "" {
		return strings.TrimSpace(doc.Title)
	}
	return BaseName(path)
}

// Source qualifie l'emplacement d'un fichier : synchronise par Google Drive,
// par OneDrive (y compris les bibliotheques Teams et SharePoint), ou local.
// getenv donne acces aux variables d'environnement (os.Getenv).
func Source(path string, getenv func(string) string) string {
	p := strings.ToLower(filepath.Clean(path))
	for _, v := range []string{"OneDriveCommercial", "OneDriveConsumer", "OneDrive"} {
		if root := getenv(v); root != "" && within(p, strings.ToLower(filepath.Clean(root))) {
			return "OneDrive"
		}
	}
	switch {
	case strings.Contains(p, `\onedrive`) || strings.Contains(p, "/onedrive"):
		return "OneDrive"
	case strings.Contains(p, "google drive") || strings.Contains(p, `\mon drive\`) || strings.Contains(p, `\my drive\`) ||
		strings.Contains(p, `\drive partagés\`) || strings.Contains(p, `\shared drives\`):
		return "Google Drive"
	}
	return "Fichier local"
}

func within(path, root string) bool {
	return path == root || strings.HasPrefix(path, strings.TrimSuffix(root, `\`)+`\`)
}

// ConflictCopies rend, parmi les noms de fichiers d'un dossier, ceux qui
// ressemblent aux copies de conflit creees par les clients de
// synchronisation pour le fichier name : "idees (1).md", "idees-PC.md",
// "idees (conflit).md"...
func ConflictCopies(name string, dirNames []string) []string {
	base := regexp.QuoteMeta(strings.ToLower(BaseName(name)))
	ext := regexp.QuoteMeta(strings.ToLower(filepath.Ext(name)))
	re := regexp.MustCompile(`^` + base + `(?: \(\d+\)| ?[-_ (].*(?:conflict|conflit|copie|copy).*)` + ext + `$`)
	var out []string
	for _, n := range dirNames {
		if strings.EqualFold(n, name) {
			continue
		}
		if re.MatchString(strings.ToLower(n)) {
			out = append(out, n)
		}
	}
	return out
}
