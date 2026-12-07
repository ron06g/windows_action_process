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
| Executable | 7,1 Mo (9,25 Mo depuis les fenetres web) |
| Memoire privee | ~15,0 Mo |
| Working set | ~18,5 Mo |
| Processeur au repos | < 0,5 % (cycle de 2 s) |

La memoire au repos a ete remesuree a l'arrivee des fenetres web (section
5) : inchangee tant qu'aucune fenetre web n'a ete ouverte.

Deux ajustements du ramasse-miettes (`SetGCPercent`, `FreeOSMemory` au
demarrage) ont ete testes puis **abandonnes** : mesures a l'appui, ils
degradaient l'empreinte d'environ 1,5 Mo au lieu de l'ameliorer.

---

## 2. Utilisation

L'executable se lance en arriere-plan : **son icone apparait dans la zone de
notification**, a cote de l'horloge.

* **Clic gauche** sur l'icone : ouvre la fenetre principale (reglable dans les
  options : fenetre principale, options, IdeaList, ou rien).
* **Clic droit** : menu complet.

| Entree de menu | Role |
|----------------|------|
| Ouvrir ProcWatch | Affiche la fenetre principale |
| Ajouter un suivi... | Formulaire de creation d'une regle |
| IdeaList | Ouvre ou ferme la liste d'idees (present si IdeaList est activee) |
| Ouvrir un fichier... | Ouvre un fichier Markdown, JSON, texte ou NFO dans sa visionneuse |
| Surveillance active | Suspend ou reprend la surveillance globale |
| Notifications | Active ou coupe les bulles d'information |
| Options... | Page d'options par onglets (voir ci-dessous) |
| Recharger la configuration | Relit `config.json` apres une modification manuelle |
| Editer config.json... | Ouvre le fichier dans l'editeur par defaut |
| Ouvrir le journal... | Ouvre `ProcWatch.log` |
| A propos | Version et emplacements |
| Quitter | **Seul** moyen d'arreter l'application. Une bulle confirme l'arret ; l'icone disparait 3 secondes apres, une fois la bulle lue (tout le reste s'arrete aussitot) |

Les entrees qui correspondent a une action ProcWatch rappellent, a droite, le
raccourci clavier qui la declenche s'il y en a un (voir Raccourcis clavier).

### La fenetre principale

Elle liste les regles avec leur etat en temps reel et permet de les ajouter,
modifier, dupliquer, activer ou supprimer.

* La colonne **Active** porte une case a cocher : elle active ou desactive la
  regle immediatement, d'un clic (ou avec la barre d'espace sur la ligne
  selectionnee).
* Quand elle est affichee, elle possede **son bouton dans la barre des taches**.
* **Fermer** (bouton ou croix) ne fait que la masquer : la surveillance
  continue et l'icone reste dans la zone de notification.
* L'application ne s'arrete que par **Quitter** dans le menu de l'icone.

### Le formulaire de suivi

Trois criteres de detection, cumulatifs : **processus**, **titre de fenetre** et
**filtre d'arguments**. Chaque script dispose d'un bouton **Parcourir** et d'un
bouton **Tester** qui l'execute immediatement et affiche son compte rendu.

Le script d'initialisation dispose en plus d'un selecteur **Declencher**, qui
choisit la condition evaluee a l'echeance du delai : *si le processus est
absent* (defaut), *si le processus est en cours*, ou *a chaque demarrage*.

### La page d'options

Ouverte par le bouton **Options...** de la fenetre principale ou l'entree du
menu de l'icone (ou par le clic gauche, si on l'a choisi), c'est une fenetre
web (WebView2, voir section 5) organisee en onglets, eux-memes regroupes par
categories :

| Onglet | Reglages |
|--------|----------|
| General | Demarrage automatique ; clic gauche sur l'icone ; notifications des regles ; bulles de demarrage et de fermeture |
| Surveillance | Mode de detection et intervalle ; delai d'initialisation ; declenchement si le processus est deja la ; console des scripts masquee |
| Raccourcis | Activation globale ; raccourcis clavier (voir ci-dessous) |
| Visionneuses | Par categorie : commun (numeros de ligne, retour a la ligne, police, rechargement), Markdown, JSON, texte et NFO ; associations de fichiers |
| IdeaList | Activation ; fichiers de liste (un onglet par fichier, ordre, ajout par la boite de dialogue de Windows) ; fermeture a la perte du focus ; bulle sur modification exterieure |
| Avance | Niveau du journal (desactive par defaut) ; duree maximale d'un script ; emplacements (configuration, journal, cache) ; retrait des associations de fichiers ; version du moteur web |

