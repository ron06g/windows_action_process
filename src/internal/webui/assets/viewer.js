// Visionneuses : une page pour quatre types de fichiers.
//
//   texte (.txt, .log) : lecture, encodage changeable, edition a la demande ;
//   nfo : CP437, fond sombre, lecture seule, zoom, copie en Unicode ;
//   markdown : lecture rendue avec sommaire, edition texte / divisee /
//              apercu, barre de mise en forme, defilement synchronise ;
//   json : brut (modifiable) ou lisible (replis), verification a chaque
//          frappe avec l'erreur expliquee, arborescence, statistiques.
//
// Tout l'etat vit ici, la page etant ouverte en mode InPrivate ; ProcWatch
// lit, decode, analyse (JSON, Markdown) et enregistre.
"use strict";

const $ = (s) => document.querySelector(s);
const $$ = (s) => Array.from(document.querySelectorAll(s));

function el(balise, classe, texte) {
  const e = document.createElement(balise);
  if (classe) e.className = classe;
  if (texte !== undefined) e.textContent = texte;
  return e;
}

const ICONES = {
  chercher: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="6.5"/><path d="M16 16l5 5"/></svg>',
  sommaire: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/></svg>',
  externe: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/></svg>',
  retour: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16M4 12h13a3 3 0 0 1 0 6h-4M15 16l-2 2 2 2M4 18h6"/></svg>',
  lune: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M20 14.5A8 8 0 0 1 9.5 4 8 8 0 1 0 20 14.5z"/></svg>',
  liste: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4" cy="6" r="1" fill="currentColor"/><circle cx="4" cy="12" r="1" fill="currentColor"/><circle cx="4" cy="18" r="1" fill="currentColor"/></svg>',
  tache: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="6" height="6" rx="1"/><path d="M4.5 7l1.2 1.2L8 5.8M13 7h8M3 15h6v6H3zM13 18h8"/></svg>',
  code: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 7l-5 5 5 5M16 7l5 5-5 5"/></svg>',
  lien: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/></svg>',
  tableau: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M3 15h18M10 4v16"/></svg>',
  deplier: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 10l5 5 5-5M7 4l5 5 5-5"/></svg>',
  replier: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 14l5-5 5 5M7 20l5-5 5 5"/></svg>',
  valide: '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12l5 5 9-10"/></svg>',
  invalide: '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v6M12 16.5v.5"/></svg>',
  suivre: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 0 0-14.3-4.9L4 8M4 4v4h4M4 13a8 8 0 0 0 14.3 4.9L20 16M20 20v-4h-4"/></svg>',
};

function bouton(libelle, action, options = {}) {
  const b = el("button", "outil" + (options.classe ? " " + options.classe : ""));
  b.type = "button";
  if (options.icone) {
    b.innerHTML = ICONES[options.icone] + (options.texte ? `<span>${options.texte}</span>` : "");
    b.setAttribute("aria-label", libelle);
  } else {
    b.textContent = options.texte || libelle;
  }
  b.title = options.titre || libelle;
  if (options.presse !== undefined) b.setAttribute("aria-pressed", String(options.presse));
  b.addEventListener("click", action);
  return b;
}

function segments(libelle, choix, actuel, action) {
  const g = el("div", "segments");
  g.setAttribute("role", "group");
  g.setAttribute("aria-label", libelle);
  for (const [val, texte] of choix) {
    const b = el("button", null, texte);
    b.type = "button";
    b.setAttribute("aria-pressed", String(val === actuel));
    b.addEventListener("click", () => action(val));
    g.append(b);
  }
  return g;
}

const nombre = (n) => n.toLocaleString("fr-FR");
const pluriel = (n, un, plusieurs) => `${nombre(n)} ${n > 1 ? plusieurs : un}`;

// --------------------------------------------------------------- etat

let doc = null;        // fichier, tel que lu par viewer.lire
let reglages = null;   // reglages des visionneuses
let source = "";       // texte courant du document
let enregistre = "";   // texte tel qu'enregistre sur le disque
let zone = null;       // zone de texte principale
let edition = false;   // texte et markdown : edition demandee
let modeMd = "lecture"; // lecture, texte, divise, apercu
let modeJson = "lisible";
let panneauJson = "tree";
let sommaireVisible = true;
let taille = 13;       // taille de la police (zoom)
let tailleInitiale = 13;
let rechercheOuverte = false;
let fichierChange = null; // bandeau en cours : "modifie" ou "supprime"
// Suivre le fichier : recharger des qu'il change sur le disque (sauf
// modifications en cours). Propre a la fenetre ; le reglage des options
// donne sa valeur a l'ouverture.
let suivre = false;
const json = { valide: null, erreur: null, lisible: null, replies: new Set(), visibles: [], stats: null, valideLe: 0,
  arbreOuvert: new Set(["[]"]), enfants: new Map() };

const modifie = () => source !== enregistre;

// --------------------------------------------------------------- chargement

async function charger() {
  try {
    doc = await pw.call("viewer.lire");
  } catch (err) {
    const box = el("div", "erreur-ouverture");
    box.append(el("h1", null, "Ouverture impossible"), el("p", "erreur", err.message));
    $("#contenu").append(box);
    return;
  }
  reglages = doc.reglages;
  suivre = !!reglages.recharger;
  taille = tailleInitiale = reglages.taille;
  source = enregistre = doc.texte;
  if (doc.type === "markdown") {
    modeMd = { read: "lecture", split: "divise", source: "texte" }[reglages.mdOuverture] || "lecture";
    edition = modeMd !== "lecture";
  }
  if (doc.type === "json") {
    modeJson = reglages.jsonOuverture === "raw" ? "brut" : "lisible";
    panneauJson = reglages.jsonPanneau;
  }
  construire();
  if (doc.type === "json") analyserJson(true);
  if (doc.type === "markdown") rendreMarkdown();
  avertissementsOuverture();
}

function avertissementsOuverture() {
  if (doc.binaire) {
    bandeau("attention", "Ce fichier contient des octets nuls : ce n'est vraisemblablement pas du texte. Affichage approximatif, lecture seule.");
  } else if (doc.lossy) {
    bandeau("attention", `Des octets ne sont pas valides en ${doc.encodageLibelle} : ils sont affichés « � » et seraient perdus à l'enregistrement. Essayez un autre encodage.`);
  }
}

// --------------------------------------------------------------- construction

function construire() {
  $("#outils").replaceChildren();
  $("#contenu").replaceChildren();
  $("#contenu").classList.toggle("vertical", false);
  zone = null;
  switch (doc.type) {
    case "markdown":
      construireMarkdown();
      break;
    case "json":
      construireJson();
      break;
    default:
      construireTexte();
  }
  majStatut();
}

function cheminEl() {
  const s = el("span", "chemin-fichier");
  s.append(doc.dossier, el("b", null, doc.nom));
  s.title = doc.chemin;
  return s;
}

