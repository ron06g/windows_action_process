# Plan d'implementation - nouvelles fonctionnalites

Maquettes de reference : https://claude.ai/artifact/9jqmqJYfGP2g35Q8aA5DJ4
(canevas prive ; 13 ecrans : Options, Markdown, JSON, texte, NFO, IdeaList).

Fonctionnalites couvertes :

1. Refonte de la page d'options : onglets regroupes par categories.
2. IdeaList : liste d'idees ouverte depuis l'icone, stockee dans des fichiers `.md`.
3. Gestionnaire de raccourcis clavier (execution, saisie de texte, actions ProcWatch).
4. Visionneuses/editeurs : Markdown, JSON, texte (`.txt`) et NFO (`.nfo`), toutes
   avec numeros de ligne.

## Etat d'avancement

**Phase 0 terminee (2026-12-06).** Socle `internal/webui` en place, fenetre de
diagnostic (`-webdebug`), auto-test (`-webselftest N`) et outil de mesure
(`tools\mesure_webview2.ps1`). Constats :

- Liaison : ni `edge.Chromium` (appelle `os.Exit(1)` sur toute erreur, ne
  ferme jamais le controleur) ni `pkg/webview2` (panique a l'initialisation).
  Retenu : liaisons COM maison minimales, rangs releves dans `WebView2.h` ;
  `webviewloader` (chargeur sans DLL) et `combridge` (gestionnaires COM) de
  go-webview2.
- Memoire : repos inchange tant qu'aucune fenetre web n'a ete ouverte
  (~15,9 Mo) ; ~18,3 Mo apres la premiere ; plafond ~23 Mo apres 25
  ouvertures (dont ~4 Mo gardes par le runtime Go, ~2,5 Mo de code natif du
  moteur). Aucun processus du moteur apres fermeture. Ouverture ~275 ms.
- Reseau : sans precaution, le moteur contacte Microsoft des son lancement
  (configuration Edge avec identifiant client, SmartScreen et telemetrie,
  rapports d'erreurs, WPAD). Tout ce qui passe par la pile reseau de
  Chromium est desormais coupe (resolution de noms neutralisee, proxy
  desactive, SmartScreen desactive). **Point ouvert :** tant qu'une fenetre
  est ouverte, le processus principal du moteur ouvre encore quelques
  connexions HTTPS vers `substrate.office.com` (Microsoft 365), identifie
  par capture `pktmon` (nom de serveur TLS) : environ 3 salves de 2
  connexions par minute d'ouverture. Composant natif d'Edge, hors pile
  reseau de Chromium ; ni les options Chromium, ni le mode InPrivate, ni
  aucune option documentee de WebView2 ne le coupent. Aucun compte n'est
  connecte dans le moteur ; le contenu, chiffre, reste inconnu. A trancher
  avant la phase 1.
- Vues en mode InPrivate : aucun profil, rien de persistant dans le dossier
  de donnees ; l'etat des pages vit cote Go.
- Limite reseau acceptee par l'utilisateur le 2026-12-06.

**Phase 1 terminee (2026-12-06).** Page d'options en fenetre web, ancien
dialogue `walk` supprime. Decisions : pas de double-clic sur l'icone (un
seul reglage `tray_left_click`, cle plate dans le style des cles
existantes) ; libelles des pages accentues. Onglets Outils (Raccourcis,
Visionneuses, IdeaList) ajoutes avec leur phase. Verifie : tests de
`options` et `config`, logique de la page au navigateur integre (faux pont),
enregistrement reel et capture de la fenetre dans ProcWatch.

**Journal desactive par defaut (2026-12-06).** Nouveau niveau `off`, valeur
par defaut ; le fichier n'est cree qu'a la premiere ecriture.

**Phase 2 terminee (2026-12-06).** IdeaList : paquet `internal/idealist`
(lecture/ecriture sans perte, operations, rejeu), fenetre volante dans
`webui`, page avec glisser-deposer et clavier, onglet IdeaList des options,
entree de menu et clic gauche. Ecarts au plan : surveillance par relecture
toutes les 2 s pendant l'affichage seulement (pas de ReadDirectoryChangesW,
peu fiable sur le lecteur virtuel de Google Drive) ; reglages
"recharger quand le fichier change" et "modifications simultanees" de la
maquette non retenus (toujours recharger, toujours rejouer) ; pas de
prechargement. Verifie : tests de `idealist`, `config`, `options` ;
interactions au navigateur integre (faux pont) ; essai reel (rejeu,
surveillance, BOM et CRLF conserves, capture de la fenetre volante).
- Effet de bord corrige : `webviewloader` modifie l'environnement du
  processus ; `executor.scriptEnv` le retire de celui des scripts.