Une pastille signale l'onglet qui contient des modifications ; **Enregistrer**
(ou Ctrl+S) n'envoie que les reglages modifies, **Annuler les modifications**
revient aux valeurs enregistrees. Fermer la fenetre avec des modifications en
cours demande confirmation. Si la configuration change ailleurs pendant ce
temps (fenetre principale, rechargement du fichier), les reglages non
touches suivent ; ceux en cours de saisie sont conserves. L'en-tete affiche
l'etat de la surveillance en direct.

**Demarrage automatique** - trois choix exclusifs :

| Choix | Realisation |
|-------|-------------|
| A l'ouverture de ma session | Cle `HKCU\...\Run`, aucune elevation |
| A l'ouverture de toutes les sessions | Cle `HKLM\...\Run` : ProcWatch demarre a l'ouverture de session de chaque compte. L'ecriture exige des droits d'administrateur : si necessaire, une invite UAC s'affiche et un assistant eleve ecrit la cle. La cle de session n'est retiree qu'une fois celle du poste ecrite : un refus de l'invite ne laisse pas ProcWatch sans demarrage automatique |
| Jamais | Aucune inscription |

La page signale une inscription qui ne lance pas l'executable courant (copie
deplacee) ou une double inscription (session et poste), et propose de
**Reinscrire**.

Un service Windows a ete ecarte deliberement : un service vit dans la session
0, sans acces au bureau, ce qui interdirait l'icone de notification et
l'execution des scripts dans la session de l'utilisateur. La cle Run de la
machine rend le meme service (demarrage pour tous) sans ces sacrifices.

**Mode de detection** - deux strategies :

* **Scrutation periodique** : la liste des processus est relue a intervalle
  fixe, reglable au curseur de 0,5 a 5 secondes. Comportement historique.
* **Evenements Windows** (recommande) : ProcWatch souscrit aupres du systeme
  (WMI pour les processus ; hooks WinEvent pour les fenetres, uniquement si une
  regle filtre sur un titre) et ne travaille qu'aux changements. Les criteres
  des regles sont pousses jusque dans la souscription : la requete WMI ne
  livre que les processus surveilles, et les evenements de fenetres ne
  reveillent ProcWatch que lorsqu'une fenetre se met a correspondre a un titre
  surveille ou cesse d'y correspondre. Le bruit ambiant du bureau (autres
  applications, titres qui defilent) ne coute rien : au repos, la consommation
  processeur est nulle. Un balayage complet de controle reste effectue toutes
  les 30 secondes pour rattraper un evenement manque.

Dans les deux modes, l'inventaire complet du demarrage, les scripts
d'initialisation et les criteres de detection (nom, titre de fenetre, filtre
d'arguments) sont strictement identiques : seul le declencheur des cycles de
verification change. Si la souscription echoue (service WMI arrete, par
exemple), le moteur reste en scrutation et le signale dans le journal.

### IdeaList

Une liste d'idees legere, ouverte depuis l'icone (entree de menu, ou clic
gauche si on le choisit dans les options) dans une fenetre volante posee
contre la barre des taches. Un nouveau clic sur l'icone, Echap ou la perte du
focus la referment ; l'epingle la garde ouverte.

