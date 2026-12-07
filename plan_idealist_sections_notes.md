# Plan - IdeaList : sections, notes, editeur ; visionneuses : suivi du fichier, taille et position

Etabli le 2026-12-07, a partir du fichier `TODO.md` d'un autre projet que
l'utilisateur veut gerer dans IdeaList tel qu'il l'ecrit : titres `#` / `##`,
idees `- [ ]`, paragraphes en retrait sous les idees, texte libre entre les
listes.

## Etat d'avancement

**Lots 1 a 7 faits le 2026-12-07, non commites.** Verifie :

- `go vet ./...` et `go test ./...` passent ; nouveaux tests dans
  `idealist/sections_test.go` (sections, titre, coupure de la hierarchie,
  notes, blocs de code, emplacements, conflit de note, rejeu par section) et
  `webui/placement_test.go`.
- Sur une copie du `TODO.md` d'origine : onglet "ReZideal", 6 sections,
  47 idees, notes sous 9 idees, aller-retour identique a l'octet.
- Page IdeaList dans le navigateur integre, a 400 x 640, avec un faux pont
  relaye a de vrais `idealist.File` (programme d'essai retire ensuite) :
  sections, texte coupe et info-bulles, panneau (enregistrement de la note
  avec son retrait d'origine, conflit refuse puis ecrasement volontaire,
  suivi d'une modification exterieure), "+" apres la derniere idee visible
  avec saisie en chaine, Alt+Haut / Alt+Bas entre sections, annulation d'une
  suppression en fin de section, glisser-deposer a la souris en fin et en
  debut de section. Aucune erreur dans la console.
- Visionneuse texte dans le navigateur integre, relayee a une vraie
  `viewer.Session` : interrupteur, bandeau quand il est coupe, rechargement
  immediat a l'activation.

- Vrai ProcWatch (2026-12-07, avec l'accord de l'utilisateur) : binaire
  d'essai dans `build\essai\` (ni `build\ProcWatch.exe`, ni `%TEMP%`),
  instance `-allow-multiple` avec sa propre configuration, dossier retire
  ensuite. Un seul ecran (5120 x 1440 a 150 %).
  - Visionneuses : centrees sans etat ; deplacee et redimensionnee puis
    fermee, placement retenu ; deux fichiers, le second decale de 45 px ;
    agrandie puis fermee, rouverte agrandie avec sa position normale ;
    placement hors de l'ecran, retour au centrage ; debordement, ramenee
    dans la zone de travail.
  - IdeaList ouverte par raccourci : sections et textes coupes conformes ;
    panneau ouvert par l'icone d'edition ; clic dans une autre fenetre
    pendant l'edition, la fenetre reste ; Echap ferme le panneau et rend le
    focus a l'idee ; clic ailleurs ensuite, la fenetre se ferme. Fichier
    inchange.

Non verifie faute de materiel : deux ecrans, deux echelles differentes.

Ajout du 2026-12-07 : sections pliables, depliees par defaut (demande de
l'utilisateur). Clic sur l'en-tete, Ctrl+clic pour toutes, fleches gauche
et droite sur l'en-tete ; compte des idees restant a faire ; etat garde
par ProcWatch le temps de la session. Essaye au navigateur integre (faux
pont relaye a de vrais fichiers) : repli, Ctrl+clic, etat conserve a la
reouverture, "+" et Alt+Bas vers une section repliee (depliee), fleches qui
sautent les idees cachees.

Ajout du 2026-12-07 : ligne d'insertion "+ ----" entre deux idees (demande
de l'utilisateur), au survol ; devant l'idee du dessous, a son niveau, ou a
la fin d'une section sous sa derniere idee. Essaye au navigateur integre :
rendu au survol, insertion d'une sous-idee entre deux soeurs, saisie en
chaine, fin de section avec Tab (sous-idee), ecriture au bon endroit.

Ajout du 2026-12-07 : creation de section par `#` en tete de la saisie
d'une nouvelle idee (choix de l'utilisateur, plutot qu'un bouton sur la
ligne d'insertion). Sections vides desormais affichees (avant : toute
section sans idee etait cachee, si bien qu'un titre ajoute a la main
n'apparaissait pas). Tests : `TestEmptySectionsShown`, `TestInsertSection`,
`TestStartOfSection`. Essaye au navigateur integre : section entre deux
idees (coupe la section), en fin de derniere section avec texte libre
apres (affichee, premiere idee sous le titre), `#hashtag` reste une idee.
Observe sans lien avec ce lot : ouverte par un raccourci simule, la fenetre
volante ne prend pas le premier plan (elle le prend au premier clic) ; a
confirmer avec une vraie frappe.

Suite de la phase 2 de `plan_nouvelles_fonctionnalites.md` (section 4.2),
dont les principes restent : lecture et ecriture sans perte, operations
rejouees sur la version fraiche du fichier, relecture toutes les 2 s tant que
la fenetre est affichee.

## 1. Decisions prises

- **Pas de normalisation des retraits.** IdeaList ne reecrit pas
  l'indentation d'un fichier. Le comportement actuel est conserve : seules
  les lignes touchees par une operation, et celles dont le niveau a ete borne
  (`normalize`), sont reecrites.
- **Pas de marge ignoree.** Les idees de tete sont a la marge. Une liste en
  retrait de 4 espaces ou plus apres un titre est un bloc de code en Markdown
  (verifie avec goldmark : 0 case rendue), elle cesserait d'etre une liste
  ailleurs qu'IdeaList.
- **Titres soulignes ignores** (`Titre` puis `-----`) : le fichier d'origine
  met des lignes `-----` sous ses titres `#` par decoration. Seuls les titres
  `#` a `######` comptent.
- **Texte libre jamais affiche** dans IdeaList : il est destine a qui lit le
  fichier. La visionneuse Markdown montre le document complet.
- **Alt+Haut / Alt+Bas passent d'une section a l'autre** (valide le
  2026-12-07).
- **Interrupteur "Suivre le fichier" propre a chaque visionneuse** : le
  reglage global des options reste la valeur de depart (valide le
  2026-12-07).
- **Un seul placement memorise pour toutes les visionneuses**, quel que soit
  leur type (valide le 2026-12-07).

## 2. Format du fichier

```markdown
# ReZideal                          <- titre de l'onglet (un seul #, avant les idees)
Texte libre, non affiche.

## PROJET :                         <- section
- [ ] SECURISATION MATRIX :
    - [ ] tester sans exposer le serveur
- [ ] basculer de cloud vers matrix
      Prevoir un systeme de generation   <- note de l'idee
      Doit permettre de creer une instance

Texte libre a la marge : ferme la liste.
```

Regles de lecture (`internal/idealist`) :

1. **Idee** : `- [ ]` / `- [x]` (aussi `*` et `+`), comme aujourd'hui.
2. **Section** : ligne `#` a `######` hors bloc de code. Une section est
   affichee si elle contient des idees, ou si l'une de ses sous-sections en
   contient. Les idees placees avant le premier titre forment une section
   sans en-tete.
3. **Titre de l'onglet** : s'il n'y a qu'un seul titre de niveau 1 et qu'il
   precede la premiere idee, il nomme l'onglet et n'est pas une section
   (comportement actuel). Sinon, tous les titres sont des sections et
   l'onglet porte le nom du fichier.
4. **Hierarchie coupee** par un titre ou par une ligne de texte a la marge :
   l'idee suivante est au niveau 0. Sinon une sous-liste chevaucherait un
   titre ; supprimer ou deplacer le parent emporterait une idee d'une autre
   section et laisserait le titre en place.
5. **Note** : lignes qui suivent une idee, plus en retrait qu'elle, jusqu'a
   la prochaine idee, le prochain titre ou la premiere ligne non vide moins
   ou aussi en retrait. Les lignes vides internes en font partie, celles de
   la fin non (elles restent des separateurs). Un tiret sans case (`- texte`)
   fait partie de la note. La note est rendue a la page sans son retrait
   commun ; les retraits internes sont conserves.
6. **Blocs de code** (```` ``` ```` ou `~~~`) : leur contenu n'est ni idee
   ni titre. Corrige au passage un defaut actuel (un README qui montre des
   exemples `- [ ]` donnait de fausses idees).

Sur le `TODO.md` d'origine : onglet "ReZideal", 6 sections, 47 idees, notes
sous 9 idees (1 a 5 lignes) ; la partie "Partie pour CLAUDE", sans puces, reste du texte
libre de la section "Gateway / Backend".

## 3. Modele et operations (`internal/idealist`, portable, teste)

- `Item` : ajout de `Section int` (rang de la section) et `Note string` ; le
  document garde pour chaque idee les lignes de sa note.
- `Document.Sections` : titre, niveau de titre, ligne.
- `Ref` : ajout du titre de la section, pour distinguer deux idees de meme
  texte dans deux sections lors d'un rejeu.
- Ancrage "fin de section" : `Op.Avant` absent + `Op.Section` designe la
  section (titre + rang). Necessaire pour poser une idee a la fin d'une
  section : "devant la premiere idee de la section suivante" tomberait sous
  le titre suivant.
- Operations :
  - `texte` accepte une note facultative (`Note *string`) et la note
    attendue (`NoteAvant`) : si la note du fichier differe de celle que la
    page a affichee, refus "note modifiee ailleurs" au lieu d'ecraser.
  - `supprimer` retire les lignes de note ; `Result.Removed` porte les notes
    et la section, pour que l'annulation restaure tout au bon endroit, meme
    si l'idee etait la derniere de sa section.
  - `deplacer` emporte les notes ; leur retrait est decale d'autant que celui
    de l'idee, pour qu'elles restent dessous.
  - `inserer` accepte des notes (annulation d'une suppression).
- Ecriture d'une note : sous l'idee, au retrait existant de la note, sinon au
  retrait de l'idee + 6 espaces (aligne apres `- [ ] `). Note videe : lignes
  retirees.
- Tests : sections, titre de l'onglet, coupure de la hierarchie, notes
  (lecture, retrait commun, lignes vides), blocs de code, chaque operation
  avec notes, annulation en fin de section, refus `NoteAvant`, rejeu avec
  deux idees homonymes dans deux sections. Test de reference conserve :
  lecture puis ecriture = fichier d'origine, octet pour octet.

## 4. Pont (`ui/idealist_web.go`)

- `ideaItem` : `note`, `section`. `ideaTab` : `sections` (titre, niveau).
- Methode `idealist.edition` (bool) : panneau d'edition ouvert ou ferme.
  Ouvert, la fenetre ne se ferme plus a la perte du focus (comme epinglee),
  sinon un clic ailleurs perdrait la saisie. Etat precedent retabli a la
  fermeture du panneau.

## 5. Page (`assets/idealist.*`)

**Liste** :
- En-tetes de section entre les idees ; taille selon le niveau du titre.
- Texte limite a 2 lignes puis "..." (`-webkit-line-clamp: 2`). Info-bulle
  (`title`) : texte complet puis la note, posee seulement si le texte est
  coupe ou s'il y a une note. Mesure de la coupure en une passe (toutes les
  lectures de mise en page avant les ecritures).
- Icone editeur par idee : au survol et au focus, comme la croix ; toujours
  visible (couleur d'accent) sur une idee qui a une note.
- Modification rapide (clic sur le texte) : zone de saisie qui grandit avec
  le texte au lieu du champ d'une ligne ; Entree valide, le texte reste sur
  une ligne dans le fichier.

**Panneau d'edition** (icone, ou Ctrl+E sur une idee) :
- Dans la fenetre, par-dessus la liste. Une fenetre a part fermerait la
  fenetre volante.
- Deux champs : texte complet (sauts de ligne remplaces par des espaces a
  l'enregistrement) et note (plusieurs lignes). Enregistrer (Ctrl+Entree),
  Annuler (Echap) ; confirmation dans la page si modifie (`confirm` est
  coupe dans WebView2).
- Fichier modifie ailleurs pendant l'edition : sans saisie en cours, le
  panneau suit le fichier ; avec saisie, bandeau "L'idee a ete modifiee
  ailleurs" avec "Recharger" ou "Garder ma version". Idee disparue : bandeau,
  la saisie reste copiable.

**Bouton "+"** :
- Niveau et section de la derniere idee entierement visible ; insertion
  apres ses sous-idees (sinon elles deviendraient celles de la nouvelle), au
  besoin par l'ancrage "fin de section". La liste defile jusqu'a la saisie.
- Liste entierement visible : ajout en fin, comme aujourd'hui.

**Glisser-deposer et clavier** :
- Au-dessus d'un en-tete : fin de la section precedente ; en dessous : debut
  de la section. Niveau borne par l'idee precedente de la meme section,
  0 pour la premiere idee d'une section.
- Alt+Haut / Alt+Bas sur la premiere / derniere idee d'une section : passe a
  la fin de la section precedente / au debut de la suivante, au niveau 0.

**Essais** : navigateur integre avec un faux pont qui relaie a une vraie
`idealist.Document` (programme d'essai temporaire sous `cmd/`, retire
ensuite), puis capture de la vraie fenetre sur une copie du `TODO.md`.

## 6. Visionneuses : suivre le fichier ouvert

Existant : surveillance toutes les 2 s tant qu'une visionneuse est ouverte
(`ui/viewer_web.go`), reglage global "Recharger quand le fichier change"
(Options -> Visionneuses), rechargement qui garde la position de lecture,
bandeau "Le fichier a ete modifie sur le disque" avec "Recharger" et
"Garder ma version" quand le reglage est coupe ou qu'une modification est en
cours.

A ajouter :
- Interrupteur "Suivre le fichier" dans la barre d'outils de chaque
  visionneuse, initialise par le reglage global, propre a la fenetre (le
  reglage global reste la valeur par defaut).
- Active alors qu'un bandeau "modifie" est affiche et sans modification en
  cours : rechargement immediat et bandeau retire.
- Coupe : le bandeau actuel. Active avec une modification en cours :
  bandeau actuel aussi (jamais de perte silencieuse).

## 7. Visionneuses : taille et position memorisees

Existant : chaque visionneuse s'ouvre a 1180 x 780 (unites logiques),
centree sur l'ecran du pointeur (`webui.Window.placeOnCursorMonitor`). Rien
n'est retenu.

A ajouter :
- **Memoriser** a la fermeture d'une visionneuse (et a la sortie de
  ProcWatch si des visionneuses sont ouvertes) : position, taille, etat
  agrandi, par `GetWindowPlacement`. La derniere fermee l'emporte. Jamais
  l'etat reduit.
- **Restaurer** a l'ouverture suivante par `SetWindowPlacement`, avant
  l'affichage (pas de saut visible). Fenetre agrandie : rouverte agrandie,
  sur le meme ecran.
- **Ecran disparu ou definition changee** : si le rectangle retenu n'est
  visible sur aucun ecran actuel (`MonitorFromRect`, sans repli), retour au
  placement actuel (centree sur l'ecran du pointeur). S'il deborde de la
  zone de travail, ramene dedans.
- **Plusieurs visionneuses ouvertes** : la nouvelle est decalee de 30 px
  (a l'echelle de l'ecran) en bas a droite d'une visionneuse deja a cette
  place, pour ne pas les empiler exactement.
- **Stockage** : petit fichier d'etat a cote de la configuration
  (`etat_fenetres.json`, ecriture atomique), pas dans `config.json`. Ecrire
  la configuration a chaque fermeture declencherait toute la chaine
  `OnChange` (moteur, page d'options) pour un etat qui n'est pas un reglage.
  Fichier illisible ou absent : placement actuel, sans erreur.
- **Dans `webui`** (generique) : `WindowSpec.Placement` (placement initial,
  facultatif) et un rappel a la fermeture qui rend le placement final. La
  page d'options pourrait en profiter plus tard, hors plan.
- Essais : ouvrir, deplacer, redimensionner, fermer, rouvrir ; agrandie ;
  ecran secondaire debranche (repli) ; deux visionneuses (decalage) ; ecrans
  a echelles differentes (100 % et 150 %).

## 8. Lots

1. `idealist` : sections, notes, blocs de code, coupure de la hierarchie,
   operations et tests. Aucun changement visible.
2. Pont et liste : en-tetes, 2 lignes, info-bulle, icone editeur.
3. Panneau d'edition, suspension de la fermeture a la perte du focus,
   conflits.
4. Bouton "+" selon la partie visible ; glisser-deposer et clavier entre
   sections.
5. Visionneuses : interrupteur "Suivre le fichier".
6. Visionneuses : taille et position memorisees (`webui`, fichier d'etat).
7. Documentation : `CLAUDE.md` (IdeaList, visionneuses, fichier d'etat),
   `README.md` (format du fichier), etat d'avancement ici.

Les lots 1 a 4 se suivent ; les lots 5 et 6 sont independants des autres
et entre eux.

## 9. Points a trancher

- Raccourci du panneau d'edition : Ctrl+E, mis en place tel que propose ;
  F2 et Entree gardent la modification rapide. A confirmer.

## 10. Hors plan

- Normalisation des retraits ; marge de section ignoree (refusees).
- Affichage du texte libre dans IdeaList.
- Titres soulignes (`-----`, `=====`).
- Rendu Markdown du texte ou de la note (gras, liens) : texte brut.
