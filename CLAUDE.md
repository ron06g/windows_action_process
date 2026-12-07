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

Mesure du cout des fenetres web (memoire, temps d'ouverture, connexions) :

```bat
powershell -ExecutionPolicy Bypass -File tools\mesure_webview2.ps1 -Cycles 20
```

Regeneration des icones (application et types de fichiers) apres
modification du visuel ; `-Apercu <dossier>` ajoute une planche PNG :

```bat
powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
_compilation.bat /res
```

Les icones sont compilees dans `rsrc.syso` dans un ordre fixe (liste `ICONS`
de `_compilation.bat`) ; leur rang est celui des constantes de
`assets/assets.go`, utilisees par `fileassoc` (`DefaultIcon`) et par les
visionneuses (`WindowSpec.Icon`). Changer l'ordre d'un cote impose de le
changer de l'autre. `_compilation.bat` regenere `rsrc.syso` si une icone est
plus recente que lui. `fileassoc.RefreshIcons`, au demarrage, remet a jour
l'icone des types deja inscrits par le meme executable.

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

### Fenetres web (WebView2)

Les nouvelles fenetres (page d'options refaite, IdeaList, visionneuses) sont
des pages HTML affichees par WebView2, le moteur web integre a Windows ; `walk`
garde l'icone, le menu et les fenetres existantes. Plan et maquettes :
`plan_nouvelles_fonctionnalites.md`.

- `webui.Manager` cree les fenetres, sur le fil de la boucle de messages de
  `walk` (STA, deja initialise par walk). Un seul environnement WebView2 est
  partage, cree a la premiere ouverture et **libere a la fermeture de la
  derniere fenetre** : sans fenetre ouverte, aucun processus du moteur.
- Les pages sont embarquees (`internal/webui/assets`) et servies sous
  `http://procwatch.localhost/` par interception (WebResourceRequested),
  avec une CSP stricte. Toute navigation hors de cette origine est annulee ;
  un lien web suivi par l'utilisateur part dans le navigateur par defaut.
- Dialogue page <-> Go : `pw.call(methode, donnees)` (reponse correlee par
  `id`) et `pw.on(evenement, fn)` cote page (`assets/bridge.js`) ;
  `WindowSpec.Handler` et `Window.Emit` cote Go. Le gestionnaire tourne sur le
  fil de l'interface : travail long en goroutine, retour par `Emit`.
- Liaisons COM maison et minimales (`com_windows.go`), gestionnaires
  d'evenements via `combridge` (pont COM de go-webview2), chargeur
  `webviewloader` (sans DLL). Voir les pieges ci-dessous.
- Modifications non enregistrees : la page appelle `pw.modifie(bool)`
  (methode reservee `webui.modifie`) ; la barre de titre prend alors « ● »
  et, si `WindowSpec.UnsavedPrompt` est renseigne, fermer la fenetre demande
  confirmation. `Window.Close` (fermeture decidee par le programme) passe
  outre.
- `WindowSpec.Resource` sert les ressources propres a une fenetre, demandees
  sous `/local/` (images locales d'un document Markdown, par jeton opaque).

### Page d'options

- `internal/options` (portable, teste) traduit entre la page et la
  configuration : `FromConfig` pour l'affichage, `Patch` pour l'enregistrement
  (seuls les reglages modifies, valides en bloc : une valeur invalide et rien
  n'est ecrit), `DescribeAutostart` pour l'etat du demarrage automatique.
- `ui/options_web.go` : methodes `options.lire`, `options.enregistrer`,
  `options.reinscrire`, `options.ouvrir` ; evenements `options.etat` (en-tete,
  pousse a chaque instantane du moteur s'il change), `options.configuration`
  (configuration modifiee ailleurs), `options.demarrage` (resultat d'une
  elevation UAC). `ui/autostart.go` ecrit le registre.
- Configuration modifiee ailleurs pendant une saisie : un reglage non touche
  suit la nouvelle valeur, un reglage en cours de saisie est conserve. Sans
  cette distinction, enregistrer annulerait en silence le changement venu
  d'ailleurs.
- Groupe "Outils" entre deux separateurs : Raccourcis, Visionneuses (sous-
  categories a gauche), IdeaList. Les styles propres a la page vivent dans
  `assets/options.css`. Une liste deroulante a valeur numerique porte
  `data-nombre`, sinon sa valeur partirait en chaine.
- `options.association` (Definir par defaut..., Retirer) ecrit le registre
  aussitot : action immediate, jamais a l'enregistrement des options.
- `options.choisirFichier` ouvre la boite de dialogue de Windows (differee
  hors du rappel WebView2) ; le choix revient par `options.fichierChoisi`.
  `showOptionsTab` ouvre les options sur un onglet (`options.html#idealist`).

### Raccourcis clavier

- `internal/hotkeys` : partie portable testee (`combo.go` : combinaisons au
  format canonique `Ctrl+Alt+Shift+Win+Touche`, regles de validite ;
  `validate.go` : liste avant enregistrement ; `text.go` : variables
  `{date}`, `{heure}`, `{presse-papier}`, decoupage en frappes, CRLF) et
  partie Windows (`manager_windows.go`, `hook_windows.go`,
  `input_windows.go`, `clipboard_windows.go`).
- `Manager` : fil systeme dedie (`LockOSThread`), fenetre de messages
  (classe sans procedure propre : `DefWindowProcW`), commandes par file +
  `WM_APP+1`. Cree au premier raccourci actif ou au premier essai : sans
  raccourci, aucun fil. `Apply` a chaque changement de configuration (ignore
  si la section `hotkeys` n'a pas change), `Suspend` pendant la saisie d'une
  combinaison dans les options, `Test` pour le verdict.
- `RegisterHotKey` (avec `MOD_NOREPEAT`) pour tout, sauf Win+chiffre
  (`Combo.ShellReserved`) : crochet clavier bas niveau, pose seulement si une
  telle combinaison est active, ou pendant une suspension pour transmettre
  ces combinaisons a la page (`raccourcis.touche`). Voir les pieges.
- Declenchement (fil des raccourcis, sans bloquer) : `ui/hotkeys.go`.
  Execution par `executor.Runner.Run` sans duree maximale, echec rapide
  signale par bulle (`Spec.OnDone`) ; saisie dans une goroutine
  (`Manager.Type` attend le relachement des touches, refuse une cible elevee
  - UIPI) ; actions ProcWatch par `Synchronize`. Les erreurs (bulles) ne
  dependent pas du reglage des notifications.
- Collage : sauvegarde de tous les formats en memoire globale et des
  metafichiers ameliores, texte place avec les formats d'exclusion de
  l'historique, Ctrl+V, 400 ms, restauration si le numero de sequence du
  presse-papier n'a pas bouge.
- Page : `raccourcis.tester` (modificateurs vus par Windows + `keyCode` ->
  forme canonique, nom de la touche, verdict, avertissement), `raccourcis.suspendre`,
  evenements `options.raccourcisEtat` et `raccourcis.touche`. Le libelle
  garde ce que l'utilisateur a tape (AltGr, caractere produit).

### Visionneuses

- Portables et testes : `textview` (encodages, BOM, fins de ligne ; la page
  ne voit que des "\n"), `jsonview` (analyseur maison : erreurs en francais
  avec ligne et colonne UTF-16, correction proposee ; vue lisible avec
  replis ; arborescence par rangs ; statistiques), `mdview` (goldmark, GFM,
  sans HTML brut, `data-line` sur chaque bloc), `viewer` (`Doc` : fichier
  ouvert, enregistrement atomique ; `Session` : toutes les requetes de la
  page, `Handle`).
- `ui/viewer_web.go` ne fait qu'ouvrir les fenetres (une par fichier, cle
  `viewer:` + chemin) et surveiller les fichiers : attributs relus toutes
  les 2 s tant qu'une visionneuse est ouverte, un seul signalement par
  changement (`viewer.fichier`). La page decide du rechargement :
  interrupteur "Suivre le fichier" propre a la fenetre (`suivre`), initialise
  par `viewers.reload_on_change`, jamais par-dessus une modification en
  cours.
- Position et taille : un seul placement pour toutes les visionneuses,
  retenu a la destruction de la fenetre (`WindowSpec.OnPlacement`, appele
  depuis `teardown`, donc aussi a la sortie par `CloseAll`) et restaure avant
  l'affichage (`WindowSpec.Placement`). Logique portable et testee dans
  `webui/placement.go` (`Fit`, `Cascade`, `PlacementStore`) ; fichier
  `etat_fenetres.json` a cote de la configuration, jamais dans
  `config.json` (son ecriture declencherait toute la chaine `OnChange`).
- Page `viewer.html` : `zone.js` (zone de saisie transparente sur un calque
  colore, gouttiere des numeros, seules les lignes visibles construites ;
  mode simple en lecture seule au-dela de 4 Mo) et `viewer.js` (quatre
  modes). JSON lisible : lecture seule, l'edition se fait en brut.
- Ouverture : `ProcWatch.exe fichier` ; si une instance tourne, le chemin lui
  est transmis (`platform.ForwardFiles`, WM_COPYDATA vers la fenetre de
  messages `ProcWatchOuvrir`). Seule l'instance qui detient le verrou
  d'instance unique ecoute (`Deps.ListenFiles`) : une instance d'essai
  (`-allow-multiple`) n'intercepte rien.
- `fileassoc` : ProgID, `OpenWithProgids`, capacites et
  `RegisteredApplications` sous HKCU. Le choix par defaut est protege par
  Windows (UserChoice) : page `ms-settings:defaultapps?registeredAppUser=`
  sauf extension sans choix enregistre. Les tests ecrivent sous
  `HKCU\Software\ProcWatch-essai`, jamais dans les vraies associations.

### IdeaList

- `internal/idealist` (portable, teste) : lecture et ecriture sans perte des
  listes de taches Markdown, operations (cocher, texte, inserer, supprimer,
  deplacer) et rejeu. Les operations portent un etat (cocher : `fait`
  voulu), pas une bascule, et designent leur idee par `Ref` (rang, texte,
  textes des parents, titre de la section) : rejouees sur une version
  modifiee ailleurs, elles touchent la bonne idee ou echouent avec
  `ErrNotFound`.
- Format : titres `#` a `######` = sections (`Document.Sections`, cachees
  sans idee) ; un seul `#` avant les idees = titre de l'onglet ; lignes plus
  en retrait juste sous une idee = sa note (`Item.Note`, sans retrait
  commun), emportee par supprimer, deplacer et l'annulation ; contenu des
  blocs ``` / ~~~ ignore. Un titre ou du texte a la marge coupe la
  hierarchie (`Item.Start`) : une sous-liste ne chevauche jamais un titre.
  Pas de normalisation des retraits (refusee par l'utilisateur) : seules les
  lignes touchees, et celles bornees par `normalize`, sont reecrites.
- Emplacements (`slot`) : devant une idee (`Avant`), fin d'une section
  (`Section`, sans `Avant` : "devant la premiere idee de la section
  suivante" tomberait sous le titre suivant) ou fin de liste ; toujours
  apres la note de l'idee precedente. `texte` porte la note et la note
  affichee (`NoteAvant`) : differente de celle du fichier, refus
  `ErrNoteChanged` plutot qu'ecrasement.
- Page : texte coupe a deux lignes (info-bulle = texte + note), panneau
  d'edition dans la fenetre (une autre fenetre fermerait la fenetre volante)
  qui suspend la fermeture a la perte du focus (`idealist.edition`) ; "+"
  au niveau et dans la section de la derniere idee entierement visible.
- Ligne d'insertion "+ ----" : bouton `.il-inserer` dans chaque carte, a
  cheval sur l'espace de 6 px qui la precede (et sous la derniere carte
  d'une section), visible au survol, hors tabulation. Saisie
  `{ nouvelle, devant: i }` (devant l'idee i, a son niveau) ou
  `{ nouvelle, apres: k }` (apres la sous-liste de k).
- Creation de section : une nouvelle idee saisie `# Titre` (ou `##` a
  `######`) devient l'operation `section` : titre ecrit a l'emplacement de
  la saisie, niveau de la section ou il s'insere sauf `##`+ explicite, et
  jamais 1 par defaut (il nommerait l'onglet). Emplacement `Debut` : devant
  la premiere idee d'une section, ou juste sous son titre et son
  soulignement si elle n'en a pas (une section creee en fin d'une autre a
  pu prendre le texte libre qui suivait). Sections affichees : avec idees,
  vides (ni texte ni sous-section) ou creees ici dans la session
  (`ideaListState.created`).
- Sections pliables, depliees par defaut : etat garde par ProcWatch
  (`ideaListState.folded`, par fichier puis titre, `idealist.replier`),
  pas par la page, qui disparait a chaque perte du focus ; jamais ecrit sur
  le disque. Une idee inseree ou deplacee dans une section repliee la deplie
  (`deplierPour`, avant d'afficher l'onglet recu).
- `ui/idealist_web.go` : fenetre volante (`WindowSpec.Flyout`), relecture des
  fichiers a l'ouverture puis toutes les 2 s tant qu'elle est visible
  (jamais au repos), operation appliquee apres relecture si le fichier a
  change (`File.Changed`), ecriture atomique sans `.bak`. La page ne peut
  ecrire ni ouvrir qu'un fichier configure.
- Modifications exterieures (`idealist.ExternalWatch`, portable, teste ;
  `ui/idealist_external.go`) : taille et date des fichiers relues toutes
  les 10 s, contenu relu et compare (sha256) seulement si elles changent.
  IdeaList annonce ses ecritures AVANT de les faire (`Expect`) : une
  verification tombee entre l'ecriture et l'annonce prendrait sinon sa
  propre ecriture pour exterieure. Bulle seulement IdeaList fermee (ouverte,
  son bandeau le dit) ; un clic l'ouvre sur la liste. Seule activite au
  repos d'IdeaList, desactivable (`idealist.notify_external`).
- Clic sur l'icone pendant que la fenetre est ouverte : la perte du focus la
  ferme avant que le clic n'arrive ; `ideaReopenGuard` evite de la rouvrir
  aussitot (bascule ouvrir/fermer).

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
`hotkeys` (raccourcis clavier globaux, saisie simulee, presse-papier),
`textview`, `jsonview`, `mdview`, `viewer` (visionneuses), `fileassoc`
(associations de fichiers, HKCU),
`engine` (boucle), `procevents` (souscription WMI + hooks WinEvent du mode
evenements), `executor` (analyse et lancement des commandes), `webui`
(fenetres HTML WebView2 : hote Win32, liaisons COM, pont de messages,
ressources embarquees), `options` (modele de la page d'options), `idealist`
(listes d'idees Markdown), `logging`,
`autostart` (cles Run session et machine ; un vrai service Windows est ecarte
delibere : session 0 = pas de systray ni de scripts dans la session
utilisateur), `platform` (instance unique, ShellExecute, RunElevated),
`ui`. `cmd/procwatch/main.go` ne fait que du cablage : ajouter un mode service
ou une CLI = ecrire un nouveau `cmd/`, sans toucher au reste. Le drapeau
`-autostart-machine` est le mode assistant relance en eleve (UAC) par la page
d'options pour ecrire la cle Run de la machine.

`config`, `proc`, `engine`, `options`, `idealist`, `logging`, les fichiers
portables de `hotkeys`, `textview`, `jsonview`, `mdview`, `viewer`,
`fileassoc/groups.go`,
`executor/command.go`, `webui/protocol.go` (protocole de messages, regles
d'acces aux ressources) et `webui/placement.go` (placement des fenetres) se
compilent et se testent partout. `ui`, `platform`, `procevents` et les fichiers `*_windows.go`
sont sous `//go:build windows`.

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

**go-webview2 : ni `pkg/webview2`, ni `edge.Chromium`.** La liaison generee
`pkg/webview2` panique a l'initialisation (un rappel prend une `string`,
refusee par `windows.NewCallback`) : l'importer suffit a faire planter le
programme. `edge.Chromium` appelle `os.Exit(1)` sur toute erreur et n'offre
aucun moyen de fermer le controleur. Seuls `webviewloader` et `combridge` sont
utilises ; les appels COM passent par `webui/com_windows.go`.

**Les rangs des methodes COM viennent de `WebView2.h`** (paquet NuGet
Microsoft.Web.WebView2, `build\native\include`), jamais de la liaison
generee, dont certains accesseurs (`Settings4`, `Controller2`) sont rattaches
a la mauvaise interface. Une interface COM publiee ne change plus.

**`put_Bounds` recoit un RECT de 16 octets : par adresse en x64**, dans deux
registres en ARM64 (`putBounds`). Le passer par valeur donne une vue vide.

**`webviewloader` modifie l'environnement du processus a son chargement**
(variables `WEBVIEW2_*` vides ou forcees). Les scripts en heriteraient, ce qui
neutraliserait les reglages WebView2 des applications qu'ils lancent :
`executor.scriptEnv` les retire.

**Livre a lui-meme, WebView2 contacte Microsoft des son lancement**
(configuration et experimentations Edge avec identifiant client,
SmartScreen et sa telemetrie, rapports d'erreurs reseau, recherche WPAD),
constate par journal reseau (`--log-net-log`). `webui.isolationArgs`
(`--host-resolver-rules="MAP * ~NOTFOUND"`, `--no-proxy-server`,
`--disable-background-networking`) et `IsReputationCheckingRequired = FALSE`
coupent tout ce qui passe par la pile reseau de Chromium. Reste, tant
qu'une fenetre est ouverte, quelques connexions HTTPS du processus principal
du moteur vers `substrate.office.com` (identifie par capture `pktmon` et
SNI) : composant natif d'Edge, absent du journal reseau, insensible a ces
options comme au mode InPrivate, et sans option documentee pour le couper.
Ces options Chromium ne sont pas garanties par Microsoft : refaire
`tools\mesure_webview2.ps1` apres chaque mise a jour du runtime.

**Les vues sont creees en mode InPrivate** (`ICoreWebView2Environment10`) :
aucun profil, rien de persistant dans le dossier de donnees. Les pages ne
doivent donc compter sur aucun stockage du navigateur (localStorage,
IndexedDB) : l'etat vit cote Go.

**Journal desactive par defaut (`log_level: off`) : aucun fichier n'est
cree.** `rotatingFile` n'ouvre le fichier qu'a la premiere ecriture, et le
niveau provisoire du demarrage est `warn` (avant lecture de la
configuration). Tout outil qui lit le journal doit forcer `-loglevel info`
(c'est le cas de `tools\mesure_webview2.ps1`).

**Dans une page, ne pas donner le focus par `requestAnimationFrame`** : le
navigateur suspend ces rappels quand la page n'est pas affichee, et le focus
n'arrive jamais. Le donner aussitot l'element insere dans le document.

**Ne jamais fermer une fenetre web dans un rappel WebView2.** `Window.Close`
poste `WM_CLOSE` ; les autres actions declenchees depuis un rappel passent par
`Window.later`.

**Windows reserve toutes les combinaisons Win+chiffre, meme quand
`RegisterHotKey` les accepte.** Ctrl+Win+0 et Alt+Win+0 sont refusees
(barre des taches) ; Ctrl+Alt+Win+0 - soit Ctrl+Win+AltGr+@ en AZERTY - est
acceptee puis ne se declenche jamais, et n'atteint pas non plus la page
d'options : l'Explorateur l'avale. Un crochet `WH_KEYBOARD_LL` la voit avant
lui (constate par sonde) : `Combo.ShellReserved` les y envoie.

**Une touche avalee pendant que Win ou Alt est enfonce ouvre le menu
Demarrer ou la barre de menus a leur relachement.** Le declenchement injecte
une touche neutre (`VK_E8`) ; la page d'options doit l'ignorer, sinon elle la
prend pour une nouvelle combinaison.

**AltGr est precede d'un Ctrl gauche simule par Windows**, y compris pour
une frappe injectee. Dans un crochet bas niveau, ce Ctrl porte le code de
balayage `0x21D` : c'est ainsi que l'on distingue Ctrl+AltGr de AltGr seul.
Dans la page, il arrive au meme instant que l'Alt droit (`timeStamp`).

**Une grande zone de saisie (textarea) est recalculee en entier a chaque mise
en page**, quoi qu'on modifie ailleurs dans la page et malgre `contain` :
environ 3 ms par Mo, mesure. D'ou le mode simple de `zone.js` au-dela de
4 Mo, et la regle de `Zone.rendre` : toutes les lectures de mise en page
avant la moindre ecriture.

**goldmark n'ecrit aucun attribut sur les blocs de code**, et les lignes d'un
bloc delimite commencent a son contenu, pas a la ligne ```. `mdview` les
rend lui-meme (`codeRenderer`). Les attributs `data-*` passent tous les
filtres de goldmark.

**golang.org/x/text v0.42 et suivantes exigent Go 1.26** : `go get` releve
alors la directive `go` du module sans prevenir. Version figee a v0.41.

**WebView2 : `alert` et `confirm` sont desactives** (dialogues du navigateur
coupes). Une page ne demande jamais confirmation par ce moyen ; les
fermetures passent par `WindowSpec.UnsavedPrompt`.

**Ecrire les caracteres invisibles par leur code** (`0xFEFF`) dans le source
Go, jamais litteralement : une BOM au milieu d'un fichier ne compile pas.

**Microsoft Defender peut classer un binaire de ProcWatch comme
`Trojan:Win32/Bearfoos.A!ml`** (apprentissage automatique, en ligne, au
lancement ; constate sur un binaire lance depuis `%TEMP%` par l'outil de
mesure). Il met alors l'executable en quarantaine et supprime la cle Run
qui le lance. Le meme binaire passe l'analyse sans lancement
(`MpCmdRun -Scan -ScanType 3 -File ... -DisableRemediation`). Consequences :
ne pas compiler par `_compilation.bat` (qui remplace `build\ProcWatch.exe`,
souvent l'executable de travail de l'utilisateur) puis lancer des essais
sans l'accord de l'utilisateur ; ne jamais contourner la detection
(exclusion, restauration, maquillage du code) : remedes a l'utilisateur
(signalement du faux positif, autorisation dans Securite Windows,
signature).

**Pour attribuer un processus ou une connexion au moteur, ne pas se fier a
l'identifiant du parent.** Windows ne le met pas a jour quand le parent meurt ;
les nombreux processus ephemeres du moteur reutilisent des identifiants, et
un processus etranger (Outlook, Teams, qui utilisent aussi
`msedgewebview2.exe`) semble alors descendre de ProcWatch. Critere fiable :
`--user-data-dir=...\ProcWatch\WebView2` dans la ligne de commande, ou enfant
cree apres son parent (`tools\mesure_webview2.ps1`).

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
- Passer un pointeur nul a une fonction Win32 depuis PowerShell exige
  `[NullString]::Value` : `$null` devient une chaine vide (`FindWindow`
  echoue alors sans erreur).
- Le presse-papier de .NET exige un fil STA : `pwsh` 7 est MTA, lancer les
  scripts d'essai par `powershell.exe -STA` (Windows PowerShell 5.1, qui ne
  connait pas `[ushort]` : ecrire `[uint16]`).
- Simuler des frappes (`SendInput`) vise la fenetre au premier plan, quelle
  qu'elle soit : un script d'essai ouvre sa propre fenetre, verifie avant
  chaque envoi qu'elle est au premier plan et s'abstient sinon. Une commande
  `cmd /c` lancee par un raccourci ouvre une console qui prend le premier
  plan ; preferer un `.bat` (console masquee).

La logique d'une page web se teste sans ProcWatch, dans le navigateur
integre : un petit serveur local sert `internal/webui/assets` et fait
preceder `bridge.js` d'un faux `window.chrome.webview` qui repond comme
ProcWatch et consigne les messages envoyes. On clique, on lit l'etat par
JavaScript, on simule les evenements pousses par Go. Pour les visionneuses,
le faux pont relaie les messages a une vraie `viewer.Session` (programme
d'essai temporaire sous `cmd/`, qui peut importer les paquets internes, et
retire ensuite) : la page est testee contre les vraies reponses de Go.
L'integration reelle se verifie ensuite par une capture de la vraie fenetre
(`PrintWindow`, drapeau 2 pour le contenu WebView2).

Pour les fenetres web : `-webdebug` ajoute au menu de l'icone l'entree
"Diagnostic WebView2..." (et active les outils de developpement) ;
`-webselftest N` ouvre et ferme N fois la fenetre de diagnostic sans prendre
le focus, journalise chaque etape, puis quitte. La classe des fenetres hotes
est `ProcWatchWebHost`.

## Conventions

Commentaires, documentation, messages de commit, journal et libelles des
fenetres `walk` sont en **francais sans accents** (contrainte d'origine des
fichiers `.bat`, appliquee uniformement depuis). Les commentaires expliquent
*pourquoi*, pas *quoi*.

Exception decidee le 2026-12-06 : les **libelles des pages web** (fichiers
`assets/*.html`, `*.js`) et les messages que Go leur envoie pour affichage
(erreurs de validation de `options`, `hotkeys`, `viewer`, `textview`,
`jsonview` ; etats du demarrage automatique) sont en **francais accentue**.
Une bulle de notification ou une boite de message qui relaie l'un de ces
messages l'est aussi : une seule source par message.

Les messages de commit sont structures : titre court, puis sections thematiques
decrivant l'intention et, le cas echeant, ce qui a ete verifie.