**Phase 3 terminee (2026-12-06).** Raccourcis clavier : paquet
`internal/hotkeys` (portable : combinaisons, validation, variables ;
Windows : fil dedie, `RegisterHotKey`, crochet bas niveau, saisie simulee,
collage), onglet Raccourcis des options (saisie de la combinaison avec
verdict, editeur en ligne), rappel des raccourcis dans le menu de l'icone.
Ecarts au plan :
- `keys` est une chaine canonique lisible (`"Ctrl+Alt+Win+0"`) et non un
  objet `{modifiers, vk}` ; `label` garde la saisie (`"Ctrl+Win+AltGr+@"`).
- Constat : l'Explorateur avale toutes les combinaisons Win+chiffre, meme
  acceptees par `RegisterHotKey` - dont Ctrl+Win+AltGr+@, l'exemple du
  cahier des charges. Elles passent par un crochet clavier bas niveau, pose
  seulement si l'une d'elles est active (ou pendant leur saisie dans les
  options).
- Le collage restaure le presse-papier format par format (metafichiers
  compris) et tient le texte hors de l'historique Win+V.
- Pas de duree maximale pour les commandes des raccourcis ; un echec rapide
  est signale par une bulle.
- Le menu de l'icone ne liste pas les raccourcis : il rappelle seulement,
  a droite des entrees, ceux des actions ProcWatch (une saisie declenchee
  depuis le menu viserait le menu lui-meme).
Verifie : tests de `hotkeys`, `config`, `options`, `executor` ; page au
navigateur integre (faux pont) ; essai reel par frappes simulees dans une
fenetre d'essai (saisie AZERTY de Ctrl+Win+AltGr+@, collage avec
restauration de texte, HTML, image et dessin, execution, commande
introuvable, suspension de la surveillance, combinaison reservee Win+L) et
dans la vraie page d'options (suspension pendant la saisie, libelle AltGr,
reprise). Reste a faire a la main : la saisie dans un navigateur et dans
Word, avec un vrai clavier.

**Phase 4 terminee (2026-12-06).** Visionneuses Markdown, JSON, texte et NFO :
paquets portables `textview`, `jsonview`, `mdview`, `viewer` (session de
fenetre testee hors Windows), page `viewer.html` (`zone.js` : zone de
saisie sur calque colore, numeros, lignes visibles seules), ouverture par
la ligne de commande avec transmission a l'instance en cours, entree de
menu « Ouvrir un fichier... », associations (`fileassoc`), onglet
Visionneuses des options. Ecarts au plan :
- Surveillance par relecture des attributs toutes les 2 s, fenetre
  ouverte seulement (comme IdeaList), pas de ReadDirectoryChangesW.
- Edition sans bibliotheque (pas de CodeMirror) ; au-dela de 4 Mo, lecture
  seule en mode simple (mesure : la zone de saisie coute ~3 ms par Mo a
  chaque image) ; refus au-dela de 50 Mo comme prevu.
- JSON : l'analyseur est ecrit pour l'occasion (messages et corrections),
  la vue lisible est en lecture seule (edition en brut), l'arborescence
  se charge par branche.
- `.log` (texte) et `.diz` (NFO) ouverts aussi ; associations proposees
  pour .md/.markdown, .json, .txt, .nfo.