function groupeModif() {
  const g = el("span");
  g.id = "groupe-modif";
  g.style.display = "inline-flex";
  g.style.alignItems = "center";
  g.style.gap = "6px";
  const annuler = el("button", "bouton", "Annuler les modifications");
  annuler.type = "button";
  annuler.addEventListener("click", annulerModifications);
  const sauver = el("button", "bouton principal", "Enregistrer");
  sauver.type = "button";
  sauver.title = "Enregistrer (Ctrl+S)";
  sauver.addEventListener("click", () => enregistrer(false));
  g.append(el("span", "etat-modif", "● Modifié"), annuler, sauver);
  g.hidden = !modifie();
  return g;
}

// Interrupteur "Suivre le fichier". L'activer alors qu'un changement est
// signale (et sans modification en cours) recharge aussitot.
function boutonSuivre() {
  const b = bouton("Suivre le fichier", () => {
    suivre = !suivre;
    b.setAttribute("aria-pressed", String(suivre));
    if (suivre && fichierChange === "modifie" && !modifie()) {
      recharger();
      bandeau("info", "Fichier rechargé : il avait été modifié sur le disque.", 3000, "disque-info");
    }
  }, { icone: "suivre", presse: suivre, titre: "Suivre le fichier : recharger dès qu'il change sur le disque, sauf modifications en cours" });
  b.classList.add("b-suivre");
  return b;
}

function nouvelleZone(parent, options) {
  zone = new Zone(parent, Object.assign({
    auChangement: changementZone,
    auCurseur: majStatut,
  }, options));
  zone.definirApparence({ numeros: reglages.numeros, retour: reglages.retour, police: reglages.police, taille });
  return zone;
}

function changementZone() {
  if (doc.type === "json" && modeJson === "lisible") return;
  source = zone.texte;
  majModif();
  if (doc.type === "json") planifierJson();
  if (doc.type === "markdown") planifierMarkdown();
}

// ---- texte et NFO

function construireTexte() {
  const nfo = doc.type === "nfo";
  const outils = $("#outils");
  outils.append(cheminEl(), el("span", "espaceur"));
  outils.append(bouton("Rechercher (Ctrl+F)", () => ouvrirRecherche(), { icone: "chercher", presse: false, classe: "b-chercher" }), boutonSuivre());
  const bNum = bouton("Numéros de ligne", () => {
    reglages.numeros = !reglages.numeros;
    bNum.setAttribute("aria-pressed", String(reglages.numeros));
    zone.definirApparence({ numeros: reglages.numeros });
  }, { presse: reglages.numeros });
  bNum.innerHTML = '<span style="font: 600 11px var(--mono)">1 2 3</span>Numéros';
  outils.append(bNum);
  if (nfo) {
    const bSombre = bouton("Fond sombre", () => {
      reglages.nfoSombre = !reglages.nfoSombre;
      bSombre.setAttribute("aria-pressed", String(reglages.nfoSombre));
      zone.definirApparence({ sombre: reglages.nfoSombre });
    }, { icone: "lune", texte: "Fond sombre", presse: reglages.nfoSombre });
    outils.append(bSombre);
  } else {
    const bRetour = bouton("Retour à la ligne", () => basculerRetour(bRetour), { icone: "retour", texte: "Retour à la ligne", presse: reglages.retour });
    outils.append(bRetour);
  }
  outils.append(selectEncodage());
  if (nfo) {
    outils.append(groupeZoom(), bouton("Copier le texte", copierTexte, { classe: "b-copier", titre: "Copier tout le texte, en Unicode" }));
  } else {
    outils.append(el("span", "sep"), groupeModif());
    const bEditer = bouton("Éditer", basculerEdition, { classe: "bouton principal b-editer", texte: "◫ Éditer" });
    bEditer.className = "bouton principal b-editer";
    bEditer.disabled = doc.binaire;
    outils.append(bEditer);
  }

  const principal = el("div", "principal");
  $("#contenu").append(principal);
  nouvelleZone(principal);
  if (nfo) {
    zone.racine.classList.add("nfo");
    zone.definirApparence({ sombre: reglages.nfoSombre });
  }
  zone.lectureSeule = !edition;
  zone.definir(source);
  majEdition();
}

function basculerRetour(b) {
  reglages.retour = !reglages.retour;
  zone.definirApparence({ retour: reglages.retour });
  b.setAttribute("aria-pressed", String(reglages.retour && zone.retour));
  if (reglages.retour && !zone.retour) {
    bandeau("info", "Retour à la ligne indisponible pour un fichier de plus de 5 000 lignes.");
  }
}

function basculerEdition() {
  if (zone && zone.simple) {
    bandeau("info", "Fichier trop volumineux pour l'édition : lecture seule.");
    return;
  }
  edition = !edition;
  zone.lectureSeule = !edition;
  majEdition();
  if (edition) zone.saisie.focus();
}

function majEdition() {
  const b = $(".b-editer");
  if (b) {
    b.textContent = edition ? "Terminer" : "◫ Éditer";
    b.title = edition ? (modifie() ? "Enregistrez ou annulez d'abord les modifications" : "Revenir à la lecture") : "Modifier le fichier";
    b.disabled = doc.binaire || (zone && zone.simple) || (edition && modifie());
    if (zone && zone.simple) b.title = "Fichier trop volumineux pour l'édition (plus de 4 Mo)";
    b.className = edition ? "bouton b-editer" : "bouton principal b-editer";
  }
  const l = $(".b-lecture");
  if (l) {
    l.disabled = modifie();
    l.title = modifie() ? "Enregistrez ou annulez d'abord les modifications" : "Revenir à la lecture";
  }
  majStatut();
}

function selectEncodage() {
  const s = el("select");
  s.id = "encodage";
  s.setAttribute("aria-label", "Encodage");
  for (const e of doc.encodages) {
    const o = el("option", null, e.libelle + (e.id === doc.encodage && doc.detecte ? " (détecté)" : ""));
    o.value = e.id;
    s.append(o);
  }
  s.value = doc.encodage;
  s.addEventListener("change", async () => {
    try {
      const r = await pw.call("viewer.encodage", { encodage: s.value });
      Object.assign(doc, r);
      source = enregistre = r.texte;
      zone.definir(source, true);
      fermerBandeaux("encodage");
      avertissementsOuverture();
      majStatut();
    } catch (err) {
      s.value = doc.encodage;
      bandeau("erreur", err.message);
    }
  });
  return s;
}

function groupeZoom() {
  const g = el("div", "zoom");
  g.setAttribute("role", "group");
  g.setAttribute("aria-label", "Zoom");
  const v = el("span", "valeur-zoom", Math.round((taille / tailleInitiale) * 100) + " %");
  g.append(bouton("Réduire le texte (Ctrl+−)", () => zoomer(-1), { texte: "−" }), v, bouton("Agrandir le texte (Ctrl++)", () => zoomer(1), { texte: "+" }));
  return g;
}

function zoomer(sens) {
  taille = sens === 0 ? tailleInitiale : Math.min(32, Math.max(8, taille + sens));
  if (zone) zone.definirApparence({ taille });
  const a = $("#apercu-article");
  if (a) a.style.setProperty("--taille-apercu", (15 * taille) / tailleInitiale + "px");
  for (const v of $$(".valeur-zoom")) v.textContent = Math.round((taille / tailleInitiale) * 100) + " %";
}

async function copierTexte() {
  try {
    await navigator.clipboard.writeText(source);
    bandeau("info", "Texte copié dans le presse-papier.", 2500);
  } catch (err) {
    bandeau("erreur", "Copie impossible : " + err.message);
  }
}

