# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

ProcWatch : utilitaire Windows qui surveille l'apparition et la disparition de
processus et declenche des scripts. Vit dans la zone de notification. Ecrit en
Go, interface graphique `lxn/walk`. Voir `README.md` pour l'usage et
`cahier_des_charges.md` pour la specification d'origine.

## Commandes

Le module Go a sa racine dans **`src/`**, pas a la racine du depot. Toutes les
commandes `go` doivent partir de la.

```bat
_compilation.bat              :: build complet en 1 clic (outils, deps, ressources, tests, build)
_compilation.bat /notest      :: sans les tests
_compilation.bat /res         :: regenere rsrc.syso (icone + manifeste)
_compilation.bat /clean       :: repart d'un etat propre
```

```bat
cd src
go test ./...                                    :: tous les tests
go test ./internal/engine/ -run TestInitScript   :: un seul test
go test ./internal/engine/ -v                    :: un paquet en detail
go vet ./...                                     :: verifie aussi la compilation du paquet ui
go build -trimpath -ldflags="-H windowsgui -s -w" -o ..\build\ProcWatch.exe .\cmd\procwatch
```

`go vet ./...` est le moyen le plus rapide de valider un changement : il
type-verifie tout, y compris `ui`, qui n'a aucun test.

Regeneration de l'icone apres modification du visuel :

```bat
powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
_compilation.bat /res
```

Go peut etre absent du PATH herite par les outils alors qu'il est installe :
verifier `C:\Program Files\Go\bin\go.exe` avant de conclure a une absence.

## Architecture

### Flux de donnees

Deux sens, jamais de boucle :

```
UI ----> Store.Update() ----> Save() ----> OnChange ----> Engine.SetConfig()
                                                     \--> App.OnConfigChange()

Engine.tick() ----> publish(Snapshot) ----> App.OnEngineChange() ----> Synchronize
```

Le moteur n'ecrit jamais la configuration. L'interface n'appelle jamais le
moteur pour changer un reglage : elle ecrit dans le `Store`, qui rediffuse.

### Regles structurantes

