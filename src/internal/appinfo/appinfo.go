// Package appinfo centralise l'identite de l'application.
//
// Aucune autre partie du code ne doit coder en dur le nom du produit, le nom
// des fichiers ou le numero de version.
package appinfo

// Name est le nom du produit, utilise dans les fenetres, les notifications et
// la cle de demarrage automatique du registre.
const Name = "ProcWatch"

// Description est le sous-titre affiche dans la fenetre "A propos".
const Description = "Gestionnaire d'evenements de processus"

// ConfigFileName est le nom du fichier de configuration recherche a cote de
// l'executable.
const ConfigFileName = "config.json"

// LogFileName est le nom du journal ecrit a cote de l'executable.
const LogFileName = "ProcWatch.log"

// EnvConfigPath permet de surcharger l'emplacement de la configuration sans
// passer par la ligne de commande (utile pour un deploiement par GPO).
const EnvConfigPath = "PROCWATCH_CONFIG"

// Version est renseignee a la compilation via :
//
//	-ldflags "-X procwatch/internal/appinfo.Version=1.2.3"
var Version = "dev"

// Commit est renseigne a la compilation de la meme maniere (hash git court).
var Commit = ""

// FullVersion retourne la version affichable.
func FullVersion() string {
	if Commit == "" {
		return Version
	}
	return Version + " (" + Commit + ")"
}
