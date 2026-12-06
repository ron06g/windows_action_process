// IdeaList : listes d'idees, un onglet par fichier .md.
//
// La page affiche ce que ProcWatch lui envoie et lui transmet chaque
// modification sous forme d'operation. ProcWatch l'applique au fichier,
// l'enregistre et renvoie l'onglet a jour, qui fait foi. Une operation
// designe son idee par son rang, son texte et ceux de ses parents : si le
// fichier a change ailleurs entre-temps, ProcWatch la retrouve.
"use strict";

const $ = (s) => document.querySelector(s);
const DECALAGE = 22; // pixels par niveau, comme dans la feuille de style

let onglets = [];
let actif = 0;
let edition = null; // { index } ou { nouvelle: true, niveau }
let glisse = null; // glisser-deposer en cours
let enAttente = []; // onglets recus pendant une saisie, appliques ensuite
let annulable = null; // derniere suppression : { chemin, idees, avant }
let minuterieAnnulation = 0;
let minuterieBandeau = 0;
let fileOps = Promise.resolve();

const onglet = () => onglets[actif];
const idees = () => (onglet() ? onglet().idees : []);

// --------------------------------------------------------------- references

function cheminDe(i) {
  const l = idees();
  const p = [];
  let niveau = l[i].niveau;
  for (let j = i - 1; j >= 0 && niveau > 0; j--) {
    if (l[j].niveau < niveau) {
      p.unshift(l[j].texte);
      niveau = l[j].niveau;
    }
  }
  return p;
}

const ref = (i) => ({ index: i, texte: idees()[i].texte, chemin: cheminDe(i) });

function finSousListe(i) {
  const l = idees();
  let j = i + 1;
  while (j < l.length && l[j].niveau > l[i].niveau) {
    j++;
  }
  return j;
}

// --------------------------------------------------------------- operations

// Les operations partent une par une, dans l'ordre : chacune s'applique au
// resultat de la precedente.
function envoyer(op, cible) {
  const o = cible || onglet();
  if (!o) {
    return Promise.resolve(null);
  }
  const chemin = o.chemin;
  const p = fileOps
    .then(() => pw.call("idealist.operation", { chemin, op }))
    .then((r) => {
      appliquerOnglet(r.onglet);
      if (r.erreur) {
        bandeau(r.erreur, "", 6000);
        return null;
      }
      if (r.rejoue) {
        bandeau("Le fichier avait changé ailleurs : modification appliquée à sa dernière version.", "info", 5000);
      }
      return r;
    })
    .catch((err) => {
      bandeau(err.message, "erreur", 6000);
      return null;
    });
  fileOps = p.then(() => {});
  return p;
}

function appliquerOnglet(t) {
  const k = onglets.findIndex((o) => o.chemin === t.chemin);
  if (k < 0) {
    return;
  }
  onglets[k] = t;
  afficher();
}

// --------------------------------------------------------------- affichage

const ICONES = {
  poignee: '<svg viewBox="0 0 10 16" fill="currentColor" aria-hidden="true"><circle cx="2.5" cy="3" r="1.5"/><circle cx="7.5" cy="3" r="1.5"/><circle cx="2.5" cy="8" r="1.5"/><circle cx="7.5" cy="8" r="1.5"/><circle cx="2.5" cy="13" r="1.5"/><circle cx="7.5" cy="13" r="1.5"/></svg>',
  croix: '<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
  nuage: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M7 18h10a4 4 0 0 0 .6-7.95A6 6 0 0 0 6.2 9.1 4.5 4.5 0 0 0 7 18z"/></svg>',
  plus: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>',
};

function el(balise, classe, texte) {
  const e = document.createElement(balise);
  if (classe) {
    e.className = classe;
  }
  if (texte !== undefined) {
    e.textContent = texte;
  }
  return e;
}

function afficher() {
  if (edition || glisse) {
    // Pas de reconstruction pendant une saisie ou un glisser : la liste est
    // redessinee a la fin.
    afficherOnglets();
    afficherEntete();
    return;
  }
  afficherOnglets();
  afficherEntete();
  afficherListe();
}

