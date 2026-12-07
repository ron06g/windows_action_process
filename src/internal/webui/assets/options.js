// Page d'options.
//
// La page garde deux jeux de valeurs : celles enregistrees (initial) et
// celles affichees (courant). Seuls les reglages qui different sont envoyes a
// l'enregistrement ; ProcWatch valide, ecrit la configuration et rend les
// valeurs a jour.
"use strict";

const $ = (s) => document.querySelector(s);
const $$ = (s) => Array.from(document.querySelectorAll(s));

// Onglet de chaque reglage, pour la pastille « modifie » des onglets.
const ONGLET = {
  demarrage: "general", clicGauche: "general", notifications: "general", notifDemarrage: "general",
  detection: "surveillance", intervalle: "surveillance", delaiInit: "surveillance",
  declencherSiPresent: "surveillance", masquerConsoles: "surveillance",
  niveauJournal: "avance", dureeMaxScript: "avance",
  idealist: "idealist", idealistFichiers: "idealist", idealistFermer: "idealist", idealistNotif: "idealist",
  raccourcis: "raccourcis", raccourcisListe: "raccourcis",
  visNumeros: "visionneuses", visRetour: "visionneuses", visPolice: "visionneuses", visTaille: "visionneuses",
  visRecharger: "visionneuses", mdOuverture: "visionneuses", mdSynchro: "visionneuses", jsonOuverture: "visionneuses",
  jsonPanneau: "visionneuses", jsonIndent: "visionneuses", txtEncodage: "visionneuses", nfoEncodage: "visionneuses",
  nfoSombre: "visionneuses",
};

// Bornes des champs numeriques, identiques a celles de ProcWatch.
const BORNES = {
  delaiInit: { min: 0, max: 3600, libelle: "Le délai d'initialisation" },
  dureeMaxScript: { min: 0, max: 86400, libelle: "La durée maximale d'un script" },
};

let initial = null;
let courant = null;
let enCours = false;
// Nom, source et existence des fichiers d'IdeaList, par chemin.
let infosFichiers = {};
// Etat d'enregistrement des raccourcis aupres de Windows, par identifiant.
let etatsRaccourcis = {};
// Raccourci en cours de creation ou de modification : null, ou
// { index (-1 pour un nouveau), brouillon, verdict }.
let edition = null;

function egal(a, b) {
  if (typeof a === "number" && typeof b === "number") {
    return Math.abs(a - b) < 1e-9;
  }
  if (Array.isArray(a) || Array.isArray(b)) {
    return JSON.stringify(a) === JSON.stringify(b);
  }
  return a === b;
}
const copie = (v) => JSON.parse(JSON.stringify(v));
const secondes = (s) => String(s).replace(".", ",") + " s";

function modifies() {
  return courant ? Object.keys(courant).filter((k) => !egal(courant[k], initial[k])) : [];
}

function invalides() {
  const erreurs = [];
  for (const [champ, b] of Object.entries(BORNES)) {
    const v = courant[champ];
    const ok = Number.isInteger(v) && v >= b.min && v <= b.max;
    document.getElementById(champ).setAttribute("aria-invalid", ok ? "false" : "true");
    if (!ok) {
      erreurs.push(`${b.libelle} doit être un nombre entier entre ${b.min} et ${b.max}.`);
    }
  }
  return erreurs;
}

// --------------------------------------------------------------- messages

function message(texte, classe) {
  const m = $("#message");
  m.textContent = texte;
  m.className = "message" + (classe ? " " + classe : "");
}

function afficherEtat(etat) {
  if (!etat) {
    return;
  }
  $("#etat-texte").textContent = etat.texte;
  $("#etat").className = "pastille" + (etat.etat === "ok" ? "" : " " + etat.etat);
}

function afficherDemarrage(statut) {
  if (!statut) {
    return;
  }
  const el = $("#demarrage-etat");
  el.textContent = statut.texte;
  el.className = "indicateur " + statut.etat;
  $("#demarrage-cle").textContent = statut.cle || "";
  $("#reinscrire").hidden = !statut.reparer;
}

// --------------------------------------------------------------- affichage