* **Un onglet par fichier `.md`**, choisi dans Options > IdeaList (fichier
  existant ou a creer). Le fichier peut etre un document Markdown ordinaire :

  ```markdown
  # Projet                      <- nom de l'onglet (seul titre #, avant les idees)
  Texte libre, non affiche dans IdeaList.

  ## Serveur                    <- section
  - [ ] Securiser
      - [ ] tester              <- sous-idee (un niveau par retrait)
  - [ ] Basculer de domaine
        Prevoir un generateur   <- note : lignes en retrait sous l'idee
  ```

  - **Idee** : une ligne `- [ ] texte` ou `- [x] texte` (aussi `*` et `+`).
    Les idees de tete sont a la marge : un retrait de 4 espaces ou plus apres
    un titre ferait un bloc de code en Markdown.
  - **Sections** : les titres `#` a `######`. Une section de texte sans
    idee n'est pas affichee (un document ordinaire en a beaucoup) ; une
    section vide, ou seulement soulignee (`-----`), l'est. S'il n'y a qu'un
    titre `#` et qu'il precede les idees, il nomme l'onglet ; sinon l'onglet
    porte le nom du fichier.
  - **Note** : les lignes plus en retrait que l'idee, juste en dessous. Elle
    suit l'idee quand on la deplace ou la supprime.
  - Un titre ou une ligne de texte a la marge ferme la liste : l'idee
    suivante repart au premier niveau. Le contenu des blocs de code
    (```` ``` ````) n'est jamais lu comme des idees.
  - Le reste du fichier (texte libre, tableaux) est conserve tel quel : seules
    les lignes des idees et de leurs notes sont reecrites, et une ligne non
    modifiee l'est a l'identique (encodage, fins de ligne).
* **Manipulation** : cocher, cliquer sur le texte pour le modifier, croix
  rouge pour supprimer (Ctrl+Z annule), bouton **+** pour ajouter : la
  nouvelle idee prend le niveau et la section de la derniere idee visible et
  se place apres ses sous-idees (Entree enchaine une nouvelle idee). Pour
  intercaler une idee, survoler l'espace entre deux idees : une ligne
  **+ ———** apparait ; un clic ouvre la saisie a cet endroit, au niveau de
  l'idee du dessous (sous la derniere idee d'une section : a la fin de la
  section). Tab et Maj+Tab ajustent le niveau. **Creer une section** :
  dans la meme saisie, commencer par `#` puis un espace (`# Courses`) ; le
  titre prend le niveau des sections voisines (`##` a `######` imposent le
  leur) et les idees situees en dessous passent dans la nouvelle section.
  Entree ouvre aussitot la saisie de sa premiere idee. Une section creee
  depuis IdeaList reste affichee, meme vide, jusqu'a la sortie de
  ProcWatch ; sous le titre d'une section sans idee, la ligne **+ ———**
  ajoute la premiere. Une idee
  longue est coupee a deux lignes ; l'info-bulle donne le texte complet et la
  note. La poignee deplace une idee et ses sous-idees, d'une section a
  l'autre (au-dessus d'un en-tete : fin de la section precedente) ; glisser
  vers la droite ou la gauche change le niveau. Au clavier : Tab et Maj+Tab
  (niveau, en saisie), Alt+fleches (deplacer, y compris vers la section
  voisine ; changer de niveau), Espace (cocher), Suppr.
* **Sections pliables** : un clic sur l'en-tete replie ou deplie la section
  (ses sous-sections avec elle), Ctrl+clic agit sur toutes ; au clavier,
  fleche gauche ou droite sur l'en-tete. L'en-tete compte les idees restant a
  faire. Tout est deplie par defaut ; les sections repliees le restent d'une
  ouverture a l'autre, jusqu'a la sortie de ProcWatch. Une idee ajoutee ou
  deplacee dans une section repliee la deplie.
* **Panneau d'edition** : l'icone a droite d'une idee (toujours visible sur
  une idee qui a une note) ou Ctrl+E ouvre, dans la fenetre, le texte complet
  et la note, modifiables (Ctrl+Entree enregistre, Echap annule). Pendant
  l'edition, la fenetre ne se ferme pas en perdant le focus. Si le fichier
  change ailleurs pendant la saisie, un bandeau propose de recharger ou de
  garder sa version ; rien n'est ecrase sans le dire.
* **Partage entre postes** : il suffit de choisir un fichier place dans un
  dossier synchronise (Google Drive pour ordinateur, OneDrive, bibliotheques
  Teams). ProcWatch ne se connecte a aucun service. Chaque modification est
  ecrite aussitot ; si le fichier a change ailleurs entre-temps, elle est
  rejouee sur sa derniere version (l'idee est retrouvee par son texte et
  celui de ses parents). Tant que la fenetre est ouverte, les fichiers sont
  relus toutes les 2 secondes pour afficher les changements venus d'ailleurs.
  Une copie de conflit laissee par le client de synchronisation
  (`idees (1).md`...) est signalee.
* **Modifications exterieures** : IdeaList fermee, une bulle signale une liste
  modifiee hors d'IdeaList (autre poste, editeur, script) ; un clic sur la
  bulle ouvre IdeaList sur cette liste. Les ecritures d'IdeaList elle-meme ne
  sont jamais signalees. Cout : la taille et la date de chaque fichier
  relues toutes les 10 secondes, le contenu seulement si elles changent.
  Reglable dans Options > IdeaList.

### Raccourcis clavier

Des combinaisons de touches globales, actives quelle que soit la fenetre au
premier plan, definies dans Options > Raccourcis. Trois types d'action :