- Associations a la demande seulement (bouton), jamais automatiques.
- Non fait : cocher une tache dans l'apercu Markdown.
Verifie : tests des nouveaux paquets (aller-retour des encodages, erreurs
JSON recoupees avec encoding/json, corrections qui reparent, rendu sans
HTML ni image distante, enregistrement atomique, liens et images,
associations dans une cle de registre d'essai) ; page au navigateur
integre contre une vraie session Go (quatre modes, edition, correction,
encodages, gros fichiers) ; essai reel : trois fichiers passes en
argument, transmission a l'instance en cours (42 ms), image locale,
rechargement apres modification sur le disque. Executable : 9,25 Mo
(+0,84 Mo). Non verifie dans le vrai registre : « Definir par defaut... ».

**Phase 5 terminee (2026-12-06), sauf les mesures.** Cases des listes de
taches cochables dans l'apercu Markdown (vue divisee : annulable par
Ctrl+Z ; apercu ; figees en lecture) ; page de diagnostic alignee sur la
convention d'accents des pages ; outil de mesure corrige (message d'erreur
final) ; compilation complete par `_compilation.bat` verifiee (tests
compris, 9,25 Mo). Documentation mise a jour (README, CLAUDE.md).
**Mesures non refaites** : Microsoft Defender a classe le binaire compile
comme `Trojan:Win32/Bearfoos.A!ml` (faux positif d'apprentissage
automatique, au lancement depuis le dossier temporaire), l'a mis en
quarantaine avec `build\ProcWatch.exe` et a supprime la cle Run de
l'utilisateur. Le meme binaire analyse sans lancement ne declenche rien. A
reprendre une fois le faux positif traite par l'utilisateur (signalement a
Microsoft, autorisation dans Securite Windows). Les six cycles mesures
avant l'arret (ouverture 270 a 300 ms, tas Go 3,6 a 4,1 Mo) sont conformes
a la phase 0.

Toutes les fonctionnalites du plan sont en place. Restent a l'utilisateur :
la saisie par raccourci au vrai clavier (navigateur, Word), « Definir par
defaut... » dans le vrai registre, et le faux positif de Defender.

---

## 1. Decisions prises

| Sujet | Decision |
|-------|----------|
| Technologie des nouvelles fenetres | WebView2 (moteur web integre a Windows), comme l'application `systray_service_nfc`. `walk` ne sait produire ni ce rendu, ni l'affichage Markdown, ni une liste reorganisable a la souris |
| Ce qui reste en `walk` | Icone de notification, menu, fenetre principale des regles, formulaire de suivi, recherche de processus. Aucune migration de ces fenetres dans ce plan |
| Cycle de vie | Une fenetre web est creee a l'ouverture et detruite a la fermeture. Objectif mesure : sans fenetre web ouverte, l'empreinte reste celle d'aujourd'hui (~15 Mo prives) |
| Reseau | Aucun. Pages embarquees dans l'executable (`go:embed`), politique de securite `default-src 'none'`, toute navigation hors de l'origine interne annulee, liens externes ouverts dans le navigateur par ShellExecute |
| Partage cloud | Aucun connecteur, aucun compte, aucun jeton : IdeaList lit et ecrit un fichier place dans un dossier synchronise (Google Drive pour ordinateur, OneDrive / bibliotheques Teams). Le client de synchronisation assure le transport |
| Logique metier | En Go, dans des paquets testables hors Windows (regle 4 de `CLAUDE.md`). Les pages ne sont que des vues |

---

## 2. Architecture cible

```
walk (systray, menu, fenetre des regles)
   |  ouvre
   v
webui.Host  --- fenetre Win32 + controleur WebView2 ---  pages HTML embarquees
   ^   |                                                  (options, idealist,
   |   |  messages JSON (postMessage / PostWebMessageAsJson)  viewer)
   |   v
 ponts Go : optionsBridge, ideaBridge, viewerBridge, hotkeyBridge
   |
   +-- config.Store (inchange : UI -> Store.Update -> Save -> OnChange)
   +-- mdview, jsonview, textview, idealist     (portables, testes)
   +-- hotkeys, fileassoc, filewatch, platform  (Windows)
```