// ---- Markdown

function construireMarkdown() {
  const outils = $("#outils");
  const principal = el("div", "principal");
  $("#contenu").append(principal);

  if (modeMd === "lecture") {
    const bSommaire = bouton("Afficher le sommaire", () => {
      sommaireVisible = !sommaireVisible;
      bSommaire.setAttribute("aria-pressed", String(sommaireVisible));
      $("#sommaire").hidden = !sommaireVisible;
    }, { icone: "sommaire", presse: sommaireVisible });
    outils.append(bSommaire, cheminEl(), el("span", "espaceur"),
      bouton("Rechercher dans le document (Ctrl+F)", () => ouvrirRecherche(), { icone: "chercher" }),
      bouton("Taille du texte", () => zoomer(taille >= tailleInitiale + 6 ? 0 : 2), { texte: "Aa", titre: "Taille du texte (Ctrl+molette)" }),
      bouton("Ouvrir avec l'éditeur par défaut", ouvrirExterne, { icone: "externe" }),
      boutonSuivre(),
      el("span", "sep"));
    const bEditer = el("button", "bouton principal", "◫ Éditer");
    bEditer.type = "button";
    bEditer.addEventListener("click", () => changerModeMd("divise"));
    outils.append(bEditer);

    const nav = el("nav", "panneau gauche sommaire");
    nav.id = "sommaire";
    nav.setAttribute("aria-label", "Sommaire");
    nav.hidden = !sommaireVisible;
    principal.append(nav, apercuEl());
    return;
  }

  outils.append(segments("Disposition", [["texte", "Texte"], ["divise", "◫ Divisé"], ["apercu", "Aperçu"]], modeMd, changerModeMd));
  const f = el("span");
  f.style.display = "inline-flex";
  f.style.gap = "2px";
  f.style.marginLeft = "10px";
  const lecture = modeMd === "apercu";
  f.append(
    bouton("Gras (Ctrl+B)", () => zone.entourer("**", "**", "texte"), { texte: "B" }),
    bouton("Italique (Ctrl+I)", () => zone.entourer("*", "*", "texte"), { texte: "I" }),
    bouton("Titre", () => zone.prefixer("## "), { texte: "H" }),
    el("span", "sep"),
    bouton("Liste à puces", () => zone.prefixer("- "), { icone: "liste" }),
    bouton("Liste de tâches", () => zone.prefixer("- [ ] "), { icone: "tache" }),
    bouton("Code", () => zone.entourer("`", "`", "code"), { icone: "code" }),
    bouton("Lien", () => zone.entourer("[", "](https://)", "texte"), { icone: "lien" }),
    bouton("Tableau", () => zone.inserer("\n| Colonne | Colonne |\n|---------|---------|\n|         |         |\n"), { icone: "tableau" }),
  );
  f.children[0].style.fontWeight = "700";
  f.children[1].style.fontStyle = "italic";
  f.children[2].style.fontWeight = "600";
  for (const b of f.querySelectorAll("button")) b.disabled = lecture;
  const bLecture = bouton("Lecture", () => changerModeMd("lecture"), { texte: "Lecture", titre: "Revenir à la lecture" });
  bLecture.className = "bouton b-lecture";
  outils.append(f, el("span", "espaceur"), boutonSuivre(), groupeModif(), bLecture);

  if (modeMd !== "apercu") {
    const gauche = el("div", "principal");
    principal.append(gauche);
    nouvelleZone(gauche, {
      apresDecoupe: analyserLignesMd,
      colorer: colorerMd,
      auDefilement: synchroniser,
      tabulation: "  ",
    });
    zone.lectureSeule = false;
    zone.definir(source);
  }
  if (modeMd !== "texte") {
    principal.append(apercuEl());
  }
  principal.classList.toggle("divise", modeMd === "divise");
  majEdition();
}

function apercuEl() {
  const a = el("div", "apercu");
  a.id = "apercu";
  const article = el("article");
  article.id = "apercu-article";
  article.style.setProperty("--taille-apercu", (15 * taille) / tailleInitiale + "px");
  a.append(article);
  article.addEventListener("click", clicLien);
  a.addEventListener("scroll", () => majSommaireActif());
  return a;
}

function changerModeMd(mode) {
  if (mode === "lecture" && modifie()) {
    bandeau("attention", "Enregistrez ou annulez les modifications avant de revenir à la lecture.", 4000);
    return;
  }
  const curseur = zone ? zone.curseur() : null;
  modeMd = mode;
  edition = mode !== "lecture";
  fermerRecherche();
  construire();
  rendreMarkdown();
  if (zone && curseur) zone.allerA(curseur.ligne, curseur.colonne, 0);
}

let minuterieMd = 0;
function planifierMarkdown() {
  clearTimeout(minuterieMd);
  minuterieMd = setTimeout(rendreMarkdown, source.length > 1e6 ? 600 : 150);
}

let dernierRendu = null;
async function rendreMarkdown() {
  const article = $("#apercu-article");
  const texte = source;
  let r;
  try {
    r = await pw.call("viewer.markdown", { texte });
  } catch (err) {
    bandeau("erreur", "Rendu impossible : " + err.message);
    return;
  }
  if (texte !== source && modeMd !== "lecture") return; // une frappe plus recente suit
  dernierRendu = r;
  if (article) {
    const haut = $("#apercu").scrollTop;
    article.innerHTML = r.html;
    activerCases(article);
    for (const img of article.querySelectorAll("img[data-distante], img[data-introuvable]")) {
      const distante = img.dataset.distante;
      const s = el("span", "image-bloquee", (distante ? "Image distante non chargée" : "Image introuvable") + (img.alt ? " : " + img.alt : ""));
      s.title = distante || img.dataset.introuvable;
      img.replaceWith(s);
    }
    $("#apercu").scrollTop = haut;
  }
  const nav = $("#sommaire");
  if (nav) {
    nav.replaceChildren(el("div", "titre-panneau", "Sommaire"));
    const min = Math.min(...r.titres.map((t) => t.niveau), 6);
    for (const t of r.titres) {
      const a = el("a", null, t.texte);
      a.href = "#" + t.id;
      a.style.paddingLeft = 10 + (t.niveau - min) * 12 + "px";
      a.addEventListener("click", (e) => {
        e.preventDefault();
        const cible = document.getElementById(t.id);
        if (cible) $("#apercu").scrollTop = cible.offsetTop - 12;
      });
      nav.append(a);
    }
    if (!r.titres.length) nav.append(el("div", "aide", "Aucun titre."));
    majSommaireActif();
  }
  if (rechercheOuverte) relancerRecherche();
  synchroniser();
  majStatut();
}

// Cases des listes de taches : cochables en edition (vue divisee, apercu),
// ou l'enregistrement est a portee de main ; en lecture, elles restent
// figees. Cocher modifie la ligne source, que l'element de liste designe
// (data-line).
function activerCases(article) {
  if (modeMd !== "divise" && modeMd !== "apercu") return;
  for (const cb of article.querySelectorAll('li[data-line] input[type="checkbox"]')) {
    cb.disabled = false;
    cb.title = "Cocher ou décocher (modification à enregistrer)";
    cb.addEventListener("change", () => basculerTache(Number(cb.closest("li[data-line]").dataset.line), cb.checked));
  }
}