function afficher() {
  for (const r of $$("input[type=radio]")) {
    r.checked = courant[r.name] === r.value;
  }
  for (const el of $$("[data-champ]")) {
    const v = courant[el.dataset.champ];
    if (el.type === "checkbox") {
      el.checked = !!v;
    } else {
      // Un champ numerique en cours de frappe n'est pas reecrit (le curseur
      // sauterait) tant qu'il affiche deja la bonne valeur.
      const enFrappe = document.activeElement === el && el.type === "number" && egal(Number(el.value), v);
      if (!enFrappe) {
        el.value = Number.isNaN(v) ? "" : v;
      }
    }
  }

  // Le curseur couvre 0,5 a 5 s par pas de 0,5 s. Une valeur du fichier hors
  // de cette plage reste affichee telle quelle tant qu'on ne bouge pas le
  // curseur.
  const curseur = $("#intervalle");
  curseur.value = Math.min(10, Math.max(1, Math.round(courant.intervalle * 2)));
  $("#intervalle-valeur").textContent = secondes(courant.intervalle);
  const scrutation = courant.detection === "polling";
  curseur.disabled = !scrutation;
  $("#ligne-intervalle").classList.toggle("desactivee", !scrutation);

  afficherFichiers();
  afficherRaccourcis();
  majModifications();
}

// --------------------------------------------------------------- fichiers d'IdeaList

const ICONES = {
  monter: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 15l6-6 6 6"/></svg>',
  descendre: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>',
  retirer: '<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>',
  modifier: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/></svg>',
};

function element(balise, classe, texte) {
  const el = document.createElement(balise);
  if (classe) {
    el.className = classe;
  }
  if (texte !== undefined) {
    el.textContent = texte;
  }
  return el;
}

function boutonIcone(icone, libelle, inactif, action, classe) {
  const b = element("button", "icone" + (classe ? " " + classe : ""));
  b.type = "button";
  b.innerHTML = ICONES[icone];
  b.setAttribute("aria-label", libelle);
  b.title = libelle;
  b.disabled = inactif;
  b.addEventListener("click", action);
  return b;
}

const nomDeFichier = (chemin) => chemin.split(/[\\/]/).pop().replace(/\.(md|markdown)$/i, "");

function afficherFichiers() {
  const liste = $("#liste-fichiers");
  liste.replaceChildren();
  const fichiers = courant.idealistFichiers || [];
  if (fichiers.length === 0) {
    liste.append(element("div", "vide", "Aucun fichier : ajoutez-en un pour commencer."));
    return;
  }
  fichiers.forEach((chemin, i) => {
    const info = infosFichiers[chemin] || {};
    const ligne = element("div", "ligne");
    const textes = element("span", "textes");
    textes.append(element("span", "titre", info.nom || nomDeFichier(chemin)), element("code", "chemin copiable", chemin));
    ligne.append(textes);
    if (info.existe === false) {
      ligne.append(element("span", "aide", "Créé à la première idée"));
    }
    ligne.append(
      element("span", "source", info.source || "Fichier local"),
      boutonIcone("monter", "Monter", i === 0, () => deplacerFichier(i, -1)),
      boutonIcone("descendre", "Descendre", i === fichiers.length - 1, () => deplacerFichier(i, 1)),
      boutonIcone("retirer", "Retirer de la liste (le fichier n'est pas supprimé)", false, () => retirerFichier(i), "supprimer"),
    );
    liste.append(ligne);
  });
}

function deplacerFichier(i, sens) {
  const f = [...courant.idealistFichiers];
  [f[i], f[i + sens]] = [f[i + sens], f[i]];
  courant.idealistFichiers = f;
  afficher();
}

function retirerFichier(i) {
  courant.idealistFichiers = courant.idealistFichiers.filter((_, k) => k !== i);
  afficher();
}

$("#ajouter-fichier").addEventListener("click", () => {
  pw.call("options.choisirFichier").catch((err) => message(err.message, "erreur"));
});

// Fichier choisi dans la boite de dialogue de Windows.
pw.on("options.fichierChoisi", (info) => {
  if (!courant) {
    return;
  }
  infosFichiers[info.chemin] = info;
  const deja = courant.idealistFichiers.some((c) => c.toLowerCase() === info.chemin.toLowerCase());
  if (deja) {
    message("Ce fichier figure déjà dans la liste.", "attention");
    return;
  }
  courant.idealistFichiers = [...courant.idealistFichiers, info.chemin];
  afficher();
});

// --------------------------------------------------------------- visionneuses

for (const b of $$(".sous-onglets [data-categorie]")) {
  b.addEventListener("click", () => {
    for (const autre of $$(".sous-onglets [data-categorie]")) {
      const actif = autre === b;
      autre.setAttribute("aria-pressed", String(actif));
      document.getElementById(autre.dataset.categorie).hidden = !actif;
    }
  });
}

const GROUPES = {
  md: { exts: ".md", aide: "ProcWatch est proposé dans « Ouvrir avec ». Windows fait confirmer le choix par défaut." },
  json: { exts: ".json", aide: "ProcWatch est proposé dans « Ouvrir avec ». Windows fait confirmer le choix par défaut." },
  txt: { exts: ".txt", aide: "Proposé dans « Ouvrir avec » ; le Bloc-notes reste disponible." },
  nfo: { exts: ".nfo", aide: "Windows associe souvent les .nfo aux informations système." },
};
let associations = {};