1. **La configuration est une donnee pure.** L'etat d'execution (`running`,
   `primed`, fenetre d'initialisation) vit dans `engine.watcherState`, jamais
   dans le JSON. Le cahier des charges suggerait de les melanger.
2. **Une seule goroutine detient l'etat du moteur.** Les commandes exterieures
   passent par `cmdCh` ; `Snapshot()` et `Enabled()` lisent une copie protegee.
   Ne pas ajouter de verrou sur le chemin du `tick`.
3. **Rien ne bloque la boucle.** `executor.Runner.Run` rend la main
   immediatement. Un script qui ne se termine jamais ne doit pas figer la
   surveillance.
4. **Le moteur est testable sans Windows.** `proc.Prober` et `ScriptRunner`
   sont des interfaces ; `engine_test.go` injecte un inventaire simule et
   appelle `applyConfig` puis `tick()` directement, avec une horloge controlee.

### Les deux modes de detection

`detection_mode` choisit le declencheur des cycles, jamais leur contenu : un
cycle (`tick`) est identique dans les deux modes.

- **polling** (defaut) : ticker a `poll_interval_seconds` (0.5 a 3600 s,
  fractions acceptees).
- **events** : le ticker devient un balayage de securite (30 s) ; les reveils
  viennent de `procevents` (WMI pour les processus, hooks WinEvent pour les
  fenetres, souscrits seulement si une regle filtre sur un titre). Le filtrage
  se fait a la source : les criteres des regles actives sont transmis dans
  `EventOptions` (noms de processus injectes dans la requete WQL, criteres de
  titre confrontes dans le rappel du hook, qui ne reveille que sur transition
  d'une fenetre vers ou hors des criteres, ensemble amorce par EnumWindows a
  la souscription). Un bureau au repos ne reveille donc jamais le moteur. Les
  reveils passent par `wakeCh`, sont refiltres par nom contre l'index, puis
  anti-rafale de 250 ms avant le tick. Echec de souscription = retour
  silencieux a la scrutation (le mode evenements est une optimisation, jamais
  une condition de fonctionnement). La souscription est reconciliee a chaque
  `applyConfig` via `reconcileEvents`, uniquement depuis la goroutine de
  boucle.

### Machine a etats d'une regle

Dans `engine.evaluate` :

- **Amorcage** : au premier cycle, l'etat courant est photographie **sans rien
  declencher** (sauf `fire_on_initial_state`). Un rechargement de configuration
  qui ne change pas les criteres conserve l'etat, pour ne pas rejouer un
  demarrage fantome.
- **init** : fenetre armee **uniquement au demarrage de l'application**
  (`applyConfig(cfg, initialStart=true)`). A l'echeance, `init_condition`
  tranche une fois pour toutes : `absent` (defaut), `running` ou `always`.
  Seule `absent` referme la fenetre par anticipation quand le processus
  apparait. Un rechargement ne la rouvre jamais.
- **start / stop** : sur transition uniquement.

### Cout des trois criteres de detection

Le `tick` les evalue dans cet ordre pour une raison :

| Critere | Cout |
|---------|------|
| `process_name` | gratuit, index `map[nom][]*watcherState` |
| `window_title` | `EnumWindows` une fois par cycle, seulement si une regle en depend |
| `cmd_filter` | ouvre le processus ; seulement pour les noms deja retenus, resultat mis en cache par PID |

Ne pas casser cet ordre en ajoutant un critere couteux avant les autres.

### Paquets

`config` (donnees + ecriture atomique), `proc` (inventaire + correspondance),
`engine` (boucle), `procevents` (souscription WMI + hooks WinEvent du mode
evenements), `executor` (analyse et lancement des commandes), `logging`,
`autostart` (cles Run session et machine ; un vrai service Windows est ecarte
delibere : session 0 = pas de systray ni de scripts dans la session
utilisateur), `platform` (instance unique, ShellExecute, RunElevated),
`ui`. `cmd/procwatch/main.go` ne fait que du cablage : ajouter un mode service
ou une CLI = ecrire un nouveau `cmd/`, sans toucher au reste. Le drapeau
`-autostart-machine` est le mode assistant relance en eleve (UAC) par la page
d'options pour ecrire la cle Run de la machine.

`config`, `proc`, `engine` et `executor/command.go` se compilent et se testent
partout. `ui`, `platform`, `procevents` et les fichiers `*_windows.go` sont
sous `//go:build windows`.

## Pieges (tous rencontres, tous couteux)

**`_compilation.bat` doit rester en CRLF.** En LF, cmd.exe ne retrouve pas les
etiquettes `goto` et echoue avec un message incomprehensible. Protege par
`.gitattributes`.

**`rsrc.syso` n'est pas optionnel.** Sans le manifeste Common Controls 6,
`walk.NewMainWindow()` echoue et l'application ne demarre pas. C'est l'etape 4
du script de compilation.

**`declarative.Dialog.Create(owner)` retourne une seule valeur** (`error`),
alors que `.Run(owner)` en retourne deux (`int, error`).

**`declarative.RadioButton` n'a pas de propriete d'etat initial.** D'ou le
`Create` puis `SetChecked` puis `dlg.Run()` de `watcher_dialog.go`. Les boutons
d'un meme groupe doivent en outre etre des enfants **consecutifs** du meme
conteneur : `walk.NewRadioButton` ne regarde que le dernier enfant ajoute.

**Tout appel a walk doit se faire depuis le fil de la boucle de messages.** Les
callbacks du moteur arrivent depuis sa goroutine : passer par
`mw.Synchronize`. Modifier une arborescence pendant le traitement d'un
evenement du `TreeView` doit aussi passer par `Synchronize`.

**Proteger les gestionnaires d'evenements contre les widgets nuls.** Un
evenement peut survenir pendant la construction, avant que `AssignTo` ait
affecte le pointeur.

**`walk.TreeItem.Parent()` doit retourner une interface nulle**, pas un
pointeur nul type : `if n.treeParent == nil { return nil }`.

**`HScroll: true` sur un `TextEdit` desactive le repli automatique du texte**
(style `WS_HSCROLL`). L'omettre pour obtenir un retour a la ligne.

**`windows.NewCallback` alloue un tremplin qui n'est jamais libere.** Le rappel
de `EnumWindows` est cree une seule fois, a la construction du prober ; celui
des hooks WinEvent est une variable de paquet.

**Les parametres 32 bits d'un rappel Windows x64 arrivent avec la moitie haute
du registre indefinie.** Comparer le `uintptr` complet (`idObject != 0`) rejette
silencieusement tous les evenements ; tronquer d'abord (`int32(uint32(v))`).
Rencontre dans le rappel WinEvent de `procevents`.

**`NextEvent` (WMI) signale son depassement de delai par une erreur.** Elle se
reconnait a la duree de l'appel plutot qu'au HRESULT exact, que la couche
d'automation ne restitue pas fidelement. Voir `watchWMI`.

**Deux `ExecNotificationQuery` simultanes depuis deux threads MTA frais
peuvent s'interbloquer** (negociation de securite COM au premier proxy) : la
seconde souscription ne rend jamais la main. Etablir les ecoutes
sequentiellement. Reunir creation et disparition en une seule requete
`__InstanceOperationEvent` avec predicat `__Class` ne marche pas non plus : la
souscription est acceptee puis ne livre aucun evenement. Enfin, les
souscriptions WITHIN comptent dans un quota par utilisateur ("violation de
quota" a la souscription) : les instances tuees liberent leur part avec
plusieurs minutes de retard, ce qui piege les tests repetes.

**`cmd.Wait()` attend la fermeture des tuyaux de sortie, pas seulement la fin
du processus.** Un script qui lance un programme resident (`start /B`) lui
transmet ses sorties par heritage : sans `cmd.WaitDelay`, `RunSync` ne rendait
son verdict qu'a la fermeture du resident. La borne est posee dans
`executor/runner.go` ; `exec.ErrWaitDelay` est traduit en `Result.Detached`, pas
en erreur.

**Ne pas reintroduire `debug.SetGCPercent` / `debug.FreeOSMemory`.** Teste et
mesure : degrade l'empreinte d'environ 1,5 Mo au lieu de l'ameliorer.

## Tester l'interface graphique

Aucun test automatise ne couvre `ui`. Pour valider un changement visuel :
construire un binaire de diagnostic qui appelle le vrai chemin (patch temporaire
de `App.Run` qui declenche l'action apres quelques secondes), le lancer, puis
capturer la fenetre.

Pieges du harnais de test, pas du code :

- Appeler `ShowWindow` depuis un autre processus n'est **pas representatif** :
  Windows reinterprete le premier appel via le `STARTUPINFO` du lanceur.
- Une capture d'ecran exige `SetProcessDPIAware()` dans le processus qui
  capture, sinon `GetWindowRect` et `CopyFromScreen` travaillent a des echelles
  differentes et l'image est tronquee.
- Chaque appel a l'outil PowerShell est un **nouveau processus** : les types
  `Add-Type` et le PATH ne persistent pas d'un appel a l'autre.

## Conventions

Commentaires, documentation, messages de commit et libelles d'interface sont en
**francais sans accents** (contrainte d'origine des fichiers `.bat`, appliquee
uniformement depuis). Les commentaires expliquent *pourquoi*, pas *quoi*.

Les messages de commit sont structures : titre court, puis sections thematiques
decrivant l'intention et, le cas echeant, ce qui a ete verifie.