Le flux de donnees de `CLAUDE.md` est conserve : les pages ecrivent dans le
`Store`, jamais dans le moteur ; le moteur ne connait pas les pages.

### Nouveaux paquets

| Paquet | Build | Role |
|--------|-------|------|
| `webui` | windows | Fenetre hote Win32, environnement WebView2 partage, pont de messages, service des ressources embarquees, reglages de securite, DPI |
| `webui/assets` | - | CSS commun (jetons de couleur de l'application NFC), composants (onglets, groupes, interrupteurs, barre d'etat), `bridge.js`, une page par type de fenetre |
| `mdview` | portable | Rendu Markdown GFM (tableaux, cases a cocher) via goldmark, HTML brut desactive ; sommaire ; correspondance ligne source -> bloc pour le defilement synchronise |
| `jsonview` | portable | Validation avec position d'erreur (ligne, colonne, message francais), statistiques, arborescence, formater / compacter / trier |
| `textview` | portable | Detection d'encodage et decodage (UTF-8, UTF-16 avec BOM, Windows-1252, CP437), fins de ligne, comptages |
| `idealist` | portable | Lecture et ecriture sans perte des listes de taches Markdown, operations, rejeu sur une version plus recente du fichier |
| `hotkeys` | windows (+ modele portable) | Enregistrement des raccourcis globaux, execution des actions |
| `fileassoc` | windows | Inscription de ProcWatch dans "Ouvrir avec" (HKCU), ouverture de la page Applications par defaut |
| `filewatch` | windows | Surveillance d'un fichier (ReadDirectoryChangesW sur le dossier parent, filtre, anti-rafale) avec repli en relecture |

`platform` gagne la transmission d'un fichier a l'instance deja lancee
(section 4.5).

### Nouvelles dependances

| Module | Usage |
|--------|-------|
| Liaison WebView2 (choix en phase 0) | Controleur WebView2 sans cgo |
| `github.com/yuin/goldmark` | Rendu Markdown, pur Go |
| `golang.org/x/text` | Decodage CP437, Windows-1252, UTF-16 |

Le commentaire "Dependances directes attendues" de `go.mod` sera mis a jour.

### Ajouts a la configuration

Tous optionnels : un `config.json` existant reste valide, `Normalize()`
complete les valeurs absentes.

```json
{
  "tray_left_click": "main_window",
  "viewers": {
    "line_numbers": true,
    "word_wrap": false,
    "font": "Cascadia Mono",
    "font_size": 13,
    "reload_on_change": true,
    "markdown": { "open_mode": "read", "sync_scroll": true },
    "json": { "open_mode": "pretty", "side_panel": "tree", "indent": 2 },
    "text": { "txt_encoding": "auto", "nfo_encoding": "cp437", "nfo_dark": true }
  },
  "hotkeys": {
    "enabled": true,
    "items": [
      {
        "id": "hk-001",
        "keys": "Ctrl+Alt+Win+0",
        "label": "Ctrl+Win+AltGr+@",
        "kind": "type",
        "text": "prenom.nom@exemple.fr",
        "method": "keystrokes",
        "command": "",
        "action": "",
        "enabled": true
      }
    ]
  },
  "idealist": {
    "enabled": false,
    "files": ["D:\\Projets\\ProcWatch\\IDEES.md"],
    "reload_on_change": true,
    "conflict": "merge",
    "close_on_blur": true
  }
}
```

Regle 1 de `CLAUDE.md` respectee : positions de fenetres, onglet actif,
etat "epingle" d'IdeaList ne sont pas de la configuration et ne vont pas
dans ce fichier.

---

## 3. Phases

Chaque phase se termine par un etat compilable et utilisable. Une
fonctionnalite inachevee reste desactivee par defaut.