// Les associations s'ecrivent dans le registre a la demande, pas a
// l'enregistrement des options : ce sont des actions immediates.
function afficherAssociations() {
  for (const ligne of $$(".association")) {
    const g = ligne.dataset.groupe;
    const etat = associations[g] || {};
    ligne.replaceChildren();
    const textes = element("span", "textes");
    textes.append(element("span", "titre", `Ouvrir les ${GROUPES[g].exts} avec ProcWatch`),
      element("span", "aide", etat.proposee && !etat.defaut ? "Déjà proposé dans « Ouvrir avec »." : GROUPES[g].aide));
    ligne.append(textes);
    if (etat.defaut) {
      ligne.append(element("span", "defaut", "✓ Par défaut"));
    } else {
      const b = element("button", "bouton", "Définir par défaut…");
      b.type = "button";
      b.addEventListener("click", () => changerAssociation(g, "defaut"));
      ligne.append(b);
    }
  }
  const aucune = !Object.values(associations).some((e) => e.proposee || e.defaut);
  $("#retirer-associations").disabled = aucune;
  $("#associations-etat").textContent = aucune
    ? "ProcWatch ne figure dans « Ouvrir avec » pour aucun type de fichier."
    : "Retire les inscriptions faites depuis l'onglet Visionneuses (types de fichiers, Ouvrir avec).";
}

async function changerAssociation(groupe, action) {
  try {
    const r = await pw.call("options.association", { groupe, action });
    associations = r.associations;
    afficherAssociations();
    message(r.message, "ok");
  } catch (err) {
    message(err.message, "erreur");
  }
}

$("#retirer-associations").addEventListener("click", () => changerAssociation("", "retirer"));

// --------------------------------------------------------------- raccourcis clavier

const TYPES = { run: "Exécution", type: "Saisie", action: "ProcWatch" };
const ACTIONS = {
  idealist: "Ouvrir ou fermer IdeaList",
  options: "Ouvrir les options",
  main_window: "Ouvrir la fenêtre principale",
  toggle_monitoring: "Suspendre ou reprendre la surveillance",
};
// Ordre des champs d'un raccourci, celui de ProcWatch : la comparaison des
// listes (egal) passe par JSON.stringify, sensible a l'ordre des cles.
const CHAMPS = ["id", "touches", "libelle", "type", "commande", "texte", "methode", "action", "actif"];

// nettoyer rend un raccourci aux champs ordonnes, sans les valeurs devenues
// sans objet pour son type (ProcWatch les retire du fichier).
function nettoyer(r) {
  const o = {};
  for (const k of CHAMPS) {
    o[k] = r[k] === undefined ? "" : r[k];
  }
  o.actif = !!r.actif;
  if (o.type !== "run") o.commande = "";
  if (o.type !== "type") o.texte = "";
  if (o.type !== "action") o.action = "";
  if (o.type !== "type" || !o.methode) o.methode = "keystrokes";
  return o;
}

// decouper separe les touches d'un libelle ; la touche « + » elle-meme
// donne « Ctrl+Maj++ ».
function decouper(libelle) {
  const parts = libelle.split("+");
  const out = [];
  parts.forEach((p, i) => {
    if (p !== "") {
      out.push(p);
    } else if (i === parts.length - 1 && i > 0 && parts[i - 1] === "") {
      out.push("+");
    }
  });
  return out;
}

function touchesEl(libelle) {
  const el = element("span", "touches");
  el.append(...decouper(libelle).map((t) => element("kbd", null, t)));
  return el;
}

function resumeAction(r) {
  switch (r.type) {
    case "run":
      return element("span", "mono", r.commande);
    case "type":
      return element("span", null, r.texte.replace(/\r?\n/g, " ⏎ "));
    default:
      return element("span", null, ACTIONS[r.action] || r.action);
  }
}