const MARQUE_TACHE = /^(\s*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\])/;

function basculerTache(ligne, coche) {
  const i = ligne - 1;
  if (zone) {
    // Par la zone de saisie : la modification s'annule par Ctrl+Z.
    const m = MARQUE_TACHE.exec(zone.lignes[i] || "");
    if (!m) return;
    const p = zone.debuts[i] + m[1].length;
    const haut = $("#apercu").scrollTop;
    zone.saisie.setSelectionRange(p, p + 1);
    zone.inserer(coche ? "x" : " ");
    $("#apercu").scrollTop = haut;
    return;
  }
  const lignes = source.split("\n");
  const m = MARQUE_TACHE.exec(lignes[i] || "");
  if (!m) return;
  lignes[i] = m[1] + (coche ? "x" : " ") + m[3] + lignes[i].slice(m[0].length);
  source = lignes.join("\n");
  majModif();
  rendreMarkdown();
}

function majSommaireActif() {
  const nav = $("#sommaire");
  const apercu = $("#apercu");
  if (!nav || !apercu || !dernierRendu) return;
  let actif = null;
  for (const t of dernierRendu.titres) {
    const c = document.getElementById(t.id);
    if (c && c.offsetTop - 20 <= apercu.scrollTop) actif = t.id;
  }
  for (const a of nav.querySelectorAll("a")) a.classList.toggle("actif", a.getAttribute("href") === "#" + actif);
}

// Lien suivi dans l'apercu : ancre, page web (navigateur), autre document
// (nouvelle fenetre de ProcWatch).
function clicLien(e) {
  const a = e.target.closest("a[href]");
  if (!a) return;
  const href = a.getAttribute("href");
  if (/^https?:/i.test(href)) return; // ProcWatch l'ouvre dans le navigateur
  e.preventDefault();
  if (href.startsWith("#")) {
    const cible = document.getElementById(decodeURIComponent(href.slice(1)));
    if (cible) $("#apercu").scrollTop = cible.offsetTop - 12;
    return;
  }
  pw.call("viewer.lien", { href }).catch((err) => bandeau("info", err.message.charAt(0).toUpperCase() + err.message.slice(1) + ".", 5000));
}