function afficherOnglets() {
  const nav = $("#onglets");
  nav.replaceChildren();
  nav.hidden = onglets.length === 0;
  onglets.forEach((o, k) => {
    const b = el("button");
    b.type = "button";
    b.setAttribute("role", "tab");
    b.setAttribute("aria-selected", String(k === actif));
    b.tabIndex = k === actif ? 0 : -1;
    b.title = o.chemin;
    if (o.source !== "Fichier local") {
      b.insertAdjacentHTML("beforeend", ICONES.nuage);
    }
    b.append(document.createTextNode(o.nom));
    b.append(el("span", "il-compte", String(o.idees.filter((x) => !x.fait).length)));
    b.addEventListener("click", () => choisirOnglet(k));
    nav.append(b);
  });
  const plus = el("button", "icone");
  plus.type = "button";
  plus.innerHTML = ICONES.plus;
  plus.setAttribute("aria-label", "Ajouter un fichier de projet");
  plus.title = "Ajouter un fichier de projet";
  plus.style.margin = "0 0 6px 4px";
  plus.addEventListener("click", ouvrirOptions);
  nav.append(plus);
}

function afficherEntete() {
  const o = onglet();
  const source = $("#source");
  source.hidden = !o;
  $("#chemin").hidden = !o;
  if (o) {
    source.textContent = o.source;
    source.classList.toggle("partage", o.source !== "Fichier local");
    $("#chemin").textContent = o.chemin;
  }

  const prog = $("#progression");
  prog.hidden = !o || o.total === 0 || !!o.erreur;
  if (o && o.total) {
    $("#compte").textContent = `${o.faites} sur ${o.total} faite${o.faites > 1 ? "s" : ""}`;
    $("#barre").style.width = Math.round((o.faites * 100) / o.total) + "%";
  }

  if (o && o.erreur) {
    bandeau(o.erreur, "erreur");
  } else if (o && o.conflits && o.conflits.length) {
    bandeau(`Copie de conflit à côté du fichier : « ${o.conflits.join(" », « ")} ». Comparez-la et fusionnez à la main.`, "");
  } else if (!minuterieBandeau) {
    bandeau("");
  }
  $("#ajouter").disabled = !o || !!o.erreur;
}

function bandeau(texte, classe, duree) {
  const b = $("#bandeau");
  clearTimeout(minuterieBandeau);
  minuterieBandeau = 0;
  b.textContent = texte;
  b.className = "il-bandeau" + (classe ? " " + classe : "");
  b.hidden = !texte;
  if (texte && duree) {
    minuterieBandeau = setTimeout(() => {
      minuterieBandeau = 0;
      afficherEntete();
    }, duree);
  }
}

function afficherListe() {
  const ul = $("#liste");
  const vide = $("#vide");
  ul.replaceChildren();
  vide.replaceChildren();
  vide.hidden = true;

  const o = onglet();
  if (!o) {
    vide.hidden = false;
    vide.append(el("div", "", "Aucun fichier de liste."));
    const b = el("button", "bouton principal", "Choisir un fichier…");
    b.type = "button";
    b.addEventListener("click", ouvrirOptions);
    vide.append(b);
    return;
  }
  if (o.erreur) {
    return;
  }
  o.idees.forEach((it, i) => ul.append(carte(it, i)));
  if (edition && edition.nouvelle) {
    const li = carteNouvelle();
    ul.append(li);
    li.querySelector(".il-saisie").focus();
  } else if (o.idees.length === 0) {
    vide.hidden = false;
    vide.textContent = "Aucune idée pour l'instant : ajoutez la première.";
  }
}