| Phase | Livrable | Taille | Depend de |
|-------|----------|--------|-----------|
| 0 | Socle WebView2 + mesures | M | - |
| 1 | Page d'options par onglets | M | 0 |
| 2 | IdeaList | L | 0, 1 |
| 3 | Raccourcis clavier | M | 0, 1 |
| 4 | Visionneuses MD, JSON, TXT, NFO | L | 0, 1 |
| 5 | Finitions, documentation | S | tout |

Les phases 2, 3 et 4 sont independantes entre elles : l'ordre peut changer.

---

## 4. Detail des phases

### 4.0 Phase 0 - Socle WebView2

But : ouvrir une fenetre web depuis le menu, echanger des messages avec Go,
la fermer, et mesurer le cout reel avant d'aller plus loin.

1. **Choix de la liaison.** Criteres : sans cgo ; insertion du controleur dans
   une fenetre Win32 existante ; acces a WebMessageReceived,
   NavigationStarting, WebResourceRequested, aux reglages (Settings) et a la
   fermeture du controleur. Candidats :
   - `github.com/wailsapp/go-webview2` (MIT, v1.0.23 de novembre 2025) :
     chargeur `webviewloader` porte en Go,
     `GetAvailableCoreWebView2BrowserVersionString`. La documentation publiee
     de `pkg/edge` ne montre plus de type d'insertion dans un HWND : a
     verifier dans le code source avant de s'engager.
   - `github.com/jchv/go-webview2` (MIT) : cree sa propre fenetre via une
     interface `WebView` ; insertion dans un HWND existant non documentee ;
     charge une `WebView2Loader.dll` embarquee.
   - Repli : liaisons COM maison limitees aux interfaces utiles (environnement,
     controleur, webview, reglages, 4 gestionnaires d'evenements), le
     chargeur `webviewloader` creant l'environnement. `go-ole` est deja une
     dependance.
2. **Fil d'execution.** Verifie : `walk` appelle `OleInitialize` (STA) sur le
   fil de l'interface (`windowgroup.go`), ce qu'exige WebView2. Les fenetres
   web sont donc creees sur ce fil ; leurs messages sont distribues par la
   boucle de `walk` (meme fil, `DispatchMessage`).
3. **`webui.Host`.** Classe de fenetre propre ; procedure de fenetre creee
   **une seule fois** (piege `windows.NewCallback` de `CLAUDE.md`).
   `WM_SIZE` -> dimensions du controleur ; `WM_DPICHANGED` ; `WM_CLOSE`
   transmis a la page (modifications non enregistrees) ; `WM_DESTROY` ->
   fermeture du controleur.
4. **Environnement partage.** Cree au premier besoin, libere a la fermeture de
   la derniere fenetre web, pour que les processus `msedgewebview2` se
   terminent. Dossier de donnees : `%LOCALAPPDATA%\ProcWatch\WebView2`,
   jamais a cote de l'executable (Program Files en lecture seule ; cle USB
   du mode portable).
5. **Securite.** Ressources servies depuis une origine interne via
   WebResourceRequested (lecture dans `embed.FS`) ; CSP
   `default-src 'none'` ; NavigationStarting annule toute autre origine ;
   NewWindowRequested -> navigateur par defaut ; outils de developpement
   desactives (activables par un drapeau `-webdebug`) ; menu contextuel par
   defaut, zoom du navigateur, remplissage automatique et enregistrement des
   mots de passe desactives.
6. **Pont de messages.** Protocole `{ "id", "type", "data" }` ; requete /
   reponse correlees par `id` ; evenements pousses par Go. Les messages
   arrivent sur le fil de l'interface : appels `walk` et `Store.Update`
   directs. Travail long (gros fichier, analyse JSON de plusieurs Mo) en
   goroutine, retour par `mw.Synchronize` (passe a `webui` sous forme d'une
   fonction `Dispatch`).
7. **Runtime absent.** Integre a Windows 11 ; si
   `GetAvailableCoreWebView2BrowserVersionString` echoue : message clair et
   lien vers le programme d'installation de Microsoft. La surveillance n'en
   depend pas et continue.
8. **Mesures**, consignees dans le README : taille de l'executable avant /
   apres ; memoire privee au repos ; fenetre ouverte ; apres fermeture ;
   temps d'ouverture a froid et a chaud.