// Coloration du source Markdown. Les blocs de code sont reperes une fois par
// modification du texte.
let dansCode = [];
function analyserLignesMd(lignes) {
  dansCode = new Array(lignes.length);
  let ouvert = false;
  for (let i = 0; i < lignes.length; i++) {
    const cloture = /^\s{0,3}(```|~~~)/.test(lignes[i]);
    dansCode[i] = ouvert || cloture;
    if (cloture) ouvert = !ouvert;
  }
}

function colorerMd(ligne, i) {
  if (dansCode[i]) return [[0, ligne.length, "s-code"]];
  const j = [];
  let m;
  if ((m = /^\s{0,3}#{1,6}\s/.exec(ligne))) return [[0, ligne.length, "s-titre"]];
  if ((m = /^\s*([-*+]|\d+[.)])\s(\[[ xX]\]\s)?/.exec(ligne))) j.push([0, m[0].length, "s-marque"]);
  else if ((m = /^\s{0,3}>\s?/.exec(ligne))) j.push([0, m[0].length, "s-marque"]);
  else if (/^\s*\|/.test(ligne)) {
    for (let k = 0; k < ligne.length; k++) if (ligne[k] === "|") j.push([k, k + 1, "s-ponct"]);
  }
  const re = /`[^`]+`|\[[^\]]*\]\([^)]*\)|\*\*|__/g;
  while ((m = re.exec(ligne))) {
    const t = m[0];
    j.push([m.index, re.lastIndex, t[0] === "`" ? "s-code" : t[0] === "[" ? "s-lien" : "s-marque"]);
  }
  return j;
}

// L'apercu suit la ligne en haut de la zone de texte (vue divisee).
function synchroniser() {
  if (modeMd !== "divise" || !reglages.mdSynchro || !zone) return;
  const apercu = $("#apercu");
  if (!apercu) return;
  const ligne = zone.premiereVisible() + 1;
  const blocs = Array.from(apercu.querySelectorAll("[data-line]"));
  let avant = null;
  let apres = null;
  for (const b of blocs) {
    const l = Number(b.dataset.line);
    if (l <= ligne) avant = b;
    else {
      apres = b;
      break;
    }
  }
  const pos = (b) => b.getBoundingClientRect().top - apercu.getBoundingClientRect().top + apercu.scrollTop;
  if (!avant) {
    apercu.scrollTop = 0;
    return;
  }
  let y = pos(avant);
  if (apres) {
    const l0 = Number(avant.dataset.line);
    const l1 = Number(apres.dataset.line);
    y += ((ligne - l0) / Math.max(l1 - l0, 1)) * (pos(apres) - y);
  }
  apercu.scrollTop = Math.max(0, y - 16);
}

async function ouvrirExterne() {
  try {
    await pw.call("viewer.externe");
  } catch (err) {
    bandeau("erreur", err.message);
  }
}

// ---- JSON

function construireJson() {
  const outils = $("#outils");
  outils.append(
    segments("Affichage", [["brut", "Brut"], ["lisible", "Lisible"]], modeJson, (m) => {
      if (m === "lisible" && json.valide === false) {
        bandeau("attention", "Corrigez d'abord l'erreur : la vue lisible demande un JSON valide.", 4000);
        return;
      }
      modeJson = m;
      construire();
      analyserJson(true);
    }),
    el("span", "sep"),
    bouton("Formater", () => transformer("formater"), { titre: "Indenter le document (modifie le fichier)" }),
    bouton("Compacter", () => transformer("compacter"), { titre: "Retirer tous les espaces (modifie le fichier)" }),
    bouton("Trier les clés", () => transformer("trier"), { titre: "Trier les clés de chaque objet (modifie le fichier)" }),
    el("span", "espaceur"),
  );
  const pastille = el("span", "pastille-json attente", "Vérification…");
  pastille.id = "pastille";
  pastille.addEventListener("click", () => {
    if (json.erreur) allerErreur();
  });
  outils.append(boutonSuivre(), pastille, el("span", "sep"), groupeModif(),
    segments("Panneau latéral", [["tree", "Arborescence"], ["stats", "Statistiques"]], panneauJson, (p) => {
      panneauJson = panneauJson === p ? "none" : p;
      construire();
      analyserJson(false);
    }));

  const principal = el("div", "principal");
  $("#contenu").append(principal);
  const gauche = el("div", "principal");
  principal.append(gauche);
  nouvelleZone(gauche, {
    colorer: colorerJson,
    libelle: (i) => (modeJson === "lisible" ? json.visibles[i] + 1 : i + 1),
    pli: plisJson,
    auPli: basculerPli,
    tabulation: reglages.jsonIndent === 0 ? "\t" : " ".repeat(reglages.jsonIndent),
  });
  zone.lectureSeule = modeJson === "lisible";
  if (modeJson === "lisible" && json.lisible) afficherLisible(false);
  else zone.definir(modeJson === "brut" ? source : "");
  if (panneauJson !== "none") {
    const p = el("aside", "panneau");
    p.id = "panneau";
    principal.append(p);
  }
}

let minuterieJson = 0;
function planifierJson() {
  clearTimeout(minuterieJson);
  majPastille(null);
  minuterieJson = setTimeout(() => analyserJson(false), source.length > 1e6 ? 1000 : 150);
}

async function analyserJson(ouverture) {
  const texte = source;
  let r;
  try {
    r = await pw.call("viewer.json", { texte, lisible: modeJson === "lisible", panneau: panneauJson });
  } catch (err) {
    bandeau("erreur", err.message);
    return;
  }
  if (texte !== source) return;
  json.valide = r.valide;
  json.erreur = r.erreur || null;
  if (r.stats) json.stats = r.stats;
  if (r.valideLe) json.valideLe = r.valideLe;
  fermerBandeaux("json");
  if (r.valide) {
    if (r.lisible) {
      json.lisible = r.lisible;
      if (ouverture && r.lisible.lignes.length > 5000) {
        // Gros document : seuls les premiers niveaux sont deplies.
        for (const p of r.lisible.plis) if (p.debut > 0) json.replies.add(p.debut);
      }
      if (modeJson === "lisible") afficherLisible(true);
    }
    zone.erreur = 0;
  } else {
    if (modeJson === "lisible") {
      // Document invalide : seule la vue brute peut l'afficher.
      modeJson = "brut";
      construire();
    }
    zone.erreur = r.erreur.ligne;
    bandeauErreurJson(r.erreur);
    if (ouverture) allerErreur(false);
  }
  zone.rendre();
  majPastille(r);
  rendrePanneau(r);
  majStatut();
}

function majPastille(r) {
  const p = $("#pastille");
  if (!p) return;
  if (!r) {
    p.className = "pastille-json attente";
    p.textContent = "Vérification…";
  } else if (r.valide) {
    p.className = "pastille-json";
    p.innerHTML = ICONES.valide + "JSON valide";
  } else {
    p.className = "pastille-json erreur";
    p.innerHTML = ICONES.invalide + "1 erreur · ligne " + nombre(r.erreur.ligne);
    p.title = "Aller à l'erreur";
  }
}

function bandeauErreurJson(e) {
  const b = bandeau("erreur", "", 0, "json");
  b.querySelector(".texte").innerHTML = "";
  b.querySelector(".texte").append(el("strong", null, `Ligne ${nombre(e.ligne)}, colonne ${nombre(e.colonne)} : `), e.message + ".");
  b.insertBefore(bouton("Aller à l'erreur", () => allerErreur()), b.lastChild);
  if (e.correction) {
    b.insertBefore(bouton(e.correction.libelle, () => corriger(e.correction)), b.lastChild);
  }
}

function allerErreur(focus) {
  if (!json.erreur) return;
  if (modeJson !== "brut") {
    modeJson = "brut";
    construire();
  }
  zone.erreur = json.erreur.ligne;
  zone.allerA(json.erreur.ligne, json.erreur.colonne, 0, focus);
}

// corriger applique la correction proposee (virgule, deux-points,
// guillemet...) a la position donnee par ProcWatch.
function corriger(c) {
  if (modeJson !== "brut") {
    modeJson = "brut";
    construire();
  }
  const i = c.ligne - 1;
  const debut = zone.debuts[i] + c.colonne - 1;
  zone.saisie.focus();
  zone.saisie.setSelectionRange(debut, debut + (c.supprimer || 0));
  zone.inserer(c.inserer || "");
}

async function transformer(operation) {
  if (json.valide === false) {
    bandeau("attention", "Corrigez d'abord l'erreur de la ligne " + nombre(json.erreur.ligne) + ".", 4000);
    return;
  }
  try {
    const r = await pw.call("viewer.jsonTransformer", { texte: source, operation, indent: reglages.jsonIndent });
    source = r.texte;
    if (modeJson === "brut") {
      // Remplacement complet, mais annulable par Ctrl+Z.
      zone.saisie.focus();
      zone.saisie.select();
      zone.inserer(source);
    } else {
      majModif();
      analyserJson(false);
    }
  } catch (err) {
    bandeau("erreur", err.message);
  }
}

// Vue lisible : lignes mises en forme par ProcWatch, replis tenus ici.
function afficherLisible(garder) {
  const L = json.lisible;
  if (!L) return;
  const fins = new Map(L.plis.map((p) => [p.debut, p]));
  json.visibles = [];
  const lignes = [];
  json.resumes = new Map();
  for (let i = 0; i < L.lignes.length; i++) {
    json.visibles.push(i);
    const p = fins.get(i);
    if (p && json.replies.has(i)) {
      const fin = L.lignes[p.fin].trim();
      const debut = L.lignes[i];
      const resume = ` ${p.resume} `;
      json.resumes.set(json.visibles.length - 1, [debut.length, debut.length + resume.length]);
      lignes.push(debut + resume + fin);
      i = p.fin;
    } else {
      lignes.push(L.lignes[i]);
    }
  }
  json.fins = fins;
  zone.definir(lignes.join("\n"), garder);
}

function plisJson(i) {
  if (modeJson !== "lisible" || !json.fins) return null;
  const vrai = json.visibles[i];
  if (!json.fins.has(vrai)) return null;
  return json.replies.has(vrai) ? "ferme" : "ouvert";
}

function basculerPli(i) {
  const vrai = json.visibles[i];
  if (json.replies.has(vrai)) json.replies.delete(vrai);
  else json.replies.add(vrai);
  afficherLisible(true);
}

function colorerJson(ligne, i) {
  const j = [];
  const re = /"(?:[^"\\]|\\.)*"?|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|\btrue\b|\bfalse\b|\bnull\b|[{}[\]:,]/g;
  let m;
  const resume = modeJson === "lisible" && json.resumes ? json.resumes.get(i) : null;
  while ((m = re.exec(ligne))) {
    if (resume && m.index >= resume[0] && m.index < resume[1]) continue;
    const t = m[0];
    let c;
    if (t[0] === '"') c = /^\s*:/.test(ligne.slice(re.lastIndex)) ? "s-cle" : "s-chaine";
    else if (t === "true" || t === "false" || t === "null") c = "s-bool";
    else if ("{}[]:,".includes(t)) c = "s-ponct";
    else c = "s-nombre";
    j.push([m.index, re.lastIndex, c]);
  }
  if (resume) j.push([resume[0] + 1, resume[1] - 1, "resume"]);
  return j;
}

// ---- panneau JSON : arborescence et statistiques

function rendrePanneau(r) {
  const p = $("#panneau");
  if (!p) return;
  if (panneauJson === "stats") {
    rendreStats(p);
  } else if (panneauJson === "tree" && r.racine) {
    if (r.racineNouvelle) json.enfants.clear();
    rendreArbre(p, r.racine);
  } else if (panneauJson === "tree" && !p.childElementCount) {
    p.append(el("div", "stats", "Arborescence disponible une fois le JSON valide."));
  }
}

