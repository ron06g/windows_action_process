# ProcWatch

Utilitaire Windows leger qui surveille l'apparition et la disparition de
processus, et declenche des scripts en consequence. Il vit dans la zone de
notification, sans fenetre principale, et se configure via un fichier JSON ou
son interface graphique.

---

## 1. Compilation

Double-cliquez sur **`_compilation.bat`**.

Le script verifie les outils necessaires, indique pas a pas comment installer
ce qui manque, puis produit `build\ProcWatch.exe`.

| Etape | Contenu |
|-------|---------|
| 1 | Presence et version de Go (>= 1.21) |
| 2 | Presence de Git (utilise par Go pour telecharger les modules) |
| 3 | Resolution des dependances (`go mod tidy` au premier build, puis `go mod download`) |
| 4 | Generation de `rsrc.syso` : icone + manifeste Common Controls 6 |
| 5 | Tests unitaires |
| 6 | Compilation `-H windowsgui -s -w -trimpath` |

Options :

```bat
_compilation.bat /notest    :: ignore les tests
_compilation.bat /res       :: regenere les ressources Windows
_compilation.bat /clean     :: repart d'un etat propre
_compilation.bat /run       :: lance l'application apres compilation
_compilation.bat /nopause   :: sans pause finale (integration continue)
```

> La premiere compilation necessite une connexion Internet (telechargement des
> modules Go). Les suivantes fonctionnent hors ligne.

Le manifeste `src/app.manifest` n'est pas optionnel : sans lui, la
bibliotheque graphique `walk` refuse de demarrer. C'est la raison d'etre de
l'etape 4.

### Empreinte mesuree

Sur Windows 11, binaire `1.0.0`, configuration vide, apres stabilisation :

| Mesure | Valeur |
|--------|--------|
| Executable | 7,1 Mo |
| Memoire privee | ~15,0 Mo |
| Working set | ~18,5 Mo |
| Processeur au repos | < 0,5 % (cycle de 2 s) |

Deux ajustements du ramasse-miettes (`SetGCPercent`, `FreeOSMemory` au
demarrage) ont ete testes puis **abandonnes** : mesures a l'appui, ils
degradaient l'empreinte d'environ 1,5 Mo au lieu de l'ameliorer.

---

## 2. Utilisation

L'executable se lance en arriere-plan : **son icone apparait dans la zone de
notification**, a cote de l'horloge.

* **Clic gauche** sur l'icone : ouvre le gestionnaire de regles.
* **Clic droit** : menu complet.

| Entree de menu | Role |
|----------------|------|
| Ajouter un suivi... | Formulaire de creation d'une regle |
| Gerer les regles... | Liste, etat temps reel, modification, duplication, suppression |
| Surveillance active | Suspend ou reprend la surveillance globale |
| Notifications | Active ou coupe les bulles d'information |
| Demarrer avec Windows | Gere la cle de registre `HKCU\...\Run` |
| Recharger la configuration | Relit `config.json` apres une modification manuelle |
| Editer config.json... | Ouvre le fichier dans l'editeur par defaut |
| Ouvrir le journal... | Ouvre `ProcWatch.log` |
| A propos | Version et emplacements |
| Quitter | Arrete la surveillance et ferme l'application |

Le formulaire de suivi propose un **selecteur de processus** (liste des
processus en cours, filtrable, avec affichage de la ligne de commande), un
bouton **Parcourir** pour chaque script et un bouton **Tester** qui execute
immediatement le script et affiche son compte rendu.

### Emplacement des fichiers

Mode portable : `config.json` et `ProcWatch.log` sont lus et ecrits **a cote de
l'executable**. L'ensemble (exe + config + scripts) peut donc etre deplace ou
copie sur une cle USB.

Un autre emplacement peut etre impose :

```bat
ProcWatch.exe -config "D:\config\procwatch.json"
```

ou via la variable d'environnement `PROCWATCH_CONFIG`.

Autres options : `-loglevel debug`, `-allow-multiple`, `-console`, `-version`.

---

## 3. Configuration

```json
{
  "poll_interval_seconds": 2,
  "notifications_enabled": true,
  "monitoring_enabled": true,
  "init_delay_seconds": 10,
  "fire_on_initial_state": false,
  "hide_script_windows": true,
  "script_timeout_seconds": 0,
  "log_level": "info",
  "watchers": [
    {
      "id": "rule-001",
      "name": "Steam Big Picture TV Switch",
      "process_name": "steam.exe",
      "cmd_filter": "-bigpicture",
      "init_script": "",
      "start_script": "C:\\Tools\\DisplaySwitch\\tv_on.bat",
      "stop_script": "C:\\Tools\\DisplaySwitch\\tv_off.bat",
      "enabled": true
    }
  ]
}
```

### Options globales

| Cle | Defaut | Role |
|-----|--------|------|
| `poll_interval_seconds` | `2` | Periode de scrutation (1 a 3600) |
| `notifications_enabled` | `true` | Bulles Windows sur declenchement |
| `monitoring_enabled` | `true` | Etat de l'interrupteur global |
| `init_delay_seconds` | `10` | Delai de grace du script d'initialisation |
| `fire_on_initial_state` | `false` | Declenche `start_script` si le processus est deja la au demarrage |
| `hide_script_windows` | `true` | Masque la console des scripts `.bat` / `.ps1` |
| `script_timeout_seconds` | `0` | Duree maximale d'un script (0 = illimitee) |
| `log_level` | `"info"` | `debug`, `info`, `warn` ou `error` |

### Options d'une regle