function carte(it, i) {
  const li = el("li", "il-carte" + (it.fait ? " faite" : ""));
  li.dataset.index = i;
  li.style.setProperty("--niveau", it.niveau);

  const poignee = el("button", "il-poignee");
  poignee.type = "button";
  poignee.tabIndex = -1;
  poignee.innerHTML = ICONES.poignee;
  poignee.setAttribute("aria-label", "Déplacer (ou Alt+Haut / Alt+Bas)");
  poignee.addEventListener("pointerdown", (e) => debutGlisser(e, i));

  const coche = el("input", "il-case");
  coche.type = "checkbox";
  coche.checked = it.fait;
  coche.setAttribute("aria-label", "Faite : " + it.texte);
  coche.addEventListener("change", () => envoyer({ type: "cocher", cible: ref(i), fait: coche.checked }));

  const texte = el("span", "il-texte", it.texte);
  texte.tabIndex = 0;
  texte.addEventListener("click", () => commencerEdition(i));
  texte.addEventListener("keydown", (e) => toucheCarte(e, i));

  const sup = el("button", "icone supprimer");
  sup.type = "button";
  sup.innerHTML = ICONES.croix;
  sup.setAttribute("aria-label", "Supprimer : " + it.texte);
  sup.title = "Supprimer";
  sup.addEventListener("click", () => supprimer(i));

  li.append(poignee, coche, texte, sup);
  return li;
}

function focusCarte(i) {
  const t = document.querySelector(`#liste .il-carte[data-index="${i}"] .il-texte`);
  if (t) {
    t.focus();
  }
}

// --------------------------------------------------------------- saisie

function finEdition() {
  edition = null;
  const attente = enAttente;
  enAttente = [];
  for (const t of attente) {
    const k = onglets.findIndex((o) => o.chemin === t.chemin);
    if (k >= 0) {
      onglets[k] = t;
    }
  }
  afficher();
}

function commencerEdition(i) {
  if (glisse || edition) {
    return;
  }
  const li = document.querySelector(`#liste .il-carte[data-index="${i}"]`);
  if (!li) {
    return;
  }
  edition = { index: i };
  const span = li.querySelector(".il-texte");
  const saisie = el("input", "il-saisie");
  saisie.value = idees()[i].texte;
  saisie.setAttribute("aria-label", "Texte de l'idée");
  span.replaceWith(saisie);
  saisie.focus();
  saisie.setSelectionRange(saisie.value.length, saisie.value.length);

  let fini = false;
  const terminer = (enregistrer) => {
    if (fini) {
      return Promise.resolve(null);
    }
    fini = true;
    const t = saisie.value.trim();
    // Reference prise avant de reappliquer d'eventuelles mises a jour
    // recues pendant la saisie.
    const cible = ref(i);
    finEdition();
    if (enregistrer && t && t !== cible.texte) {
      return envoyer({ type: "texte", cible, texte: t });
    }
    return Promise.resolve(null);
  };

  saisie.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      terminer(true).then(() => focusCarte(i));
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      terminer(false);
      focusCarte(i);
    } else if (e.key === "Tab") {
      e.preventDefault();
      const delta = e.shiftKey ? -1 : 1;
      terminer(true).then(() => changerNiveau(i, delta)).then((r) => {
        const k = r ? r.resultat.index : i;
        commencerEdition(k);
      });
    }
  });
  saisie.addEventListener("blur", () => terminer(true));
}

function nouvelleIdee() {
  const o = onglet();
  if (!o || o.erreur || glisse) {
    return;
  }
  if (edition && edition.nouvelle) {
    const s = document.querySelector("#liste .il-nouvelle .il-saisie");
    if (s) {
      s.focus();
    }
    return;
  }
  const l = idees();
  edition = { nouvelle: true, niveau: l.length ? l[l.length - 1].niveau : 0 };
  afficherListe();
}