| Type | Effet |
|------|-------|
| Execution | Lance une commande, ecrite comme les scripts des regles (voir Forme des commandes). Aucune duree maximale : un raccourci lance le plus souvent un programme que l'on garde ouvert. Une commande qui echoue aussitot (programme introuvable) est signalee par une bulle |
| Saisie de texte | Ecrit un texte dans la fenetre au premier plan, une fois les touches du raccourci relachees. Variables : `{date}` (06/12/2026), `{heure}` (09:05), `{presse-papier}`. Deux methodes : **frappe simulee** (caractere par caractere, independante de la disposition du clavier, fonctionne partout) ou **collage** (plus rapide pour un long texte ; le contenu precedent du presse-papier est restaure, formats compris, et le texte ne passe ni dans l'historique Win+V ni dans la synchronisation) |
| Action ProcWatch | Ouvre ou ferme IdeaList ; ouvre les options ou la fenetre principale ; suspend ou reprend la surveillance (une bulle confirme l'etat) |

* **Saisie de la combinaison** : cliquer dans le champ Touches puis appuyer
  sur la combinaison. Elle s'affiche telle que tapee (`Ctrl+Win+AltGr+@`) ;
  ProcWatch l'inscrit telle que Windows la voit (`Ctrl+Alt+Win+0` sur un
  clavier AZERTY, AltGr valant Ctrl+Alt). Le verdict est immediat :
  combinaison libre, deja prise par une autre application ou reservee par
  Windows, deja attribuee a un autre raccourci. Pendant la saisie, les
  raccourcis existants sont suspendus, pour pouvoir etre retapes. Echap quitte
  le champ, Retour arriere l'efface.
* **Combinaisons refusees** : une touche seule ou avec Maj seulement (elle ne
  pourrait plus servir a ecrire), sauf touches de fonction et touches
  multimedia ; F12 seule (reservee au debogueur).
* **Win + chiffre** : l'Explorateur intercepte ces combinaisons (raccourcis de
  la barre des taches), meme quand Windows accepte de les enregistrer.
  ProcWatch les prend en charge par un crochet clavier, pose seulement si
  l'une d'elles est active. Une combinaison deja utilisee par la barre des
  taches (Win+1, Ctrl+Win+1...) est acceptee avec un avertissement : elle la
  remplace.
* **Erreurs** : une combinaison qu'une autre application a prise entre-temps
  est signalee sur la ligne du raccourci, et par une bulle au demarrage.