let selection = null;
function rendreArbre(p, racine) {
  p.replaceChildren();
  const outils = el("div", "arbre-outils");
  const filtre = el("input");
  filtre.type = "text";
  filtre.placeholder = "Filtrer les clés…";
  filtre.setAttribute("aria-label", "Filtrer les clés");
  let minuterie = 0;
  filtre.addEventListener("input", () => {
    clearTimeout(minuterie);
    minuterie = setTimeout(() => filtrer(filtre.value.trim()), 200);
  });
  outils.append(filtre,
    bouton("Tout déplier", () => toutDeplier(), { icone: "deplier" }),
    bouton("Tout replier", () => {
      json.arbreOuvert = new Set(["[]"]);
      rendreArbre(p, racine);
    }, { icone: "replier" }));
  const arbre = el("div", "arbre");
  arbre.setAttribute("role", "tree");
  arbre.setAttribute("aria-label", "Structure du fichier");
  const pied = el("div", "arbre-pied");
  const code = el("code", "mono", selection || "$");
  const copier = bouton("Copier le chemin", () => navigator.clipboard.writeText(code.textContent).catch(() => {}));
  copier.style.background = "var(--carte)";
  copier.style.borderColor = "var(--ligne)";
  pied.append(code, copier);
  p.append(outils, arbre, pied);
  json.code = code;

  const ajouter = (conteneur, item, niveau, enfants) => {
    const ligne = el("div", "noeud");
    ligne.setAttribute("role", "treeitem");
    ligne.style.paddingLeft = 4 + niveau * 18 + "px";
    const cle = JSON.stringify(item.indices);
    const composite = item.type === "objet" || item.type === "tableau";
    const ouvert = composite && json.arbreOuvert.has(cle);
    const fl = el("span", "fleche", composite ? (ouvert ? "▾" : "▸") : "");
    ligne.append(fl);
    const nom = el("span", item.cle.startsWith("[") ? "p" : niveau === 0 ? "" : "k", item.cle);
    if (niveau === 0) nom.style.fontWeight = "600";
    ligne.append(nom);
    if (composite) {
      ligne.append(el("span", "type", (item.type === "objet" ? "{ } " : "[ ] ") + item.nombre));
      if (item.indice) ligne.append(el("span", "indice", item.indice));
    } else {
      const v = el("span", "val " + ({ chaine: "s", nombre: "nb", booleen: "b", null: "p" }[item.type] || ""), item.apercu);
      v.title = item.apercu;
      ligne.append(v);
    }
    if (item.doublon) ligne.append(el("span", "doublon", "doublon"));
    ligne.setAttribute("aria-selected", String(item.chemin === selection));
    ligne.addEventListener("click", async (e) => {
      if (composite && (e.target === fl || e.detail === 2 || !ouvert)) {
        if (json.arbreOuvert.has(cle)) json.arbreOuvert.delete(cle);
        else json.arbreOuvert.add(cle);
      }
      selection = item.chemin;
      code.textContent = item.chemin;
      allerNoeud(item);
      rendreArbre(p, racine);
    });
    conteneur.append(ligne);
    if (ouvert) {
      const sous = el("div");
      conteneur.append(sous);
      const remplir = (liste) => liste.forEach((c) => ajouter(sous, c, niveau + 1, null));
      const connus = enfants || json.enfants.get(cle);
      if (connus) remplir(connus);
      else {
        pw.call("viewer.jsonEnfants", { indices: item.indices }).then((liste) => {
          json.enfants.set(cle, liste);
          remplir(liste);
        }).catch(() => {});
      }
    }
  };
  ajouter(arbre, racine.item, 0, racine.enfants);
}

async function toutDeplier() {
  // Deplie jusqu'a trois niveaux : au-dela, le panneau deviendrait illisible.
  const ouvrir = async (indices, niveau) => {
    json.arbreOuvert.add(JSON.stringify(indices));
    if (niveau >= 3) return;
    const enfants = await pw.call("viewer.jsonEnfants", { indices }).catch(() => []);
    for (const c of enfants) if (c.type === "objet" || c.type === "tableau") await ouvrir(c.indices, niveau + 1);
  };
  await ouvrir([], 0);
  analyserJson(false);
}

async function filtrer(q) {
  if (!q) {
    analyserJson(false);
    return;
  }
  const arbre = $(".arbre");
  if (!arbre) return;
  let liste;
  try {
    liste = await pw.call("viewer.jsonFiltre", { texte: q });
  } catch (err) {
    return;
  }
  arbre.replaceChildren();
  if (!liste.length) arbre.append(el("div", "aide", "Aucune clé ne correspond."));
  for (const item of liste) {
    const l = el("div", "noeud");
    l.append(el("span", "chemin-trouve", item.chemin));
    if (item.apercu) l.append(el("span", "val s", item.apercu));
    l.addEventListener("click", () => {
      selection = item.chemin;
      if (json.code) json.code.textContent = item.chemin;
      allerNoeud(item);
    });
    arbre.append(l);
  }
}

// allerNoeud amene la zone a la ligne d'un noeud, en depliant ses parents
// dans la vue lisible.
function allerNoeud(item) {
  if (modeJson === "brut") {
    zone.allerA(item.ligne, 1, 0, false);
    return;
  }
  const cible = item.ligneLisible - 1;
  let deplie = false;
  for (const p of json.lisible ? json.lisible.plis : []) {
    if (json.replies.has(p.debut) && p.debut < cible && cible <= p.fin) {
      json.replies.delete(p.debut);
      deplie = true;
    }
  }
  if (deplie) afficherLisible(true);
  const i = json.visibles.indexOf(cible);
  if (i >= 0) zone.allerA(i + 1, 1, 0, false);
}

function rendreStats(p) {
  p.replaceChildren();
  const s = json.stats;
  const box = el("div", "stats");
  p.append(box);
  if (!s) {
    box.append(el("p", "aide", "Statistiques disponibles une fois le JSON valide."));
    return;
  }
  const ilYa = json.valide === false && json.valideLe ? Math.round((Date.now() - json.valideLe) / 1000) : null;
  box.append(el("p", "aide note", ilYa !== null ? `Calculées sur la dernière version valide (il y a ${ilYa} s)` : "Calculées sur la version affichée"));
  const g = el("div", "grille");
  const st = (a, b) => {
    const d = el("div", "st");
    d.append(el("span", null, a), el("span", null, b));
    g.append(d);
  };
  st("Taille", pluriel(s.octets, "octet", "octets"));
  st("Lignes · caractères", `${nombre(s.lignes)} · ${nombre(s.caracteres)}`);
  st("Clés (dont uniques)", `${nombre(s.cles)} (${nombre(s.clesUniques)})`);
  st("Objets · tableaux", `${nombre(s.objets)} · ${nombre(s.tableaux)}`);
  st("Profondeur maximale", nombre(s.profondeur));
  box.append(g, el("h2", null, "Types de valeurs"));
  const types = el("div", "types");
  const total = Math.max(1, s.chaines + s.nombres + s.booleens + s.nuls);
  for (const [nom, n, couleur] of [["Chaînes", s.chaines, "#2b8a52"], ["Nombres", s.nombres, "#c96a10"], ["Booléens", s.booleens, "#8a55c0"], ["null", s.nuls, "#8a93a2"]]) {
    const l = el("div", "type-ligne");
    const barre = el("div", "barre");
    const remplie = el("span");
    remplie.style.width = (n / total) * 100 + "%";
    remplie.style.background = couleur;
    barre.append(remplie);
    const n2 = el("span", null, nombre(n));
    n2.style.textAlign = "right";
    const libelle = el("span", null, nom);
    libelle.style.color = couleur;
    l.append(libelle, barre, n2);
    types.append(l);
  }
  box.append(types, el("h2", null, "Remarques"));
  const rem = el("div", "remarques");
  if (s.plusLongueChaine) {
    const d = el("div", null, `Plus longue chaîne : ${pluriel(s.plusLongueChaine, "caractère", "caractères")}`);
    d.append(el("br"), el("code", null, s.cheminPlusLongue));
    rem.append(d);
  }
  rem.append(el("div", null, s.doublons.length ? `Clés en double : ${s.doublons.slice(0, 5).join(", ")}${s.doublons.length > 5 ? "…" : ""}` : "Clés en double : aucune"));
  rem.append(el("div", null, "Encodage : " + doc.encodageLibelle + (doc.bom ? "" : (doc.encodage === "utf-8" ? " sans BOM" : ""))));
  box.append(rem);
}