function afficherRaccourcis() {
  const liste = $("#liste-raccourcis");
  liste.replaceChildren();
  const items = courant.raccourcisListe || [];
  if (items.length === 0) {
    if (!edition) {
      liste.append(element("div", "vide", "Aucun raccourci : ajoutez-en un pour commencer."));
    }
    return;
  }
  const entete = element("div", "rk entete");
  for (const t of ["Touches", "Type", "Action", "Actif", "", ""]) {
    entete.append(element("span", null, t));
  }
  liste.append(entete);

  items.forEach((r, i) => {
    const ligne = element("div", "rk");
    ligne.classList.toggle("desactivee", !courant.raccourcis);
    ligne.classList.toggle("en-edition", !!edition && edition.index === i);

    const resume = element("span", "resume");
    resume.append(resumeAction(r));
    resume.firstChild.title = resume.firstChild.textContent;
    // L'erreur d'enregistrement ne vaut que pour le raccourci tel qu'il a
    // ete enregistre.
    const etat = etatsRaccourcis[r.id];
    const enregistre = (initial.raccourcisListe || []).some((x) => x.id === r.id && x.touches === r.touches && x.actif);
    if (etat && etat.etat === "erreur" && r.actif && courant.raccourcis && enregistre) {
      resume.append(element("span", "aide erreur", "✕ " + etat.texte.charAt(0).toUpperCase() + etat.texte.slice(1)));
    }

    const actif = document.createElement("input");
    actif.type = "checkbox";
    actif.className = "interrupteur";
    actif.checked = r.actif;
    actif.setAttribute("aria-label", "Activer ce raccourci");
    actif.addEventListener("change", () => {
      courant.raccourcisListe = courant.raccourcisListe.map((x, k) => (k === i ? { ...x, actif: actif.checked } : x));
      afficher();
    });

    ligne.append(
      touchesEl(r.libelle || r.touches),
      element("span", "puce " + r.type, TYPES[r.type] || r.type),
      resume,
      actif,
      boutonIcone("modifier", "Modifier", false, () => ouvrirEditeur(i)),
      boutonIcone("retirer", "Supprimer", false, () => supprimerRaccourci(i), "supprimer"),
    );
    liste.append(ligne);
  });
}

function supprimerRaccourci(i) {
  if (edition && edition.index === i) {
    fermerEditeur();
  } else if (edition && edition.index > i) {
    edition.index--;
  }
  courant.raccourcisListe = courant.raccourcisListe.filter((_, k) => k !== i);
  afficher();
}

function nouvelId() {
  let max = 0;
  for (const r of [...(initial.raccourcisListe || []), ...courant.raccourcisListe]) {
    const m = /^hk-(\d+)$/i.exec(r.id);
    if (m) {
      max = Math.max(max, Number(m[1]));
    }
  }
  return "hk-" + String(max + 1).padStart(3, "0");
}

// ---- editeur

function ouvrirEditeur(index) {
  const source = index >= 0 ? courant.raccourcisListe[index] : { type: "type", methode: "keystrokes", action: "idealist", actif: true };
  edition = { index, brouillon: nettoyer(source), verdict: null };
  // Les champs sans objet gardent une valeur par defaut utile si l'on
  // change de type en cours d'edition.
  edition.brouillon.methode = source.methode || "keystrokes";
  edition.brouillon.action = source.action || "idealist";

  $("#ed-commande").value = edition.brouillon.commande;
  $("#ed-texte").value = edition.brouillon.texte;
  $("#ed-methode").value = edition.brouillon.methode;
  $("#ed-action").value = edition.brouillon.action;
  $("#editeur-erreur").textContent = "";
  $("#editeur").hidden = false;
  afficherEditeur();
  afficher();
  $("#editeur").scrollIntoView({ block: "nearest" });
  // Nouveau raccourci : on commence par la combinaison.
  if (index < 0) {
    $("#capture").focus();
  }
}

function fermerEditeur() {
  edition = null;
  $("#editeur").hidden = true;
  if (document.activeElement === $("#capture")) {
    $("#capture").blur();
  }
}

function afficherEditeur() {
  if (!edition) {
    return;
  }
  const type = edition.brouillon.type;
  for (const b of $$(".segments [data-type]")) {
    const choisi = b.dataset.type === type;
    b.setAttribute("aria-checked", String(choisi));
    b.tabIndex = choisi ? 0 : -1;
  }
  for (const el of $$("#editeur [data-pour]")) {
    el.hidden = el.dataset.pour !== type;
  }
  afficherCapture();
}

function erreurEditeur(texte) {
  $("#editeur-erreur").textContent = texte;
  return false;
}

// doublon cherche un autre raccourci qui utilise deja la combinaison.
function doublon(touches) {
  return courant.raccourcisListe.find((r, i) => i !== edition.index && r.touches.toLowerCase() === touches.toLowerCase());
}