| Cle | Role |
|-----|------|
| `id` | Identifiant unique, genere automatiquement |
| `name` | Libelle affiche |
| `process_name` | `steam.exe`, `steam`, ou un chemin complet : seul le nom de fichier compte, sans distinction de casse |
| `cmd_filter` | Optionnel. Texte contenu dans la ligne de commande. Prefixe `re:` pour une expression reguliere |
| `init_script` | Voir ci-dessous |
| `start_script` | Execute a l'apparition du processus |
| `stop_script` | Execute a sa disparition |
| `init_delay_seconds` | Optionnel. Surcharge le delai global pour cette regle |
| `enabled` | Absent, la regle est consideree active |

### Le script d'initialisation

`init_script` repond au cas « au demarrage de la machine, si l'application
n'est pas la, fais quelque chose ».

* La fenetre d'initialisation est armee **au demarrage de ProcWatch**, et
  uniquement a ce moment-la.
* Si le processus est detecte pendant le delai (`init_delay_seconds`, 10 s par
  defaut), l'init est **annulee** ; c'est `start_script` qui joue son role
  normal.
* Si le delai s'ecoule sans que le processus apparaisse, `init_script` est
  execute **une seule fois**.
* Recharger la configuration ne rouvre pas la fenetre : seul un redemarrage de
  l'application le fait. Le bouton **Tester** du formulaire permet de valider
  le script entre-temps.

### Forme des commandes

Trois ecritures sont acceptees pour `init_script`, `start_script` et
`stop_script` :

```
C:\Tools\tv_on.bat                     chemin simple
"C:\Mes outils\tv on.ps1" -Mode TV     chemin avec espaces et arguments
taskkill /IM steam.exe /F              ligne de commande quelconque
```

Le mode de lancement est deduit de l'extension : `.bat` et `.cmd` passent par
`cmd.exe /s /c`, `.ps1` par `powershell -NoProfile -ExecutionPolicy Bypass
-File`, le reste est lance directement. Une commande non reconnue comme
fichier est confiee a `cmd.exe`, ce qui couvre les commandes internes.

Le repertoire de travail est celui du script, sauf indication contraire.

---

## 4. Architecture du code

```
src/
  go.mod                        module "procwatch"
  app.manifest                  Common Controls 6 + DPI (integre par rsrc)
  assets/                       icone embarquee (go:embed) + source .ico
  cmd/procwatch/                point d'entree : cablage des modules uniquement
  internal/
    appinfo/                    nom, version, noms de fichiers
    config/                     modele de donnees, lecture/ecriture atomique
    proc/                       inventaire des processus + regles de correspondance
    engine/                     boucle de surveillance et machine a etats
    executor/                   analyse et execution des commandes
    logging/                    journal avec rotation
    autostart/                  cle de registre Run
    platform/                   instance unique, ShellExecute, MessageBox
    ui/                         systray, menus et fenetres (walk)
```

Principes retenus, pensés pour l'evolution :

1. **Le point d'entree ne contient aucune logique.** Ajouter un mode service
   Windows ou une interface en ligne de commande revient a ecrire un nouveau
   `cmd/`, sans toucher au reste.
2. **La configuration est une donnee pure.** L'etat d'execution
   (`isRunning`, fenetre d'init) vit dans le moteur, jamais dans le fichier
   JSON. Le cahier des charges suggerait de les melanger ; les separer evite
   qu'un etat transitoire se retrouve serialise sur le disque.
3. **Le moteur est teste sans Windows.** `proc.Prober` et le lanceur de
   scripts sont des interfaces ; les tests injectent un inventaire simule et
   verifient la machine a etats, delai d'initialisation compris.
4. **Une seule goroutine detient l'etat.** Les commandes exterieures
   (rechargement, bascule, tick force) passent par un canal, ce qui supprime
   tout verrou sur le chemin critique.
5. **Rien ne bloque la boucle.** Les scripts partent dans des goroutines
   dediees ; un script qui ne rend jamais la main ne fige pas la surveillance.
6. **Ecritures atomiques.** `config.json` est ecrit dans un fichier temporaire
   puis renomme, avec conservation de la version precedente en `.bak`.

### Ecarts assumes par rapport au cahier des charges

| Point | Choix | Raison |
|-------|-------|--------|
| `getlantern/systray` | Remplace par `walk.NotifyIcon` | Deux boucles de messages Windows concurrentes provoquent des blocages lorsqu'une fenetre modale s'ouvre depuis le menu. `walk` couvre l'icone, le menu, les fenetres et les bulles natives avec une seule boucle et une dependance de moins |
| `isRunning` dans la structure `Watcher` | Deplace dans le moteur | Un champ non exporte avec une balise `json:"-"` n'a aucun effet ; l'etat n'a pas sa place dans le fichier de configuration |
| Emplacement de la configuration | Toujours a cote de l'executable | Choix de deploiement portable ; surchargeable par `-config` |

---

## 5. Developpement

```bat
cd src
go test ./...                  :: tests unitaires
go vet ./...                   :: analyse statique
go build ./...                 :: compilation de tous les paquets
```

Les paquets `config`, `proc` (correspondance), `engine` et `executor`
(analyse des commandes) se compilent et se testent sur tout systeme ; `ui`,
`platform`, `autostart` et l'inventaire des processus sont sous
`//go:build windows`.

Regeneration des icones apres modification du visuel :

```bat
powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
_compilation.bat /res
```

### Pistes d'evolution deja preparees

* **Service Windows** : le moteur ne depend pas de l'interface (`Notifier` est
  une interface, `SetNotifier` accepte `nil`).
* **Autres declencheurs** (fenetre active, session verrouillee, horaire) :
  ajouter un producteur d'evenements a cote de `proc.Prober`.
* **Nouveaux types d'action** : `executor.Kind` centralise les modes de
  lancement.
* **Deploiement en entreprise** : `PROCWATCH_CONFIG` permet de pointer une
  configuration commune en lecture seule.
