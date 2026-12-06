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
  demarrage: "general", clicGauche: "general", notifications: "general",
  detection: "surveillance", intervalle: "surveillance", delaiInit: "surveillance",
  declencherSiPresent: "surveillance", masquerConsoles: "surveillance",
  niveauJournal: "avance", dureeMaxScript: "avance",
};

// Bornes des champs numeriques, identiques a celles de ProcWatch.
const BORNES = {
  delaiInit: { min: 0, max: 3600, libelle: "Le délai d'initialisation" },
  dureeMaxScript: { min: 0, max: 86400, libelle: "La durée maximale d'un script" },
};

let initial = null;
let courant = null;
let enCours = false;

const egal = (a, b) => (typeof a === "number" && typeof b === "number" ? Math.abs(a - b) < 1e-9 : a === b);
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

  majModifications();
}

function majModifications() {
  const liste = modifies();
  const onglets = new Set(liste.map((k) => ONGLET[k]));
  for (const b of $$(".onglets [role=tab]")) {
    b.querySelector(".marque-modif").classList.toggle("visible", onglets.has(b.dataset.onglet));
  }

  const erreurs = invalides();
  $("#enregistrer").disabled = enCours || liste.length === 0 || erreurs.length > 0;
  $("#annuler").disabled = enCours || liste.length === 0;
  pw.modifie(liste.length > 0);

  if (enCours) {
    return;
  }
  if (erreurs.length) {
    message(erreurs[0], "erreur");
  } else if (liste.length) {
    message(liste.length === 1 ? "1 modification non enregistrée" : `${liste.length} modifications non enregistrées`, "modifie");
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
  } else if (el.type === "number") {
    courant[k] = el.value.trim() === "" ? NaN : Number(el.value);
  } else {
    courant[k] = el.value;
  }
}

// --------------------------------------------------------------- actions

async function enregistrer() {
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
    initial = r.valeurs;
    courant = copie(r.valeurs);
    afficher();
    afficherDemarrage(r.demarrage);
    afficherEtat(r.etat);
  } catch (err) {
    message("Lecture des options impossible : " + err.message, "erreur");
  }
}

charger();