function validerEditeur() {
  const b = edition.brouillon;
  b.commande = $("#ed-commande").value.trim();
  b.texte = $("#ed-texte").value;
  b.methode = $("#ed-methode").value;
  b.action = $("#ed-action").value;

  if (!b.touches) {
    return erreurEditeur("Cliquez dans le champ Touches puis appuyez sur la combinaison voulue.");
  }
  if (edition.verdict && edition.verdict.etat === "erreur") {
    return erreurEditeur("Cette combinaison n'est pas utilisable : choisissez-en une autre.");
  }
  const autre = doublon(b.touches);
  if (autre && autre.actif && b.actif) {
    return erreurEditeur("Un autre raccourci actif utilise déjà cette combinaison.");
  }
  if (b.type === "run" && !b.commande) {
    $("#ed-commande").focus();
    return erreurEditeur("Indiquez la commande à lancer.");
  }
  if (b.type === "type" && !b.texte) {
    $("#ed-texte").focus();
    return erreurEditeur("Indiquez le texte à saisir.");
  }

  const r = nettoyer(b);
  if (!r.id) {
    r.id = nouvelId();
  }
  const liste = [...courant.raccourcisListe];
  if (edition.index >= 0) {
    liste[edition.index] = r;
  } else {
    liste.push(r);
  }
  courant.raccourcisListe = liste;
  fermerEditeur();
  afficher();
  return true;
}

$("#ajouter-raccourci").addEventListener("click", () => {
  if (edition && edition.index < 0) {
    $("#capture").focus();
    return;
  }
  ouvrirEditeur(-1);
});
$("#ed-annuler").addEventListener("click", () => {
  fermerEditeur();
  afficher();
});
$("#ed-valider").addEventListener("click", validerEditeur);
$("#ed-commande").addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    validerEditeur();
  }
});
for (const champ of ["#ed-commande", "#ed-texte", "#ed-methode", "#ed-action"]) {
  $(champ).addEventListener("input", () => erreurEditeur(""));
}

$(".segments").addEventListener("click", (e) => {
  const b = e.target.closest("[data-type]");
  if (b && edition) {
    edition.brouillon.type = b.dataset.type;
    erreurEditeur("");
    afficherEditeur();
  }
});
$(".segments").addEventListener("keydown", (e) => {
  if (!edition || (e.key !== "ArrowLeft" && e.key !== "ArrowRight")) {
    return;
  }
  const types = Object.keys(TYPES);
  const i = types.indexOf(edition.brouillon.type);
  edition.brouillon.type = types[(i + (e.key === "ArrowRight" ? 1 : types.length - 1)) % types.length];
  afficherEditeur();
  $(`.segments [data-type="${edition.brouillon.type}"]`).focus();
  e.preventDefault();
});

for (const b of $$("button.variable")) {
  b.addEventListener("click", () => {
    const zone = $("#ed-texte");
    zone.setRangeText(b.dataset.variable, zone.selectionStart, zone.selectionEnd, "end");
    zone.focus();
    erreurEditeur("");
  });
}

// ---- saisie de la combinaison
//
// La page envoie les modificateurs tels que Windows les voit (AltGr vaut
// Ctrl+Alt) et le code de touche virtuelle de l'evenement ; ProcWatch rend la
// forme canonique, le nom de la touche et le verdict. Le libelle affiche
// reprend ce que l'utilisateur a tape : « Ctrl+Win+AltGr+@ ».

const capture = $("#capture");
// Modificateurs physiquement enfonces (code -> instant), pour distinguer un
// vrai Ctrl de celui que Windows simule avec AltGr.
const physiques = new Map();
// Modificateurs enfonces avant la touche principale, pour l'apercu.
let apercu = null;
let essai = 0;

function noterTouche(e) {
  if (e.type === "keyup") {
    physiques.delete(e.code);
    return;
  }
  if (e.repeat) {
    return;
  }
  // AltGr est precede d'un Ctrl gauche fictif, emis au meme instant.
  if (e.code === "AltRight" && e.key === "AltGraph") {
    const t = physiques.get("ControlLeft");
    if (t !== undefined && Math.abs(e.timeStamp - t) < 50) {
      physiques.delete("ControlLeft");
    }
  }
  physiques.set(e.code, e.timeStamp);
}

function modificateursDe(e) {
  const altgr = e.getModifierState("AltGraph");
  const ctrlPhysique = physiques.has("ControlLeft") || physiques.has("ControlRight");
  const libelles = [];
  if (altgr ? ctrlPhysique : e.ctrlKey) libelles.push("Ctrl");
  if (e.metaKey) libelles.push("Win");
  if (altgr) libelles.push("AltGr");
  else if (e.altKey) libelles.push("Alt");
  if (e.shiftKey) libelles.push("Maj");
  return { ctrl: e.ctrlKey || altgr, alt: e.altKey || altgr, shift: e.shiftKey, win: e.metaKey, libelles };
}

const MODIFICATEURS = new Set(["Control", "Alt", "AltGraph", "Shift", "Meta", "OS"]);