Critere de sortie : une fenetre de test ouverte et fermee 20 fois sans
derive memoire ; retour a l'empreinte de base apres fermeture ; `go vet ./...`.

### 4.1 Phase 1 - Page d'options

1. Assets communs et page `options.html` : onglets **Application** (General,
   Surveillance) | **Outils** (Raccourcis, Visionneuses, IdeaList) |
   **Avance** ; sous-categories a gauche dans un onglet quand il en a besoin
   (maquette Visionneuses). Pastille "modifie" par onglet, pied
   "Annuler les modifications / Enregistrer", comme l'application NFC.
2. `optionsBridge` : `options.get` (extrait de configuration, etat du
   demarrage automatique pour les deux portees, version) ; `options.save`
   (`Store.Update`, puis demarrage automatique).
3. Extraire `applyAutostart` de `options_dialog.go` dans une fonction sans
   `walk` qui rend un compte rendu ; la page affiche "En attente de
   l'elevation..." puis le resultat (UAC inchange, attente hors du fil de
   l'interface).
4. Onglet Avance : niveau de journal, duree maximale d'un script, chemins de
   la configuration et du journal (boutons d'ouverture), version du runtime
   WebView2.
5. Reglage `tray.left_click` (fenetre principale par defaut, pour ne rien
   changer aux habitudes ; IdeaList ensuite). Voir le point ouvert 6 sur le
   double-clic.
6. Supprimer `options_dialog.go` une fois la parite atteinte.

Critere de sortie : les trois modes de demarrage (UAC compris), le mode de
detection et l'intervalle fonctionnent comme avant ; tests de `Normalize()`
pour les nouvelles cles.

### 4.2 Phase 2 - IdeaList

**Format du fichier** (`idealist`, teste) :

- `- [ ] texte` et `- [x] texte` ; 2 espaces par niveau a l'ecriture ; en
  lecture, 4 espaces, tabulations et `*` sont acceptes.
- Le premier titre `# ` donne le nom de l'onglet, sinon le nom du fichier.
- **Sans perte** : le document est une liste de lignes ; une ligne non
  touchee est reecrite a l'octet pres ; BOM et fins de ligne conserves. Test
  de reference : lecture puis ecriture = fichier d'origine, pour toutes les
  donnees de test.
- Operations : cocher, modifier, ajouter, supprimer (avec les sous-idees),
  deplacer un sous-arbre (position + niveau), indenter / desindenter.

**Ecriture et partage** :

- Ecriture immediate apres chaque operation (300 ms d'anti-rafale pendant la
  frappe), atomique (fichier temporaire dans le meme dossier puis
  renommage), **sans `.bak`** dans le dossier synchronise.
- Avant d'ecrire, relecture : si le fichier a change depuis la derniere
  lecture, les operations en attente sont **rejouees** sur la version fraiche
  (cible retrouvee par son texte et celui de ses parents). Cible introuvable :
  l'idee est conservee comme nouvelle idee et un bandeau le signale.
- Detection des copies de conflit creees par les clients de synchronisation
  (`nom (1).md` et variantes) : bandeau d'avertissement.
- Relecture a chaque ouverture de la fenetre ; surveillance (`filewatch`)
  uniquement pendant qu'elle est affichee. Cout nul au repos.

**Fenetre** :

- Style popup, sans bouton dans la barre des taches, au premier plan ;
  fermeture a la perte du focus sauf si epinglee ; Echap ferme.
- Position : coin de la zone de travail le plus proche du curseur au moment
  du clic (`MonitorFromPoint` + `GetMonitorInfo`), ce qui gere une barre des
  taches sur n'importe quel bord. L'icone de `walk` n'expose pas son handle :
  `Shell_NotifyIconGetRect` n'est pas utilisable directement.
- Glisser-deposer en JavaScript (pointer events), changement de niveau par
  le deplacement horizontal. Equivalents clavier : Tab / Maj+Tab,
  Alt+Haut / Alt+Bas. Ctrl+Z annule la derniere suppression.
- Temps d'ouverture mesure en phase 0 ; s'il est trop long, option
  "Precharger IdeaList" (desactivee par defaut, coute de la memoire).

Critere de sortie : tests de lecture/ecriture et de rejeu ; essai reel sur
deux postes avec un dossier Google Drive et un dossier OneDrive.

### 4.3 Phase 3 - Raccourcis clavier

- **Enregistrement** sur un fil dedie (`runtime.LockOSThread`,
  `RegisterHotKey` avec `MOD_NOREPEAT`, boucle `GetMessage`) : independant
  de `walk`. Reapplication a chaque `Store.OnChange`. Un echec (combinaison
  deja prise par une autre application) est remonte ligne par ligne a la
  page.
- **Saisie de la combinaison** dans la page : `keydown` -> modificateurs +
  `code` -> code de touche virtuelle cote Go ; essai d'enregistrement
  immediat pour afficher "Combinaison libre". Les raccourcis actifs sont
  suspendus pendant la saisie.
- **AltGr = Ctrl+Alt** pour Windows : "Ctrl+Win+AltGr+@" sur AZERTY s'inscrit
  comme Ctrl+Alt+Win + touche `0` ; le libelle garde ce que l'utilisateur a
  tape.
- **Actions** :
  - Execution : `executor.Runner.Run` existant (non bloquant, meme analyse
    que les scripts).
  - Saisie : attente du relachement des modificateurs (sinon le texte
    injecte declencherait d'autres raccourcis), puis `SendInput` avec
    `KEYEVENTF_UNICODE`, independant de la disposition du clavier. Variables
    `{date}`, `{heure}`, `{presse-papier}` developpees en code portable
    teste. Methode alternative "collage" : sauvegarde du presse-papier,
    Ctrl+V, restauration.
  - Actions ProcWatch : ouvrir IdeaList, les options, la fenetre principale,
    suspendre la surveillance (via `Synchronize`).
- **Limites a documenter** : pas d'injection dans une fenetre lancee en
  administrateur si ProcWatch ne l'est pas (UIPI) ; combinaisons reservees
  par Windows (Win+L...).

Critere de sortie : tests de validation et de developpement des variables ;
essai de la saisie d'un e-mail en AZERTY dans le Bloc-notes, un navigateur et
Word.

### 4.4 Phase 4 - Visionneuses MD, JSON, TXT, NFO

**Socle commun** (une page `viewer.html`, un mode par type) :

- Une fenetre par fichier ; un fichier deja ouvert est ramene au premier plan.
- **Numeros de ligne dans toutes les vues texte** (texte, NFO, JSON brut et
  lisible, source Markdown) ; desactivables globalement.
- Recherche (Ctrl+F, F3), aller a la ligne (Ctrl+G), retour a la ligne,
  zoom (Ctrl+molette), barre d'etat (ligne, colonne, encodage, fins de ligne,
  taille).
- Rendu virtualise (seules les lignes visibles sont construites) pour les
  gros fichiers ; au-dela de 50 Mo, ouverture refusee avec un message.
- Edition : `textarea` + calque de coloration + gouttiere de numeros, sans
  bibliotheque tierce. Si ce choix montre ses limites, CodeMirror 6 embarque
  est le repli (a decider sur preuve).
- Enregistrement Ctrl+S, atomique, encodage / BOM / fins de ligne conserves ;
  confirmation a la fermeture si modifie ; fichier modifie sur le disque :
  rechargement automatique si rien n'est en cours, sinon bandeau
  "Recharger / Garder ma version".

**Markdown** (`mdview`) : rendu en Go a chaque modification (150 ms
d'anti-rafale) ; HTML brut desactive (un `.md` venu d'un dossier partage ne
peut pas injecter de script) ; sommaire ; defilement synchronise par
attributs `data-line` ; images locales relatives servies depuis le dossier du
fichier (extensions d'image uniquement) ; images distantes bloquees (aucune
requete reseau) ; lien vers un autre `.md` ouvert dans ProcWatch, lien web
dans le navigateur.

**JSON** (`jsonview`) : analyse en Go (150 ms d'anti-rafale) ; position
d'erreur convertie en ligne/colonne ; messages traduits en francais
("virgule attendue apres la valeur de ...") ; correction proposee pour la
virgule manquante ; arborescence construite paresseusement au-dela de
5 000 noeuds ; statistiques calculees sur la derniere version valide.

**Texte** (`textview`) : BOM UTF-8 / UTF-16, sinon UTF-8 valide, sinon
Windows-1252 ; encodage changeable dans la fenetre ; bouton Editer.

**NFO** : CP437 par defaut ; lecture seule ; fond sombre ; interligne egal a
la hauteur de police pour que les blocs se touchent ; police contenant les
caracteres de dessin (Cascadia Mono) ; copie en texte Unicode.

### 4.5 Ouverture des fichiers et associations

- **Ligne de commande** : `ProcWatch.exe "C:\...\README.md"`. Si une instance
  tourne deja, le chemin lui est transmis (`WM_COPYDATA` vers une fenetre
  message dediee, nom de classe fixe) et le second processus se termine sans
  message. Aujourd'hui, une seconde instance affiche "deja en cours
  d'execution" : ce message est conserve sans argument de fichier (ou
  remplace par l'affichage de la fenetre principale de l'instance en cours).
  Le chemin recu est verifie (existe, extension prise en charge).
- **Associations** (`fileassoc`, HKCU uniquement, aucune elevation) : ProgID
  par type, ajout dans `OpenWithProgids`, declaration des capacites,
  `SHChangeNotify`. **Windows protege le choix de l'application par
  defaut** : une application ne peut pas se l'attribuer seule. Le bouton
  "Definir par defaut..." ouvre la page Applications par defaut. Exception :
  une extension sans choix enregistre (souvent `.nfo`) peut etre associee
  directement. Desinscription : bouton dans Avance et drapeau
  `-unregister-files`.

---

## 5. Tests et verification

- `go test ./...` : `mdview`, `jsonview`, `textview`, `idealist`, modele de
  `hotkeys`, `config` (nouvelles cles). Donnees de test dans `testdata/` :
  Markdown GFM, JSON valides et invalides (une erreur par cas), textes dans
  chaque encodage, un vrai `.nfo`, listes d'idees avec indentations mixtes,
  scenarios de rejeu.
- `go vet ./...` pour les paquets Windows sans tests.
- Interface : methode de `CLAUDE.md` (binaire de diagnostic + capture).
  En plus, le drapeau `-webdebug` ouvre les outils de developpement.
- Mesures de la phase 0 refaites en fin de chaque phase.

---

## 6. Risques et points ouverts

1. **Liaison WebView2** : l'insertion dans un HWND existant reste a confirmer
   dans le code source (phase 0). Repli prevu : liaisons maison.
2. **Google Drive (lecteur virtuel)** : les notifications de changement de
   fichier n'y sont pas garanties. Parade : relecture a l'ouverture et
   relecture legere pendant l'affichage.
3. **Raccourcis** : AltGr, dispositions de clavier, UIPI (voir 4.3).
4. **Associations** : le choix par defaut reste a l'utilisateur (voir 4.5).
5. **Taille de l'executable** : WebView2 + goldmark + `x/text` ; a mesurer en
   phase 0 et en phase 4.
6. **Double-clic sur l'icone** : tranche, pas de double-clic (il obligerait
   a retarder chaque simple clic). Un seul reglage "Clic gauche".
7. **Accents** : tranche, libelles des pages web accentues (voir
   `CLAUDE.md`, Conventions).

---

## 7. Documentation a mettre a jour en fin de parcours

- `README.md` : sections Options, IdeaList, raccourcis, visionneuses ;
  tableau des mesures ; nouvelles cles de configuration.
- `CLAUDE.md` : nouveaux paquets, flux des pages, pieges rencontres (a
  completer au fil des phases, comme les pieges actuels).
- `go.mod` : commentaire des dependances directes.