// --------------------------------------------------------------- modifications

function majModif() {
  const m = modifie();
  pw.modifie(m);
  const g = $("#groupe-modif");
  if (g) g.hidden = !m;
  const enc = $("#encodage");
  if (enc) {
    enc.disabled = m;
    enc.title = m ? "Enregistrez ou annulez d'abord les modifications" : "Encodage";
  }
  majEdition();
}

function annulerModifications() {
  source = enregistre;
  if (zone && !(doc.type === "json" && modeJson === "lisible")) zone.definir(source, true);
  majModif();
  if (doc.type === "json") analyserJson(false);
  if (doc.type === "markdown") rendreMarkdown();
}

async function enregistrer(forcer, encodage) {
  if (!modifie() && !forcer && !encodage) return;
  const texte = source;
  try {
    const r = await pw.call("viewer.enregistrer", { texte, forcer: !!forcer, encodage: encodage || "" });
    enregistre = texte;
    Object.assign(doc, r);
    fermerBandeaux("disque");
    fermerBandeaux("enregistrement");
    majModif();
    if (encodage) {
      const s = $("#encodage");
      if (s) s.value = doc.encodage;
    }
    bandeau("info", encodage ? `✓ Enregistré en ${doc.encodageLibelle}` : "✓ Enregistré", 1800);
    majStatut();
  } catch (err) {
    if (/modifié sur le disque/.test(err.message)) {
      const b = bandeau("attention", "Le fichier a été modifié sur le disque depuis son ouverture.", 0, "disque");
      b.insertBefore(bouton("Écraser avec ma version", () => enregistrer(true, encodage)), b.lastChild);
      b.insertBefore(bouton("Recharger (perdre mes modifications)", recharger), b.lastChild);
    } else {
      const b = bandeau("erreur", "Enregistrement impossible : " + err.message + ".", 0, "enregistrement");
      // Caractere absent de l'encodage du fichier : UTF-8 sait tout ecrire.
      if (/n'existe pas en/.test(err.message)) {
        b.insertBefore(bouton("Enregistrer en UTF-8", () => enregistrer(forcer, "utf-8")), b.lastChild);
      }
    }
  }
}

async function recharger() {
  try {
    const r = await pw.call("viewer.recharger");
    Object.assign(doc, r);
    source = enregistre = r.texte;
    fermerBandeaux("disque");
    fichierChange = null;
    if (doc.type === "json") {
      if (modeJson === "brut") zone.definir(source, true);
      analyserJson(false);
    } else if (doc.type === "markdown") {
      if (zone) zone.definir(source, true);
      rendreMarkdown();
    } else {
      zone.definir(source, true);
    }
    majModif();
    majStatut();
  } catch (err) {
    bandeau("erreur", err.message);
  }
}

// Fichier modifie ou supprime sur le disque (surveille par ProcWatch tant que
// la fenetre est ouverte).
pw.on("viewer.fichier", (d) => {
  if (!doc) return;
  if (d.etat === "modifie") {
    if (!modifie() && suivre) {
      recharger();
      bandeau("info", "Fichier rechargé : il a été modifié sur le disque.", 3000, "disque-info");
      return;
    }
    if (fichierChange === "modifie") return;
    fichierChange = "modifie";
    const b = bandeau("attention", "Le fichier a été modifié sur le disque.", 0, "disque");
    b.insertBefore(bouton("Recharger", recharger), b.lastChild);
    b.insertBefore(bouton("Garder ma version", () => {
      fermerBandeaux("disque");
      fichierChange = null;
    }), b.lastChild);
  } else if (d.etat === "supprime") {
    fichierChange = "supprime";
    bandeau("attention", "Le fichier n'existe plus sur le disque. Enregistrer le recréera.", 0, "disque");
  }
});

pw.on("viewer.erreur", (m) => bandeau("erreur", m));

// --------------------------------------------------------------- bandeaux

function bandeau(type, texte, duree, groupe) {
  const b = el("div", "bandeau " + type);
  b.setAttribute("role", type === "erreur" ? "alert" : "status");
  if (groupe) b.dataset.groupe = groupe;
  b.append(el("span", "texte", texte));
  const fermer = bouton("Fermer", () => b.remove(), { texte: "✕" });
  b.append(fermer);
  if (groupe) fermerBandeaux(groupe);
  $("#bandeaux").append(b);
  if (duree) setTimeout(() => b.remove(), duree);
  return b;
}

function fermerBandeaux(groupe) {
  for (const b of $$(`#bandeaux [data-groupe="${groupe}"]`)) b.remove();
}

// --------------------------------------------------------------- recherche

const champRecherche = $("#q");
let resultatsApercu = [];
let courantApercu = -1;

function cibleRecherche() {
  if (zone && !(doc.type === "markdown" && modeMd === "apercu")) return "zone";
  return "apercu";
}

function ouvrirRecherche(aller) {
  rechercheOuverte = true;
  $("#recherche").hidden = false;
  $("#aller-bloc").hidden = cibleRecherche() !== "zone";
  for (const b of $$(".b-chercher")) b.setAttribute("aria-pressed", "true");
  if (aller) {
    $("#aller").focus();
    $("#aller").select();
    return;
  }
  if (zone && cibleRecherche() === "zone" && !zone.simple) {
    const s = zone.saisie;
    const sel = s.value.slice(s.selectionStart, s.selectionEnd);
    if (sel && !sel.includes("\n")) champRecherche.value = sel;
  }
  champRecherche.focus();
  champRecherche.select();
  relancerRecherche();
}

function fermerRecherche() {
  if (!rechercheOuverte) return;
  rechercheOuverte = false;
  $("#recherche").hidden = true;
  for (const b of $$(".b-chercher")) b.setAttribute("aria-pressed", "false");
  if (zone) {
    zone.chercher("");
    if (!zone.simple) zone.saisie.focus();
  }
  effacerMarques();
}