function afficherCapture() {
  if (!edition) {
    return;
  }
  const enSaisie = document.activeElement === capture;
  capture.replaceChildren();
  if (enSaisie && apercu && apercu.length) {
    capture.append(touchesEl(apercu.join("+")), element("span", "attente", "+ …"));
  } else if (edition.brouillon.libelle) {
    capture.append(touchesEl(edition.brouillon.libelle));
  } else {
    capture.append(element("span", "indication", enSaisie ? "Appuyez sur la combinaison…" : "Cliquez ici puis appuyez sur la combinaison"));
  }
  const v = $("#verdict");
  const verdict = edition.verdict;
  v.textContent = verdict ? verdict.texte : "";
  v.className = "verdict" + (verdict ? " " + verdict.etat : "");
}

capture.addEventListener("focus", () => {
  physiques.clear();
  apercu = null;
  // Un raccourci existant doit parvenir a la page au lieu de se declencher.
  pw.call("raccourcis.suspendre", true).catch(() => {});
  afficherCapture();
});

capture.addEventListener("blur", () => {
  physiques.clear();
  apercu = null;
  pw.call("raccourcis.suspendre", false).catch(() => {});
  afficherCapture();
});

// Fenetre quittee pendant la saisie : les raccourcis ne doivent pas rester
// suspendus tant qu'elle est en arriere-plan.
window.addEventListener("blur", () => {
  if (document.activeElement === capture) {
    capture.blur();
  }
});

capture.addEventListener("keyup", (e) => {
  e.preventDefault();
  e.stopPropagation();
  noterTouche(e);
  if (apercu) {
    apercu = modificateursDe(e).libelles;
    afficherCapture();
  }
});

capture.addEventListener("keydown", (e) => {
  // Ctrl+S et les autres raccourcis de la page ne s'appliquent pas ici.
  e.stopPropagation();
  noterTouche(e);
  const seul = !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey;
  // Tab et Maj+Tab quittent le champ (Maj seule ne ferait pas un raccourci).
  if (e.key === "Tab" && !e.ctrlKey && !e.altKey && !e.metaKey) {
    return;
  }
  e.preventDefault();
  if (!edition || e.repeat) {
    return;
  }
  const m = modificateursDe(e);
  if (MODIFICATEURS.has(e.key)) {
    apercu = m.libelles;
    afficherCapture();
    return;
  }
  if (seul && e.key === "Escape") {
    capture.blur();
    return;
  }
  if (seul && (e.key === "Backspace" || e.key === "Delete")) {
    edition.brouillon.touches = "";
    edition.brouillon.libelle = "";
    edition.verdict = null;
    afficherCapture();
    return;
  }
  // 229 : touche en cours de composition par un editeur de saisie (IME).
  // 0xE8 : touche neutre que ProcWatch injecte pour qu'un Win ou un Alt
  // relache n'ouvre ni le menu Demarrer ni une barre de menus.
  if (!e.keyCode || e.keyCode === 229 || e.keyCode === 0xe8) {
    return;
  }

  const caractere = [...e.key].length === 1 && e.key.trim() !== "" ? e.key.toUpperCase() : null;
  essayer(m, e.keyCode, caractere);
});

// Combinaisons Win+chiffre : l'Explorateur les avale avant la page ;
// ProcWatch les intercepte pendant la saisie et les transmet ici.
pw.on("raccourcis.touche", (k) => {
  if (!edition || document.activeElement !== capture) {
    return;
  }
  essayer(k, k.vk, k.caractere ? k.caractere.toUpperCase() : null);
});

// essayer fait verifier une combinaison par ProcWatch puis l'affiche avec son
// verdict. m porte les modificateurs vus par Windows (ctrl, alt, shift, win)
// et les libelles tels que tapes.
function essayer(m, vk, caractere) {
  apercu = null;
  const numero = ++essai;
  edition.verdict = { etat: "encours", texte: "Vérification…" };
  afficherCapture();
  erreurEditeur("");
  pw.call("raccourcis.tester", { ctrl: m.ctrl, alt: m.alt, shift: m.shift, win: m.win, vk })
    .then((r) => {
      if (numero !== essai || !edition) {
        return;
      }
      edition.brouillon.touches = r.touches;
      edition.brouillon.libelle = [...m.libelles, caractere || r.touche].join("+");
      const autre = doublon(r.touches);
      if (!r.libre) {
        edition.verdict = { etat: "erreur", texte: "✕ " + r.message };
      } else if (autre) {
        edition.verdict = autre.actif
          ? { etat: "erreur", texte: "✕ Déjà attribuée à un autre raccourci" }
          : { etat: "attention", texte: "Déjà attribuée à un raccourci désactivé" };
      } else if (r.avertissement) {
        edition.verdict = { etat: "attention", texte: "✓ Disponible, mais " + r.avertissement.charAt(0).toLowerCase() + r.avertissement.slice(1) };
      } else {
        edition.verdict = { etat: "ok", texte: "✓ Combinaison libre" };
      }
      afficherCapture();
    })
    .catch((err) => {
      if (numero === essai && edition) {
        edition.verdict = { etat: "erreur", texte: "✕ " + err.message };
        afficherCapture();
      }
    });
}