function carteNouvelle() {
  const li = el("li", "il-carte il-nouvelle");
  li.style.setProperty("--niveau", edition.niveau);
  const coche = el("input", "il-case");
  coche.type = "checkbox";
  coche.disabled = true;
  coche.setAttribute("aria-hidden", "true");
  const saisie = el("input", "il-saisie");
  saisie.placeholder = "Nouvelle idée";
  saisie.setAttribute("aria-label", "Nouvelle idée");
  li.append(el("span", "il-poignee"), coche, saisie);

  let fini = false;
  const valider = (suivante) => {
    if (fini) {
      return;
    }
    fini = true;
    const t = saisie.value.trim();
    const niveau = edition ? edition.niveau : 0;
    finEdition();
    if (!t) {
      return;
    }
    envoyer({ type: "inserer", niveau, idees: [{ texte: t, niveau, fait: false }] }).then((r) => {
      if (r && suivante && !edition) {
        // Saisie en chaine : une nouvelle ligne au meme niveau.
        edition = { nouvelle: true, niveau };
        afficherListe();
      }
    });
  };

  saisie.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      valider(true);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      fini = true;
      finEdition();
    } else if (e.key === "Tab") {
      e.preventDefault();
      const l = idees();
      const max = l.length ? l[l.length - 1].niveau + 1 : 0;
      edition.niveau = Math.max(0, Math.min(edition.niveau + (e.shiftKey ? -1 : 1), max));
      li.style.setProperty("--niveau", edition.niveau);
    }
  });
  saisie.addEventListener("blur", () => setTimeout(() => valider(false), 0));
  return li;
}

// --------------------------------------------------------------- actions

function changerNiveau(i, delta) {
  const l = idees();
  if (i < 0 || i >= l.length) {
    return Promise.resolve(null);
  }
  const max = i > 0 ? l[i - 1].niveau + 1 : 0;
  const niveau = Math.max(0, Math.min(l[i].niveau + delta, max));
  if (niveau === l[i].niveau) {
    return Promise.resolve(null);
  }
  const fin = finSousListe(i);
  return envoyer({ type: "deplacer", cible: ref(i), avant: fin < l.length ? ref(fin) : null, niveau });
}

// Deplacement d'une idee (et de ses sous-idees) parmi ses soeurs.
function deplacerVoisin(i, sens) {
  const l = idees();
  const niveau = l[i].niveau;
  let avant;
  if (sens < 0) {
    let j = i - 1;
    while (j >= 0 && l[j].niveau > niveau) {
      j--;
    }
    if (j < 0 || l[j].niveau < niveau) {
      return;
    }
    avant = ref(j);
  } else {
    const suivante = finSousListe(i);
    if (suivante >= l.length || l[suivante].niveau !== niveau) {
      return;
    }
    const apres = finSousListe(suivante);
    avant = apres < l.length ? ref(apres) : null;
  }
  envoyer({ type: "deplacer", cible: ref(i), avant, niveau }).then((r) => r && focusCarte(r.resultat.index));
}

function toucheCarte(e, i) {
  const l = idees();
  if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
    e.preventDefault();
    deplacerVoisin(i, e.key === "ArrowUp" ? -1 : 1);
  } else if (e.altKey && (e.key === "ArrowLeft" || e.key === "ArrowRight")) {
    e.preventDefault();
    changerNiveau(i, e.key === "ArrowLeft" ? -1 : 1).then((r) => r && focusCarte(r.resultat.index));
  } else if (e.key === "ArrowUp" && i > 0) {
    e.preventDefault();
    focusCarte(i - 1);
  } else if (e.key === "ArrowDown" && i < l.length - 1) {
    e.preventDefault();
    focusCarte(i + 1);
  } else if (e.key === "Enter" || e.key === "F2") {
    e.preventDefault();
    commencerEdition(i);
  } else if (e.key === " ") {
    e.preventDefault();
    envoyer({ type: "cocher", cible: ref(i), fait: !l[i].fait }).then(() => focusCarte(i));
  } else if (e.key === "Delete") {
    e.preventDefault();
    supprimer(i);
  }
}