function relancerRecherche() {
  const q = champRecherche.value;
  const casse = $("#casse").getAttribute("aria-pressed") === "true";
  let n;
  if (cibleRecherche() === "zone") {
    n = zone.chercher(q, casse);
  } else {
    n = marquerApercu(q, casse);
  }
  $("#compte").textContent = q ? (n ? `${nombre(n)} résultat${n > 1 ? "s" : ""}` : "Aucun résultat") : "";
}

function allerResultat(sens) {
  if (cibleRecherche() === "zone") {
    const k = zone.suivant(sens);
    if (k >= 0) $("#compte").textContent = `${nombre(k + 1)} sur ${nombre(zone.resultats.length)}`;
    return;
  }
  if (!resultatsApercu.length) return;
  if (courantApercu >= 0) resultatsApercu[courantApercu].classList.remove("courant");
  courantApercu = (courantApercu + sens + resultatsApercu.length) % resultatsApercu.length;
  const m = resultatsApercu[courantApercu];
  m.classList.add("courant");
  m.scrollIntoView({ block: "center" });
  $("#compte").textContent = `${nombre(courantApercu + 1)} sur ${nombre(resultatsApercu.length)}`;
}

function effacerMarques() {
  for (const m of $$("#apercu-article mark")) {
    m.replaceWith(document.createTextNode(m.textContent));
  }
  const a = $("#apercu-article");
  if (a) a.normalize();
  resultatsApercu = [];
  courantApercu = -1;
}

// marquerApercu surligne les occurrences dans le Markdown rendu.
function marquerApercu(q, casse) {
  effacerMarques();
  const a = $("#apercu-article");
  if (!q || !a) return 0;
  const cherche = casse ? q : q.toLowerCase();
  const marcheur = document.createTreeWalker(a, NodeFilter.SHOW_TEXT);
  const noeuds = [];
  while (marcheur.nextNode()) noeuds.push(marcheur.currentNode);
  for (const n of noeuds) {
    const t = casse ? n.nodeValue : n.nodeValue.toLowerCase();
    let p = t.indexOf(cherche);
    if (p < 0) continue;
    const frag = document.createDocumentFragment();
    let k = 0;
    while (p >= 0) {
      frag.append(n.nodeValue.slice(k, p));
      const m = el("mark", null, n.nodeValue.slice(p, p + q.length));
      frag.append(m);
      resultatsApercu.push(m);
      k = p + q.length;
      p = t.indexOf(cherche, k);
    }
    frag.append(n.nodeValue.slice(k));
    n.replaceWith(frag);
  }
  return resultatsApercu.length;
}

champRecherche.addEventListener("input", relancerRecherche);
champRecherche.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    allerResultat(e.shiftKey ? -1 : 1);
  } else if (e.key === "Escape") {
    e.preventDefault();
    fermerRecherche();
  }
});
$("#precedent").addEventListener("click", () => allerResultat(-1));
$("#suivant").addEventListener("click", () => allerResultat(1));
$("#fermer-recherche").addEventListener("click", fermerRecherche);
$("#casse").addEventListener("click", (e) => {
  const b = e.currentTarget;
  b.setAttribute("aria-pressed", String(b.getAttribute("aria-pressed") !== "true"));
  relancerRecherche();
});
$("#aller").addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    const n = Number($("#aller").value);
    if (n >= 1 && zone) zone.allerA(n, 1, 0);
  } else if (e.key === "Escape") {
    e.preventDefault();
    fermerRecherche();
  }
});

// --------------------------------------------------------------- clavier

document.addEventListener("keydown", (e) => {
  const ctrl = e.ctrlKey && !e.altKey;
  const k = e.key.toLowerCase();
  if (ctrl && k === "f") {
    e.preventDefault();
    ouvrirRecherche();
  } else if (ctrl && k === "g" && zone) {
    e.preventDefault();
    ouvrirRecherche(true);
  } else if (e.key === "F3") {
    e.preventDefault();
    if (!rechercheOuverte) ouvrirRecherche();
    else allerResultat(e.shiftKey ? -1 : 1);
  } else if (ctrl && k === "s") {
    e.preventDefault();
    enregistrer(false);
  } else if (ctrl && (k === "+" || k === "=")) {
    e.preventDefault();
    zoomer(1);
  } else if (ctrl && k === "-") {
    e.preventDefault();
    zoomer(-1);
  } else if (ctrl && k === "0") {
    e.preventDefault();
    zoomer(0);
  } else if (ctrl && k === "b" && zone && doc.type === "markdown" && !zone.lectureSeule) {
    e.preventDefault();
    zone.entourer("**", "**", "texte");
  } else if (ctrl && k === "i" && zone && doc.type === "markdown" && !zone.lectureSeule) {
    e.preventDefault();
    zone.entourer("*", "*", "texte");
  } else if (e.key === "Escape" && rechercheOuverte) {
    fermerRecherche();
  }
});

document.addEventListener("wheel", (e) => {
  if (e.ctrlKey) {
    e.preventDefault();
    zoomer(e.deltaY < 0 ? 1 : -1);
  }
}, { passive: false });

// --------------------------------------------------------------- barre d'etat

function majStatut() {
  const s = $("#statut");
  if (!s || !doc) return;
  s.replaceChildren();
  const add = (texte, classe) => s.append(el("span", classe, texte));
  const lecture = !zone || zone.lectureSeule;
  if (lecture && !(doc.type === "json" && modeJson === "brut")) add("Lecture seule");
  else add(doc.chemin, "mono");
  s.append(el("span", "espaceur"));
  if (zone && !zone.simple && !(doc.type === "markdown" && modeMd === "lecture")) {
    const c = zone.curseur();
    const ligne = doc.type === "json" && modeJson === "lisible" ? json.visibles[c.ligne - 1] + 1 : c.ligne;
    add(`Ligne ${nombre(ligne || 1)}, col ${nombre(c.colonne)}`);
  }
  add(`${doc.encodageLibelle} · ${doc.fdl}${doc.mixte ? " (mixtes)" : ""}`);
  const lignes = source ? source.split("\n").length - (source.endsWith("\n") ? 1 : 0) : 0;
  if (doc.type === "markdown" && dernierRendu) {
    const t = `${pluriel(lignes, "ligne", "lignes")} · ${pluriel(dernierRendu.mots, "mot", "mots")}`;
    add(modeMd === "lecture" ? `${t} · ~${dernierRendu.minutes} min de lecture` : t);
    if (modeMd === "divise" && reglages.mdSynchro) add("✓ Défilement synchronisé", "ok");
  } else if (doc.type === "nfo") {
    const colonnes = source.split("\n").reduce((m, l) => Math.max(m, l.length), 0);
    add(`${pluriel(lignes, "ligne", "lignes")} · ${pluriel(colonnes, "colonne", "colonnes")} · ${doc.tailleTexte}`);
  } else if (doc.type === "json") {
    add(`${doc.tailleTexte} · ${pluriel(lignes, "ligne", "lignes")}`);
    if (json.valide === true) add("✓ Vérifié à chaque frappe", "ok");
    else if (json.valide === false) add("✕ JSON invalide · vérifié à chaque frappe", "erreur");
  } else {
    add(`${pluriel(lignes, "ligne", "lignes")} · ${doc.tailleTexte}`);
  }
}

charger();