* **Limite** : Windows bloque la saisie simulee vers une fenetre lancee en
  administrateur (sauf si ProcWatch l'est aussi) ; une bulle le signale.

Sans raccourci actif, rien n'est charge.

### Visionneuses

Une fenetre par fichier, ouverte par **Ouvrir un fichier...** dans le menu de
l'icone, par la ligne de commande (`ProcWatch.exe "C:\...\README.md"`) ou
par un double-clic une fois ProcWatch associe au type de fichier. Si
ProcWatch tourne deja, le fichier lui est transmis : il s'ouvre dans
l'instance en cours, sans second processus.

| Type | Extensions | Ce que fait la fenetre |
|------|------------|------------------------|
| Markdown | `.md`, `.markdown` | Lecture mise en forme avec sommaire ; **◫ Editer** : texte, vue divisee (l'apercu suit le texte) ou apercu, barre de mise en forme (gras, italique, titre, listes, code, lien, tableau) ; en edition, les cases des listes de taches se cochent dans l'apercu |
| JSON | `.json` | **Lisible** (indente, replis par noeud) ou **Brut** (modifiable) ; verification a chaque frappe : l'erreur est expliquee avec sa ligne et sa colonne (« virgule attendue apres la valeur de « name » (ligne 14) ») et la correction proposee s'applique d'un clic ; Formater, Compacter, Trier les cles ; arborescence filtrable avec le chemin de chaque valeur (`$.watchers[0].start_script`) ; statistiques |
| Texte | `.txt`, `.log` | Encodage detecte (BOM, UTF-8, sinon Windows-1252) et changeable ; edition a la demande |
| NFO | `.nfo`, `.diz` | CP437 (dessins de l'epoque DOS), fond sombre, blocs jointifs, zoom, copie en Unicode ; lecture seule |

Communs a toutes : numeros de ligne, recherche (Ctrl+F, F3, Maj+F3, respect
de la casse), aller a la ligne (Ctrl+G), retour a la ligne, zoom
(Ctrl+molette, Ctrl+plus, Ctrl+moins, Ctrl+0), barre d'etat (ligne, colonne,
encodage, fins de ligne, taille), enregistrement Ctrl+S.

* **Enregistrement** : atomique, dans l'encodage, la BOM et les fins de ligne
  d'origine ; aucun `.bak` laisse a cote. Un caractere que l'encodage ne sait
  pas representer est signale avec sa position, et un bouton enregistre en
  UTF-8. Fermer une fenetre modifiee demande confirmation ; la barre de titre
  porte « ● ».
* **Fichier modifie ailleurs** : avec l'interrupteur **Suivre le fichier**
  de la barre d'outils (propre a chaque fenetre ; sa valeur de depart vient
  d'Options > Visionneuses), le fichier est relu des qu'il change, sauf
  modification en cours dans la fenetre. Sinon, un bandeau signale le
  changement et propose de recharger ou de garder sa version. Les fichiers ne
  sont surveilles que tant qu'une visionneuse est ouverte.
* **Position et taille** : une visionneuse s'ouvre ou la derniere a ete
  fermee, a la meme taille, agrandie si elle l'etait. Un ecran debranche
  depuis ramene au placement par defaut ; une visionneuse qui tomberait
  exactement sur une autre est decalee de 30 pixels.
* **Securite** : le HTML d'un document Markdown n'est jamais execute ; les
  images distantes ne sont pas chargees (aucune requete reseau) ; seules les
  images locales voisines du document s'affichent. Un lien vers un autre
  `.md`, `.json`, `.txt` ou `.nfo` s'ouvre dans ProcWatch, un lien web dans le
  navigateur ; tout autre lien est ignore (il pourrait lancer un programme).
* **Gros fichiers** : seules les lignes visibles sont construites. Au-dela de
  4 Mo, la fenetre passe en lecture seule (selection limitee a l'ecran) ;
  au-dela de 50 Mo, l'ouverture est refusee.
* **Associations** : dans Options > Visionneuses, **Definir par defaut...**
  inscrit ProcWatch dans « Ouvrir avec » (HKCU, sans elevation). Windows
  protege le choix de l'application par defaut : la page des parametres
  s'ouvre pour le confirmer, sauf pour un type de fichier que l'utilisateur
  n'a encore associe a rien. Retrait : Options > Avance, ou
  `ProcWatch.exe -unregister-files`.
* **Icones par type** : chaque type a son icone, dans l'explorateur comme
  dans la barre de titre et la barre des taches de sa visionneuse : page a
  coin plie et badge de couleur (Markdown indigo au logo M↓, JSON ambre aux
  accolades, texte turquoise aux lignes, NFO page sombre aux blocs neon). Un
  type inscrit avant ces icones recoit la sienne au demarrage suivant de
  ProcWatch, s'il a ete inscrit par le meme executable.

### La fenetre de recherche de processus

Ouverte par **Rechercher un processus...**, elle sert a mettre au point les
criteres avant de les enregistrer :

* **arborescence depliable** des processus actifs, parents et enfants ;
* **details** du processus selectionne : PID, parent, nombre d'enfants, ligne
  de commande complete, liste de ses fenetres ;
* les trois champs en haut **filtrent l'arborescence en temps reel** et
  affichent le nombre de processus correspondants : c'est le moyen de verifier
  qu'un critere isole bien la cible voulue, et rien d'autre ;
* **Reporter la selection** remplit les champs depuis le processus choisi ;
* **Appliquer** transfere les trois criteres dans le formulaire de suivi.

Les champs appliquent exactement les memes regles que le moteur de
surveillance : ce qui est teste ici est litteralement ce que la surveillance
fera. La resolution des lignes de commande est paresseuse - seuls les processus
deja retenus sur le nom et le titre sont ouverts.

### Emplacement des fichiers

Mode portable : `config.json` et `ProcWatch.log` sont lus et ecrits **a cote de
l'executable**. L'ensemble (exe + config + scripts) peut donc etre deplace ou
copie sur une cle USB. Le journal est desactive par defaut : `ProcWatch.log`
n'est cree qu'une fois un niveau choisi (Options > Avance, ou `-loglevel`).
`etat_fenetres.json`, a cote de la configuration, retient la position et la
taille des visionneuses ; le supprimer revient au placement par defaut.

Un autre emplacement peut etre impose :

```bat
ProcWatch.exe -config "D:\config\procwatch.json"
```

ou via la variable d'environnement `PROCWATCH_CONFIG`.

Autres options : `-loglevel debug`, `-allow-multiple`, `-console`, `-version`,
`-webdebug` (diagnostic des fenetres web, voir section 5), `-unregister-files`
(retire ProcWatch des associations de fichiers). Un fichier passe en argument
s'ouvre dans sa visionneuse.

---

## 3. Configuration

```json
{
  "poll_interval_seconds": 2,
  "detection_mode": "polling",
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
      "window_title": "",
      "cmd_filter": "-bigpicture",
      "init_script": "",
      "init_condition": "absent",
      "start_script": "C:\\Tools\\DisplaySwitch\\tv_on.bat",
      "stop_script": "C:\\Tools\\DisplaySwitch\\tv_off.bat",
      "enabled": true
    }
  ]
}
```

Le fichier est lu en **UTF-8, avec ou sans BOM** : l'editeur peut ajouter cette
marque sans consequence. Un fichier enregistre en UTF-16 est en revanche refuse,
avec un message qui le dit.

### Options globales

| Cle | Defaut | Role |
|-----|--------|------|
| `poll_interval_seconds` | `2` | Periode de scrutation (0.5 a 3600, fractions acceptees) |
| `detection_mode` | `"polling"` | `polling` (scrutation) ou `events` (notifications du systeme) |
| `notifications_enabled` | `true` | Bulles Windows sur declenchement |
| `notify_lifecycle` | `true` | Bulle au demarrage de ProcWatch et quand on le quitte |
| `monitoring_enabled` | `true` | Etat de l'interrupteur global |
| `init_delay_seconds` | `10` | Delai de grace du script d'initialisation |
| `fire_on_initial_state` | `false` | Declenche `start_script` si le processus est deja la au demarrage |
| `hide_script_windows` | `true` | Masque la console des scripts `.bat` / `.ps1` |
| `script_timeout_seconds` | `0` | Duree maximale d'un script (0 = illimitee) |
| `log_level` | `"off"` | `off` (aucun journal : aucun fichier n'est cree), `debug`, `info`, `warn` ou `error` |
| `idealist.enabled` | `false` | Active IdeaList |
| `idealist.files` | `[]` | Fichiers de liste, dans l'ordre des onglets |
| `idealist.close_on_blur` | `true` | Ferme IdeaList quand elle perd le focus |
| `idealist.notify_external` | `true` | Bulle quand une liste est modifiee hors d'IdeaList (IdeaList fermee) |
| `tray_left_click` | `"main_window"` | Clic gauche sur l'icone : `main_window`, `options`, `idealist` ou `none` |
| `hotkeys.enabled` | `true` | Active les raccourcis clavier (sans raccourci, rien n'est charge) |
| `hotkeys.items` | `[]` | Raccourcis : voir ci-dessous |
| `viewers.line_numbers` | `true` | Numeros de ligne des visionneuses |
| `viewers.word_wrap` | `false` | Retour a la ligne automatique |
| `viewers.font`, `viewers.font_size` | `"Cascadia Mono"`, `13` | Police du texte et du code (8 a 32) |
| `viewers.reload_on_change` | `true` | Valeur de depart de l'interrupteur Suivre le fichier : recharge un fichier modifie ailleurs, sauf modifications en cours |
| `viewers.markdown.open_mode` | `"read"` | `read` (lecture), `split` (vue divisee) ou `source` (texte seul) |
| `viewers.markdown.sync_scroll` | `true` | L'apercu suit le texte en vue divisee |
| `viewers.json.open_mode` | `"pretty"` | `pretty` (lisible) ou `raw` (brut) |
| `viewers.json.side_panel` | `"tree"` | `tree`, `stats` ou `none` |
| `viewers.json.indent` | `2` | 2 ou 4 espaces, 0 pour une tabulation |
| `viewers.text.txt_encoding` | `"auto"` | `auto`, `utf-8` ou `windows-1252` |
| `viewers.text.nfo_encoding` | `"cp437"` | `cp437`, `auto` ou `utf-8` |
| `viewers.text.nfo_dark` | `true` | Fond sombre pour les .nfo |

### Options d'un raccourci clavier

| Cle | Role |
|-----|------|
| `id` | Identifiant unique (`hk-001`), genere automatiquement |
| `keys` | Combinaison telle que Windows la voit : `Ctrl`, `Alt`, `Shift`, `Win` puis la touche (`A`, `0`, `F5`, `Space`, `Num7`, `Oem4`...), par exemple `Ctrl+Alt+Win+0` |
| `label` | Optionnel. Combinaison telle que tapee, pour l'affichage (`Ctrl+Win+AltGr+@`) |
| `kind` | `run` (execution), `type` (saisie de texte) ou `action` (action ProcWatch) |
| `command` | Commande lancee (`run`) |
| `text` | Texte saisi (`type`), variables `{date}`, `{heure}`, `{presse-papier}` |
| `method` | `keystrokes` (frappe simulee, defaut) ou `paste` (collage) |
| `action` | `idealist`, `options`, `main_window` ou `toggle_monitoring` |
| `enabled` | Absent, le raccourci est considere actif |

### Options d'une regle

| Cle | Role |
|-----|------|
| `id` | Identifiant unique, genere automatiquement |
| `name` | Libelle affiche |
| `process_name` | `steam.exe`, `steam`, ou un chemin complet : seul le nom de fichier compte, sans distinction de casse |
| `window_title` | Optionnel. Texte contenu dans le titre d'une des fenetres du processus. Prefixe `re:` pour une expression reguliere |
| `cmd_filter` | Optionnel. Texte contenu dans la ligne de commande. Prefixe `re:` pour une expression reguliere |
| `init_script` | Voir ci-dessous |
| `init_condition` | Optionnel. `absent` (defaut), `running` ou `always` : condition evaluee a l'echeance du delai d'initialisation |
| `start_script` | Execute a l'apparition du processus |
| `stop_script` | Execute a sa disparition |
| `init_delay_seconds` | Optionnel. Surcharge le delai global pour cette regle |
| `enabled` | Absent, la regle est consideree active |

### Les criteres de detection

Les trois criteres sont **cumulatifs** : un processus doit satisfaire tous ceux
qui sont renseignes.

* `process_name` seul suffit dans la majorite des cas.
* `window_title` distingue deux usages d'un meme programme : un document
  precis ouvert dans le bloc-notes, une page particuliere dans un navigateur.
  Seules les fenetres **visibles et titrees** sont examinees ; une fenetre
  reduite reste visible au sens de Windows et continue donc de correspondre.
* `cmd_filter` distingue selon les arguments de lancement (`-bigpicture`).

Ces criteres coutent des ressources differentes, ce dont le moteur tient
compte : le nom est gratuit, les fenetres sont enumerees une seule fois par
cycle et uniquement si une regle en a besoin, la ligne de commande n'est lue
que pour les processus dont le nom correspond deja, puis mise en cache.

### Le script d'initialisation

`init_script` repond au cas « au demarrage de la machine, fais quelque chose
selon l'etat de l'application ».

* La fenetre d'initialisation est armee **au demarrage de ProcWatch**, et
  uniquement a ce moment-la.
* A l'echeance du delai (`init_delay_seconds`, 10 s par defaut), la condition
  `init_condition` est evaluee **une seule fois**, puis la fenetre se ferme
  definitivement :

| `init_condition` | Le script part... |
|------------------|-------------------|
| `absent` (defaut) | seulement si le processus est toujours absent. Son apparition pendant le delai annule l'init : c'est `start_script` qui joue son role normal |
| `running` | seulement si le processus est present a l'echeance |
| `always` | dans tous les cas, presence ou non |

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

Un script qui laisse derriere lui un **programme resident**
(`start "" /B MonOutil.exe`) est considere termine des que le script lui-meme
rend la main : ProcWatch n'attend pas la fermeture du programme lance, ni pour
le journal, ni pour le bouton **Tester**, qui le signale dans son compte rendu.

---

## 4. Architecture du code

```
src/
  go.mod                        module "procwatch"
  app.manifest                  Common Controls 6 + DPI (integre par rsrc)
  assets/                       icone embarquee (go:embed), sources .ico (application, types de fichiers)
  cmd/procwatch/                point d'entree : cablage des modules uniquement
  internal/
    appinfo/                    nom, version, noms de fichiers
    config/                     modele de donnees, lecture/ecriture atomique
    proc/                       inventaire des processus + regles de correspondance
    engine/                     boucle de surveillance et machine a etats
    procevents/                 evenements systeme (WMI, hooks WinEvent)
    executor/                   analyse et execution des commandes
    hotkeys/                    raccourcis clavier : combinaisons, saisie simulee, presse-papier
    textview/                   encodages et fins de ligne des visionneuses
    jsonview/                   analyse JSON (erreurs expliquees), vue lisible, arborescence, statistiques
    mdview/                     rendu Markdown (goldmark), sans HTML brut
    viewer/                     fichier ouvert dans une visionneuse et requetes de sa page
    fileassoc/                  inscription dans « Ouvrir avec » (HKCU)
    logging/                    journal avec rotation
    autostart/                  cles de registre Run (session et machine)
    platform/                   instance unique, ShellExecute, elevation UAC
    ui/                         systray, menus et fenetres (walk)
    webui/                      fenetres HTML (WebView2) : hote, pont de messages, pages embarquees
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

Les paquets `config`, `proc` (correspondance), `engine`, `executor`
(analyse des commandes), `options`, `idealist`, `hotkeys` (combinaisons,
validation, variables), `textview`, `jsonview`, `mdview` et `viewer` se
compilent et se testent sur tout systeme ; `ui`, `platform`, `autostart`,
l'inventaire des processus, l'enregistrement des raccourcis et les
associations de fichiers sont sous `//go:build windows`.

Regeneration des icones apres modification du visuel (application et types
de fichiers ; `-Apercu <dossier>` produit en plus une planche PNG de toutes
les tailles) :

```bat
powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
_compilation.bat
```

`_compilation.bat` regenere `rsrc.syso` des qu'une icone est plus recente
que lui. Les icones y sont compilees dans un ordre fixe : application (rang
0), Markdown, JSON, texte, NFO (rangs 1 a 4, `assets/assets.go`).

### Fenetres web

La page d'options, IdeaList et les visionneuses (Markdown, JSON, texte, NFO)
sont des pages HTML affichees par WebView2, le moteur web integre a Windows
(paquet `webui`). Plan et etat d'avancement :
`plan_nouvelles_fonctionnalites.md`.
L'option `-webdebug` ajoute au menu de l'icone une fenetre de diagnostic et
active les outils de developpement. Sans le runtime WebView2 (integre a
Windows 11, generalement deja present sur Windows 10), la page d'options
indique ou le telecharger ; la surveillance n'en depend pas.

* Le moteur n'est charge qu'a l'ouverture d'une fenetre et libere a la
  fermeture de la derniere : au repos, aucun de ses processus ne tourne.
* Son cache vit dans `%LOCALAPPDATA%\ProcWatch\WebView2`, jamais a cote de
  l'executable.
* Les pages sont embarquees dans l'executable ; le moteur est prive de
  resolution de noms et de proxy, SmartScreen est desactive, les vues sont
  en mode InPrivate (rien de persistant).
* Limite connue : tant qu'une fenetre web est ouverte, le moteur WebView2
  contacte encore `substrate.office.com` (Microsoft 365) par un composant
  natif qu'aucune option ne coupe.

Mesures de la phase 0 (Windows 11, runtime 158, `tools\mesure_webview2.ps1`,
40 cycles), a refaire sur la version actuelle (voir Microsoft Defender
ci-dessous) ; la mesure de la phase 5, interrompue au 6e cycle, donne une
ouverture de 270 a 300 ms et 3,6 a 4,1 Mo de tas Go apres fermeture,
conformes a celles-ci :

| Mesure | Valeur |
|--------|--------|
| Executable | 7,57 Mo en phase 0 ; 9,25 Mo depuis les visionneuses (goldmark, x/text) |
| Memoire privee au repos, avant toute fenetre web | ~15,9 Mo (inchangee) |
| Apres la premiere fenetre fermee | ~18,3 Mo |
| Plafond apres de nombreuses ouvertures | ~23 Mo (dont ~4 Mo gardes en reserve par le runtime Go) |
| Fenetre ouverte : processus du moteur | 6 processus, ~178 Mo prives |
| Apres fermeture | 0 processus du moteur |
| Ouverture d'une fenetre | ~275 ms |
| Aller-retour page - Go | ~0,16 ms |

### Microsoft Defender

Defender a classe un binaire de ProcWatch, non signe et lance depuis le
dossier temporaire par l'outil de mesure, comme `Trojan:Win32/Bearfoos.A!ml` :
une detection par apprentissage automatique (suffixe `!ml`), faite en ligne
au lancement. ProcWatch cumule ce que ces modeles surveillent : crochet
clavier et frappes simulees (raccourcis), presse-papier, demarrage
automatique. Le meme binaire analyse sans etre lance ne declenche rien.

* Defender met alors l'executable en quarantaine **et retire l'entree de
  demarrage automatique** qui le lance (`HKCU\...\Run\ProcWatch`).
* Remedes : signaler le faux positif a Microsoft (page d'envoi de fichiers de
  Microsoft Security Intelligence) ; autoriser le fichier dans Securite
  Windows (Historique de protection) ; a terme, signer l'executable. Une fois
  l'executable retabli, reinscrire le demarrage automatique dans les
  options.
* `_compilation.bat` remplace `build\ProcWatch.exe` : si c'est l'executable
  de travail (cle Run), une nouvelle compilation detectee le fait perdre.

### Pistes d'evolution deja preparees

* **Service Windows** : le moteur ne depend pas de l'interface (`Notifier` est
  une interface, `SetNotifier` accepte `nil`).
* **Autres declencheurs** (fenetre active, session verrouillee, horaire) :
  ajouter un producteur d'evenements a cote de `proc.Prober`.
* **Nouveaux types d'action** : `executor.Kind` centralise les modes de
  lancement.
* **Deploiement en entreprise** : `PROCWATCH_CONFIG` permet de pointer une
  configuration commune en lecture seule.