function majModifications() {
  const liste = modifies();
  const onglets = new Set(liste.map((k) => ONGLET[k]));
  if (edition) {
    onglets.add("raccourcis");
  }
  for (const b of $$(".onglets [role=tab]")) {
    b.querySelector(".marque-modif").classList.toggle("visible", onglets.has(b.dataset.onglet));
  }

  const erreurs = invalides();
  const enAttente = liste.length > 0 || !!edition;
  $("#enregistrer").disabled = enCours || !enAttente || erreurs.length > 0;
  $("#annuler").disabled = enCours || !enAttente;
  pw.modifie(enAttente);

  if (enCours) {
    return;
  }
  if (erreurs.length) {
    message(erreurs[0], "erreur");
  } else if (enAttente) {
    const textes = [];
    if (liste.length) {
      textes.push(liste.length === 1 ? "1 modification non enregistrée" : `${liste.length} modifications non enregistrées`);
    }
    if (edition) {
      textes.push(edition.index < 0 ? "1 raccourci en cours de création" : "1 raccourci en cours de modification");
    }
    message(textes.join(" · "), "modifie");
  } else {
    message("Aucune modification en attente");
  }
}

// --------------------------------------------------------------- onglets

function choisirOnglet(nom, focus) {
  for (const b of $$(".onglets [role=tab]")) {
    const actif = b.dataset.onglet === nom;
    b.setAttribute("aria-selected", String(actif));
    b.tabIndex = actif ? 0 : -1;
    document.getElementById(b.dataset.onglet).hidden = !actif;
    if (actif && focus) {
      b.focus();
    }
  }
}

$(".onglets").addEventListener("click", (e) => {
  const b = e.target.closest("[role=tab]");
  if (b) {
    choisirOnglet(b.dataset.onglet);
  }
});

$(".onglets").addEventListener("keydown", (e) => {
  if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") {
    return;
  }
  const onglets = $$(".onglets [role=tab]");
  const i = onglets.findIndex((b) => b.getAttribute("aria-selected") === "true");
  const j = (i + (e.key === "ArrowRight" ? 1 : onglets.length - 1)) % onglets.length;
  choisirOnglet(onglets[j].dataset.onglet, true);
  e.preventDefault();
});

// --------------------------------------------------------------- saisie

document.addEventListener("change", (e) => {
  const el = e.target;
  if (!courant) {
    return;
  }
  if (el.type === "radio") {
    courant[el.name] = el.value;
  } else if (el.dataset.champ) {
    lireChamp(el);
  } else {
    return;
  }
  afficher();
});

document.addEventListener("input", (e) => {
  const el = e.target;
  if (!courant) {
    return;
  }
  if (el.id === "intervalle") {
    courant.intervalle = Number(el.value) / 2;
    $("#intervalle-valeur").textContent = secondes(courant.intervalle);
    majModifications();
  } else if (el.type === "number" && el.dataset.champ) {
    lireChamp(el);
    majModifications();
  }
});

function lireChamp(el) {
  const k = el.dataset.champ;
  if (el.type === "checkbox") {
    courant[k] = el.checked;
  } else if (el.type === "number" || el.hasAttribute("data-nombre")) {
    courant[k] = el.value.trim() === "" ? NaN : Number(el.value);
  } else {
    courant[k] = el.value;
  }
}

// --------------------------------------------------------------- actions

async function enregistrer() {
  // Un raccourci en cours d'edition est valide avec le reste ; s'il est
  // incomplet, rien n'est enregistre et l'editeur dit pourquoi.
  if (edition && !enCours && !validerEditeur()) {
    choisirOnglet("raccourcis");
    message($("#editeur-erreur").textContent, "erreur");
    return;
  }
  const liste = modifies();
  if (enCours || liste.length === 0 || invalides().length) {
    return;
  }
  const patch = {};
  for (const k of liste) {
    patch[k] = courant[k];
  }

  enCours = true;
  majModifications();
  message("Enregistrement…", "encours");
  try {
    const r = await pw.call("options.enregistrer", patch);
    initial = r.valeurs;
    courant = copie(r.valeurs);
    enCours = false;
    afficher();
    afficherDemarrage(r.demarrage);
    if (r.demarrage && r.demarrage.etat === "attente") {
      message("Options enregistrées. Validez l'invite Windows pour le démarrage de toutes les sessions.", "encours");
    } else {
      message("✓ Options enregistrées", "ok");
    }
  } catch (err) {
    enCours = false;
    majModifications();
    message(err.message, "erreur");
  }
}