function supprimer(i) {
  const o = onglet();
  const texte = idees()[i].texte;
  envoyer({ type: "supprimer", cible: ref(i) }).then((r) => {
    if (!r || !r.resultat) {
      return;
    }
    const retirees = r.resultat.supprimees || [];
    annulable = { chemin: o.chemin, idees: retirees, avant: r.resultat.avant || null };
    const sous = retirees.length > 1 ? ` (et ${retirees.length - 1} sous-idée${retirees.length > 2 ? "s" : ""})` : "";
    montrerAnnulation(`« ${texte} » supprimée${sous}`);
  });
}

function montrerAnnulation(texte) {
  $("#annulation-texte").textContent = texte;
  $("#annulation").hidden = false;
  clearTimeout(minuterieAnnulation);
  minuterieAnnulation = setTimeout(cacherAnnulation, 8000);
}

function cacherAnnulation() {
  $("#annulation").hidden = true;
}

function annulerSuppression() {
  if (!annulable || annulable.idees.length === 0) {
    return;
  }
  const a = annulable;
  annulable = null;
  cacherAnnulation();
  const o = onglets.find((x) => x.chemin === a.chemin);
  if (o) {
    envoyer({ type: "inserer", avant: a.avant, niveau: a.idees[0].niveau, idees: a.idees }, o);
  }
}

function choisirOnglet(k) {
  if (k === actif || glisse) {
    return;
  }
  edition = null;
  actif = k;
  afficher();
  pw.call("idealist.ongletActif", onglet().chemin).catch(() => {});
}

function ouvrirOptions() {
  pw.call("idealist.options").catch((err) => bandeau(err.message, "erreur", 6000));
}

// --------------------------------------------------------------- glisser-deposer

function debutGlisser(e, i) {
  if (e.button !== 0 || edition || glisse) {
    return;
  }
  e.preventDefault();
  const l = idees();
  const cartes = Array.from(document.querySelectorAll("#liste .il-carte"));
  const source = cartes[i];
  const rect = source.getBoundingClientRect();

  const fantome = source.cloneNode(true);
  fantome.classList.add("il-fantome");
  Object.assign(fantome.style, { left: rect.left + "px", top: rect.top + "px", width: rect.width + "px" });
  document.body.append(fantome);

  const fin = finSousListe(i);
  for (let k = i; k < fin; k++) {
    cartes[k].classList.add("il-masquee");
  }

  const poignee = e.currentTarget;
  glisse = {
    i, fin, cartes, poignee, fantome,
    x0: e.clientX, y0: e.clientY,
    emplacement: el("li", "il-emplacement"),
    avant: fin < l.length ? fin : null,
    niveau: l[i].niveau,
  };
  document.body.classList.add("glisser");
  poignee.setPointerCapture(e.pointerId);
  poignee.addEventListener("pointermove", bougerGlisser);
  poignee.addEventListener("pointerup", lacherGlisser);
  poignee.addEventListener("pointercancel", annulerGlisser);
  placerEmplacement(e.clientX, e.clientY);
}

function placerEmplacement(x, y) {
  const g = glisse;
  const l = idees();
  let avant = null;
  for (let k = 0; k < l.length; k++) {
    if (k >= g.i && k < g.fin) {
      continue;
    }
    const r = g.cartes[k].getBoundingClientRect();
    if (y < r.top + r.height / 2) {
      avant = k;
      break;
    }
  }
  // Idee qui precedera la sous-liste deplacee : elle borne le niveau.
  let prec = -1;
  for (let k = (avant === null ? l.length : avant) - 1; k >= 0; k--) {
    if (k < g.i || k >= g.fin) {
      prec = k;
      break;
    }
  }
  const max = prec >= 0 ? l[prec].niveau + 1 : 0;
  const voulu = l[g.i].niveau + Math.round((x - g.x0) / DECALAGE);
  g.avant = avant;
  g.niveau = Math.max(0, Math.min(voulu, max));
  g.emplacement.style.setProperty("--niveau", g.niveau);

  const ul = $("#liste");
  if (avant === null) {
    ul.append(g.emplacement);
  } else {
    ul.insertBefore(g.emplacement, g.cartes[avant]);
  }
}

function bougerGlisser(e) {
  if (!glisse) {
    return;
  }
  glisse.fantome.style.transform = `translate(${e.clientX - glisse.x0}px, ${e.clientY - glisse.y0}px)`;
  placerEmplacement(e.clientX, e.clientY);
}

function terminerGlisser() {
  const g = glisse;
  glisse = null;
  document.body.classList.remove("glisser");
  g.fantome.remove();
  g.emplacement.remove();
  g.cartes.forEach((c) => c.classList.remove("il-masquee"));
  g.poignee.removeEventListener("pointermove", bougerGlisser);
  g.poignee.removeEventListener("pointerup", lacherGlisser);
  g.poignee.removeEventListener("pointercancel", annulerGlisser);
  return g;
}

function lacherGlisser() {
  if (!glisse) {
    return;
  }
  const g = terminerGlisser();
  const l = idees();
  const memePlace = g.avant === null ? g.fin === l.length : g.avant === g.fin;
  if (!(memePlace && g.niveau === l[g.i].niveau)) {
    envoyer({ type: "deplacer", cible: ref(g.i), avant: g.avant === null ? null : ref(g.avant), niveau: g.niveau });
  }
  finEdition();
}

function annulerGlisser() {
  if (glisse) {
    terminerGlisser();
    finEdition();
  }
}

// --------------------------------------------------------------- evenements

$("#ajouter").addEventListener("click", nouvelleIdee);
$("#reglages").addEventListener("click", ouvrirOptions);
$("#fermer").addEventListener("click", () => pw.call("webui.fermer"));
$("#annulation-bouton").addEventListener("click", annulerSuppression);
$("#chemin").addEventListener("click", () => {
  if (onglet()) {
    pw.call("idealist.ouvrirFichier", onglet().chemin).catch((err) => bandeau(err.message, "erreur", 6000));
  }
});
$("#epingle").addEventListener("click", () => {
  const b = $("#epingle");
  const epinglee = b.getAttribute("aria-pressed") !== "true";
  b.setAttribute("aria-pressed", String(epinglee));
  pw.call("idealist.epingler", epinglee).catch(() => {});
});

document.addEventListener("keydown", (e) => {
  if (glisse) {
    if (e.key === "Escape") {
      e.preventDefault();
      annulerGlisser();
    }
    return;
  }
  if (e.target.matches && e.target.matches("input.il-saisie")) {
    return;
  }
  if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "z") {
    e.preventDefault();
    annulerSuppression();
  } else if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "n") {
    e.preventDefault();
    nouvelleIdee();
  } else if (e.key === "Escape") {
    e.preventDefault();
    pw.call("webui.fermer");
  }
});

// Fichier modifie ailleurs (autre poste, client de synchronisation, editeur).
pw.on("idealist.onglet", (d) => {
  if (edition || glisse) {
    enAttente.push(d.onglet);
    return;
  }
  appliquerOnglet(d.onglet);
  // Un avertissement (erreur, copie de conflit) reste prioritaire sur cette
  // simple information.
  const prioritaire = d.onglet.erreur || (d.onglet.conflits && d.onglet.conflits.length);
  if (d.exterieur && !prioritaire && d.onglet.chemin === (onglet() && onglet().chemin)) {
    bandeau("Liste mise à jour : le fichier a été modifié ailleurs.", "info", 4000);
  }
});

// Fichiers ou reglages changes dans les options.
pw.on("idealist.recharger", () => charger());

// --------------------------------------------------------------- chargement

async function charger() {
  try {
    const r = await pw.call("idealist.lire");
    const avant = onglet() ? onglet().chemin : r.actif;
    onglets = r.onglets;
    const k = onglets.findIndex((o) => o.chemin === avant);
    actif = k >= 0 ? k : 0;
    $("#epingle").hidden = !r.epinglable;
    edition = null;
    afficher();
  } catch (err) {
    bandeau("Lecture impossible : " + err.message, "erreur");
  }
}

charger();