function annuler() {
  fermerEditeur();
  courant = copie(initial);
  afficher();
}

$("#enregistrer").addEventListener("click", enregistrer);
$("#annuler").addEventListener("click", annuler);

document.addEventListener("keydown", (e) => {
  if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "s") {
    e.preventDefault();
    enregistrer();
  }
});

$("#reinscrire").addEventListener("click", async () => {
  try {
    const r = await pw.call("options.reinscrire");
    afficherDemarrage(r.demarrage);
  } catch (err) {
    message(err.message, "erreur");
  }
});

for (const b of $$("[data-ouvrir]")) {
  b.addEventListener("click", () => {
    pw.call("options.ouvrir", { quoi: b.dataset.ouvrir }).catch((err) => message(err.message, "erreur"));
  });
}

// --------------------------------------------------------------- evenements de ProcWatch

pw.on("options.etat", afficherEtat);
pw.on("options.message", (m) => message(m.texte, m.etat));
pw.on("options.onglet", (nom) => choisirOnglet(nom));

// Etat d'enregistrement des raccourcis, connu apres chaque application de la
// configuration (et a la fin de chaque saisie de combinaison).
pw.on("options.raccourcisEtat", (etats) => {
  etatsRaccourcis = etats || {};
  if (courant) {
    afficherRaccourcis();
  }
});

// Resultat d'une elevation (invite UAC) pour le demarrage de toutes les
// sessions, connu apres coup.
pw.on("options.demarrage", (d) => {
  afficherDemarrage(d.statut);
  if (d.valeur && initial) {
    const suivait = egal(courant.demarrage, initial.demarrage);
    initial.demarrage = d.valeur;
    if (suivait) {
      courant.demarrage = d.valeur;
    }
    afficher();
  }
  if (d.statut.etat === "ok") {
    message("✓ Démarrage automatique mis à jour", "ok");
  } else if (d.statut.etat !== "neutre") {
    message(d.statut.texte, d.statut.etat);
  }
});

// Configuration modifiee ailleurs (fenetre principale, rechargement du
// fichier). Un reglage que l'utilisateur n'a pas touche suit la nouvelle
// valeur ; un reglage qu'il est en train de modifier garde sa saisie. Sans
// cette distinction, enregistrer annulerait en silence le changement venu
// d'ailleurs.
pw.on("options.configuration", (valeurs) => {
  if (!initial) {
    return;
  }
  // Le demarrage automatique vit dans le registre, pas dans la
  // configuration : il n'est pas concerne.
  delete valeurs.demarrage;
  let conflit = false;
  for (const k of Object.keys(valeurs)) {
    if (egal(valeurs[k], initial[k])) {
      continue;
    }
    if (egal(courant[k], initial[k])) {
      courant[k] = valeurs[k];
    } else {
      conflit = true;
    }
    initial[k] = valeurs[k];
  }
  afficher();
  if (conflit) {
    message("Un réglage que vous modifiez a aussi changé ailleurs : votre saisie est conservée.", "attention");
  }
});

// --------------------------------------------------------------- chargement

async function charger() {
  try {
    const r = await pw.call("options.lire");
    $("#version").textContent = "Options — " + r.info.version;
    $("#chemin-configuration").textContent = r.info.configuration;
    $("#chemin-journal").textContent = r.info.journal || "Journal désactivé";
    document.querySelector("[data-ouvrir=journal]").disabled = !r.info.journal;
    $("#chemin-cache").textContent = r.info.cache;
    $("#runtime").textContent = r.info.runtime;
    infosFichiers = r.fichiers || {};
    etatsRaccourcis = r.raccourcisEtat || {};
    associations = r.associations || {};
    afficherAssociations();
    initial = r.valeurs;
    courant = copie(r.valeurs);
    afficher();
    // Ouverture directe sur un onglet (options.html#idealist).
    const onglet = location.hash.slice(1);
    if (onglet && document.getElementById(onglet)) {
      choisirOnglet(onglet);
    }
    afficherDemarrage(r.demarrage);
    afficherEtat(r.etat);
  } catch (err) {
    message("Lecture des options impossible : " + err.message, "erreur");
  }
}

charger();
