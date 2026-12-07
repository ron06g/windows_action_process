// IdeaList : listes d'idees, un onglet par fichier .md.
//
// La page affiche ce que ProcWatch lui envoie et lui transmet chaque
// modification sous forme d'operation. ProcWatch l'applique au fichier,
// l'enregistre et renvoie l'onglet a jour, qui fait foi. Une operation
// designe son idee par son rang, son texte, ceux de ses parents et le titre
// de sa section : si le fichier a change ailleurs entre-temps, ProcWatch la
// retrouve.
//
// Les titres du fichier forment des sections ; les lignes en retrait sous
// une idee forment sa note, visible en info-bulle et modifiable dans le
// panneau d'edition.
"use strict";

const $ = (s) => document.querySelector(s);
const DECALAGE = 22; // pixels par niveau, comme dans la feuille de style

let onglets = [];
let actif = 0;
// Saisie en cours : { index } (modification rapide), { nouvelle: true,
// niveau, apres } (nouvelle idee placee apres la sous-liste de l'idee
// "apres", -1 en fin de liste) ou { panneau: true, ... } (panneau d'edition).
let edition = null;
let glisse = null; // glisser-deposer en cours
let enAttente = []; // onglets recus pendant une saisie, appliques ensuite
let annulable = null; // derniere suppression : { chemin, idees, avant, section }
let minuterieAnnulation = 0;
let minuterieBandeau = 0;
let fileOps = Promise.resolve();

const onglet = () => onglets[actif];
const idees = () => (onglet() ? onglet().idees : []);
const sections = () => (onglet() ? onglet().sections || [] : []);

// --------------------------------------------------------------- references

function cheminDans(l, i) {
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

function titreSection(s, o) {
  const t = o || onglet();
  return t && s >= 0 && t.sections && t.sections[s] ? t.sections[s].titre : "";
}

// Reference de l'idee i d'un onglet (l'onglet actif par defaut).
function refDans(o, i) {
  const it = o.idees[i];
  return { index: i, texte: it.texte, chemin: cheminDans(o.idees, i), section: titreSection(it.section, o) };
}

const ref = (i) => refDans(onglet(), i);
const refSection = (s) => ({ index: s, titre: titreSection(s) });

// Rang d'une idee designee par une reference dans un onglet, -1 si elle n'y
// est plus : meme regle que ProcWatch (rang, sinon texte, parents, section).
function localiser(o, r) {
  const pareil = (i) => {
    const x = refDans(o, i);
    return x.texte.trim() === r.texte.trim() && x.section.trim() === (r.section || "").trim() &&
      x.chemin.length === r.chemin.length && x.chemin.every((c, k) => c.trim() === r.chemin[k].trim());
  };
  if (r.index >= 0 && r.index < o.idees.length && pareil(r.index)) {
    return r.index;
  }
  return o.idees.findIndex((_, i) => pareil(i));
}

function finSousListe(i) {
  const l = idees();
  let j = i + 1;
  while (j < l.length && l[j].niveau > l[i].niveau) {
    j++;
  }
  return j;
}

// Emplacement juste apres la sous-liste de l'idee i, sans quitter sa
// section : devant l'idee suivante si elle est dans la meme section, sinon
// a la fin de la section.
function apresSousListe(i) {
  const l = idees();
  const fin = finSousListe(i);
  if (fin < l.length && l[fin].section === l[i].section) {
    return { avant: ref(fin), section: null };
  }
  return { avant: null, section: refSection(l[i].section) };
}

// --------------------------------------------------------------- operations

// Les operations partent une par une, dans l'ordre : chacune s'applique au
// resultat de la precedente. En mode silencieux, une erreur n'est pas
// affichee dans le bandeau : la reponse la porte (champ erreur).
function envoyer(op, cible, silencieux) {
  const o = cible || onglet();
  if (!o) {
    return Promise.resolve(null);
  }
  const chemin = o.chemin;
  const p = fileOps
    .then(() => pw.call("idealist.operation", { chemin, op }))
    .then((r) => {
      if (r.resultat && (op.type === "inserer" || op.type === "deplacer")) {
        deplierPour(r.onglet, r.resultat.index);
      }
      appliquerOnglet(r.onglet);
      if (r.erreur) {
        if (silencieux) {
          return r;
        }
        bandeau(r.erreur, "", 6000);
        return null;
      }
      if (r.rejoue) {
        bandeau("Le fichier avait changé ailleurs : modification appliquée à sa dernière version.", "info", 5000);
      }
      return r;
    })
    .catch((err) => {
      if (silencieux) {
        return { erreur: err.message };
      }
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
  crayon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/></svg>',
  note: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 3h9l4 4v14H6z"/><path d="M9 11h7M9 15h7M9 19h4"/></svg>',
  chevron: '<svg class="il-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>',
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
  // Sections dans l'ordre du fichier, chacune suivie de ses idees. ProcWatch
  // dit lesquelles afficher (celles qui ont des idees, les vides, celles
  // creees ici). Une section repliee cache ses idees et ses sous-sections.
  const s = o.sections || [];
  const etat = etatSections(o);
  const parSection = new Map();
  o.idees.forEach((it, i) => {
    if (!parSection.has(it.section)) {
      parSection.set(it.section, []);
    }
    parSection.get(it.section).push(i);
  });
  const rendreIdees = (k) => {
    const l = parSection.get(k) || [];
    l.forEach((i, n) => ul.append(carte(o.idees[i], i, n === l.length - 1)));
  };
  rendreIdees(-1);
  s.forEach((x, k) => {
    if (!x.visible || etat.enteteCache[k]) {
      return;
    }
    ul.append(enteteSection(k, etat, !parSection.has(k)));
    if (!etat.ideesCachees[k]) {
      rendreIdees(k);
    }
  });
  if (edition && edition.nouvelle) {
    const li = carteNouvelle();
    placerNouvelle(ul, li);
    const saisie = li.querySelector(".il-saisie");
    ajusterSaisie(saisie);
    saisie.focus();
    li.scrollIntoView({ block: "nearest" });
  } else if (!ul.children.length) {
    vide.hidden = false;
    vide.textContent = "Aucune idée pour l'instant : ajoutez la première.";
  }
  marquerCoupures();
}

// Etat des sections d'un onglet : parent de chacune, idees restant a faire
// (sous-sections comprises), en-tetes caches (un ancetre est replie) et
// idees cachees (la section ou un ancetre est replie).
function etatSections(o) {
  const s = o.sections || [];
  const parent = s.map((x, k) => {
    for (let p = k - 1; p >= 0; p--) {
      if (s[p].niveau < x.niveau) {
        return p;
      }
    }
    return -1;
  });
  const restantes = s.map(() => 0);
  for (const it of o.idees) {
    for (let k = it.section; k >= 0 && !it.fait; k = parent[k]) {
      restantes[k]++;
    }
  }
  const enteteCache = [];
  const ideesCachees = [];
  let niveauReplie = Infinity; // niveau de la section repliee englobante
  s.forEach((x, k) => {
    if (x.niveau <= niveauReplie) {
      niveauReplie = Infinity;
    }
    enteteCache[k] = niveauReplie !== Infinity;
    ideesCachees[k] = enteteCache[k] || !!x.repliee;
    if (!enteteCache[k] && x.repliee) {
      niveauReplie = x.niveau;
    }
  });
  return { parent, restantes, enteteCache, ideesCachees };
}

function enteteSection(k, etat, sansIdee) {
  const s = sections();
  const min = Math.min(...s.filter((x) => x.visible).map((x) => x.niveau));
  const repliee = !!s[k].repliee;
  const li = el("li", "il-section" + (repliee ? " repliee" : ""));
  if (sansIdee && !repliee) {
    // Section sans idee : la ligne d'insertion sous son titre ajoute la
    // premiere.
    const b = el("button", "il-inserer apres");
    b.type = "button";
    b.tabIndex = -1;
    b.innerHTML = '<span class="il-inserer-plus">' + ICONES.plus + "</span>";
    b.setAttribute("aria-label", "Ajouter une idée dans cette section");
    b.title = "Ajouter une idée dans cette section";
    b.addEventListener("click", (e) => {
      e.stopPropagation();
      if (!glisse && !edition) {
        edition = { nouvelle: true, niveau: 0, debutSection: k };
        afficherListe();
      }
    });
    li.append(b);
  }
  li.dataset.section = k;
  li.style.setProperty("--rang", Math.min(s[k].niveau - min, 3));
  const titre = el("div");
  titre.setAttribute("role", "heading");
  titre.setAttribute("aria-level", String(s[k].niveau));
  const b = el("button", "il-section-bouton");
  b.type = "button";
  b.setAttribute("aria-expanded", String(!repliee));
  b.title = (repliee ? "Déplier" : "Replier") + " la section (Ctrl+clic : toutes les sections)";
  b.innerHTML = ICONES.chevron;
  const reste = etat.restantes[k];
  const compte = el("span", "il-compte", String(reste));
  compte.setAttribute("aria-label", `${reste} idée${reste > 1 ? "s" : ""} à faire`);
  b.append(el("span", "il-section-titre", s[k].titre || "Sans titre"), compte);
  b.addEventListener("click", (e) => replier(k, e.ctrlKey));
  b.addEventListener("keydown", (e) => {
    if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
      // Comme une arborescence : gauche replie, droite deplie.
      e.preventDefault();
      if ((e.key === "ArrowLeft") !== repliee) {
        replier(k, false);
      }
    } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
      e.preventDefault();
      naviguer(li, e.key === "ArrowUp" ? -1 : 1);
    }
  });
  titre.append(b);
  li.append(titre);
  return li;
}

// Replie ou deplie une section, ou toutes (Ctrl+clic). ProcWatch garde
// l'etat : la fenetre se ferme a chaque perte du focus.
function replier(k, toutes) {
  const o = onglet();
  if (!o || glisse || edition) {
    return;
  }
  const s = o.sections;
  const replie = !s[k].repliee;
  const cibles = toutes ? s.map((_, j) => j).filter((j) => s[j].visible) : [k];
  for (const j of cibles) {
    s[j].repliee = replie;
  }
  pw.call("idealist.replier", { chemin: o.chemin, titres: cibles.map((j) => s[j].titre), replie }).catch(() => {});
  afficherListe();
  const b = document.querySelector(`#liste .il-section[data-section="${k}"] .il-section-bouton`);
  if (b) {
    b.focus();
  }
}

// Deplie la section de l'idee i d'un onglet, et ses ancetres : une idee
// ajoutee ou deplacee dans une section repliee doit rester visible.
function deplierPour(o, i) {
  const it = o.idees[i];
  if (!it || !o.sections) {
    return;
  }
  const etat = etatSections(o);
  const titres = [];
  for (let k = it.section; k >= 0; k = etat.parent[k]) {
    if (o.sections[k].repliee) {
      o.sections[k].repliee = false;
      titres.push(o.sections[k].titre);
    }
  }
  if (titres.length) {
    pw.call("idealist.replier", { chemin: o.chemin, titres, replie: false }).catch(() => {});
  }
}

// Fleches haut et bas : idee ou en-tete affiche voisin.
function naviguer(depuis, sens) {
  let v = sens < 0 ? depuis.previousElementSibling : depuis.nextElementSibling;
  while (v && !v.matches(".il-carte[data-index], .il-section")) {
    v = sens < 0 ? v.previousElementSibling : v.nextElementSibling;
  }
  const cible = v && v.querySelector(".il-texte, .il-section-bouton");
  if (cible) {
    cible.focus();
  }
}

// Ligne d'insertion "+ ----" : au survol de l'espace entre deux idees.
// Au-dessus d'une carte, elle insere devant elle, a son niveau ; sous la
// derniere carte d'une section, a la fin de la section.
function boutonInserer(i, apres) {
  const b = el("button", "il-inserer" + (apres ? " apres" : ""));
  b.type = "button";
  b.tabIndex = -1;
  b.innerHTML = '<span class="il-inserer-plus">' + ICONES.plus + "</span>";
  b.setAttribute("aria-label", "Insérer une idée ici");
  b.title = "Insérer une idée ici";
  b.addEventListener("click", (e) => {
    e.stopPropagation();
    intercaler(i, apres);
  });
  return b;
}

function carte(it, i, finSection) {
  const li = el("li", "il-carte" + (it.fait ? " faite" : ""));
  li.dataset.index = i;
  li.style.setProperty("--niveau", it.niveau);
  li.append(boutonInserer(i, false));
  if (finSection) {
    li.append(boutonInserer(i, true));
  }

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

  // Icone d'edition : toujours visible sur une idee qui a une note (il y a
  // plus a lire), sinon au survol, comme une action.
  const editer = el("button", "icone editer" + (it.note ? " a-note" : ""));
  editer.type = "button";
  editer.innerHTML = it.note ? ICONES.note : ICONES.crayon;
  const libelle = it.note ? "Voir et modifier l'idée et sa note (Ctrl+E)" : "Modifier l'idée, ajouter une note (Ctrl+E)";
  editer.setAttribute("aria-label", libelle);
  editer.title = libelle;
  editer.addEventListener("click", () => ouvrirPanneau(i));

  const sup = el("button", "icone supprimer");
  sup.type = "button";
  sup.innerHTML = ICONES.croix;
  sup.setAttribute("aria-label", "Supprimer : " + it.texte);
  sup.title = "Supprimer";
  sup.addEventListener("click", () => supprimer(i));

  li.append(poignee, coche, texte, editer, sup);
  return li;
}

// Texte coupe a deux lignes : l'info-bulle donne le texte complet, puis la
// note. Toutes les mesures avant la moindre ecriture.
function marquerCoupures() {
  const l = idees();
  const textes = Array.from(document.querySelectorAll("#liste .il-carte[data-index] .il-texte"));
  const coupes = textes.map((t) => t.scrollHeight > t.clientHeight + 1);
  textes.forEach((t, k) => {
    const it = l[Number(t.parentElement.dataset.index)];
    if (!it) {
      return;
    }
    t.title = coupes[k] || it.note ? it.texte + (it.note ? "\n\n" + it.note : "") : "";
  });
}

let minuterieTaille = 0;
window.addEventListener("resize", () => {
  clearTimeout(minuterieTaille);
  minuterieTaille = setTimeout(() => {
    if (!edition && !glisse) {
      marquerCoupures();
    }
  }, 150);
});

function focusCarte(i) {
  const t = document.querySelector(`#liste .il-carte[data-index="${i}"] .il-texte`);
  if (t) {
    t.focus();
  }
}

// --------------------------------------------------------------- saisie

// Zone de saisie d'une ligne qui grandit avec le texte : une idee longue
// reste lisible pendant qu'on la modifie. Le texte reste sur une ligne dans
// le fichier (Entree valide, pas de saut de ligne).
function zoneSaisie(valeur, libelle) {
  const s = el("textarea", "il-saisie");
  s.rows = 1;
  s.value = valeur;
  s.setAttribute("aria-label", libelle);
  s.addEventListener("input", () => ajusterSaisie(s));
  return s;
}

function ajusterSaisie(s) {
  s.style.height = "auto";
  s.style.height = s.scrollHeight + "px";
}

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
  const saisie = zoneSaisie(idees()[i].texte, "Texte de l'idée");
  span.replaceWith(saisie);
  ajusterSaisie(saisie);
  saisie.focus();
  saisie.setSelectionRange(saisie.value.length, saisie.value.length);

  let fini = false;
  const terminer = (enregistrer) => {
    if (fini) {
      return Promise.resolve(null);
    }
    fini = true;
    const t = saisie.value.replace(/[\r\n\t]+/g, " ").trim();
    // Reference prise avant de reappliquer d'eventuelles mises a jour
    // recues pendant la saisie.
    const cible = ref(i);
    finEdition();
    if (enregistrer && t && t !== cible.texte.trim()) {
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

// Nouvelle idee : au niveau et dans la section de la derniere idee
// entierement visible, apres ses sous-idees. Liste entierement visible :
// en fin de liste.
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
  if (edition) {
    return;
  }
  const k = derniereVisible();
  if (k >= 0) {
    // Toutes les sections repliees : la saisie se fait dans celle de
    // l'idee d'ancrage, depliee pour rester visible.
    deplierPour(o, k);
  }
  edition = { nouvelle: true, niveau: k >= 0 ? idees()[k].niveau : 0, apres: k };
  afficherListe();
}

// Saisie d'une nouvelle idee a la ligne d'insertion choisie : devant l'idee
// i, a son niveau, ou apres elle (derniere de sa section), au meme niveau.
function intercaler(i, apres) {
  const o = onglet();
  if (!o || o.erreur || glisse || edition || !idees()[i]) {
    return;
  }
  edition = apres
    ? { nouvelle: true, niveau: idees()[i].niveau, apres: i }
    : { nouvelle: true, niveau: idees()[i].niveau, devant: i };
  afficherListe();
}

// Rang de la derniere idee entierement visible dans la zone de defilement,
// a defaut de la derniere en partie visible ; -1 sans idee.
function derniereVisible() {
  const zone = $(".il-zone").getBoundingClientRect();
  let entiere = -1;
  let partielle = -1;
  for (const c of document.querySelectorAll("#liste .il-carte[data-index]")) {
    const r = c.getBoundingClientRect();
    if (r.bottom <= zone.top || r.top >= zone.bottom) {
      continue;
    }
    partielle = Number(c.dataset.index);
    if (r.top >= zone.top - 1 && r.bottom <= zone.bottom + 1) {
      entiere = partielle;
    }
  }
  if (entiere >= 0) {
    return entiere;
  }
  return partielle >= 0 ? partielle : idees().length - 1;
}

// Place la carte de saisie devant l'idee choisie, sous le titre d'une
// section, ou apres la sous-liste de l'idee d'ancrage.
function placerNouvelle(ul, li) {
  if (edition.debutSection !== undefined) {
    const h = ul.querySelector(`.il-section[data-section="${edition.debutSection}"]`);
    if (h) {
      h.after(li);
      return;
    }
  }
  if (edition.devant !== undefined) {
    const c = ul.querySelector(`.il-carte[data-index="${edition.devant}"]`);
    if (c) {
      ul.insertBefore(li, c);
      return;
    }
  }
  const a = edition.apres;
  if (a < 0 || a >= idees().length) {
    ul.append(li);
    return;
  }
  const c = ul.querySelector(`.il-carte[data-index="${finSousListe(a) - 1}"]`);
  if (c) {
    c.after(li);
  } else {
    ul.append(li);
  }
}

function carteNouvelle() {
  const li = el("li", "il-carte il-nouvelle");
  li.style.setProperty("--niveau", edition.niveau);
  const coche = el("input", "il-case");
  coche.type = "checkbox";
  coche.disabled = true;
  coche.setAttribute("aria-hidden", "true");
  const saisie = zoneSaisie("", "Nouvelle idée, ou ## Titre pour une section");
  saisie.placeholder = "Idée, ou ## Titre pour une section";
  // "#" en tete : la saisie cree une section (ecriture Markdown d'un titre).
  saisie.addEventListener("input", () => li.classList.toggle("section", /^#{1,6}\s/.test(saisie.value)));
  li.append(el("span", "il-poignee"), coche, saisie);

  // Niveau maximal : un cran de plus que l'idee qui precede la carte (aucune
  // en tete de liste ou de section).
  const debutSection = edition.debutSection;
  const devant = edition.devant;
  const apres = devant === undefined && debutSection === undefined ? edition.apres : -1;
  let precedente = apres >= 0 && apres < idees().length ? finSousListe(apres) - 1 : -1;
  if (devant !== undefined) {
    precedente = devant > 0 && !idees()[devant].debut ? devant - 1 : -1;
  }
  const max = precedente >= 0 ? idees()[precedente].niveau + 1 : 0;

  let fini = false;
  const valider = (suivante) => {
    if (fini) {
      return;
    }
    fini = true;
    const t = saisie.value.replace(/[\r\n\t]+/g, " ").trim();
    const niveau = edition ? edition.niveau : 0;
    let pos = apres >= 0 && apres < idees().length ? apresSousListe(apres) : { avant: null, section: null };
    if (devant !== undefined && idees()[devant]) {
      pos = { avant: ref(devant), section: null };
    }
    if (debutSection !== undefined && sections()[debutSection]) {
      pos = { avant: null, section: null, debut: refSection(debutSection) };
    }
    finEdition();
    if (!t) {
      return;
    }
    const titre = /^(#{1,6})\s+(\S.*)$/.exec(t);
    if (titre) {
      // Nouvelle section : "#" seul prend le niveau des sections voisines,
      // "##" a "######" le niveau ecrit. Entree ouvre aussitot la saisie de
      // sa premiere idee, juste sous le titre.
      envoyer({
        type: "section", texte: titre[2], niveauTitre: titre[1].length > 1 ? titre[1].length : 0,
        avant: pos.avant, section: pos.section, debut: pos.debut || null,
      }).then((r) => {
        if (r && suivante && !edition && r.resultat.index >= 0) {
          edition = { nouvelle: true, niveau: 0, debutSection: r.resultat.index };
          afficherListe();
        }
      });
      return;
    }
    envoyer({ type: "inserer", avant: pos.avant, section: pos.section, debut: pos.debut || null, niveau, idees: [{ texte: t, niveau, fait: false }] }).then((r) => {
      if (r && suivante && !edition) {
        // Saisie en chaine : une nouvelle ligne au meme niveau, juste apres.
        const k = r.resultat.index;
        edition = { nouvelle: true, niveau: idees()[k] ? idees()[k].niveau : niveau, apres: k };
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
      edition.niveau = Math.max(0, Math.min(edition.niveau + (e.shiftKey ? -1 : 1), max));
      li.style.setProperty("--niveau", edition.niveau);
    }
  });
  saisie.addEventListener("blur", () => setTimeout(() => valider(false), 0));
  return li;
}

// --------------------------------------------------------------- panneau

function ouvrirPanneau(i) {
  if (glisse || edition) {
    return;
  }
  const o = onglet();
  const it = o && o.idees[i];
  if (!it) {
    return;
  }
  // texte, note : version du fichier sur laquelle la saisie se fonde.
  edition = { panneau: true, chemin: o.chemin, ref: ref(i), texte: it.texte, note: it.note || "", confirmer: false };
  $("#panneau-texte").value = it.texte;
  $("#panneau-note").value = it.note || "";
  bandeauPanneau("");
  $("#panneau").hidden = false;
  pw.call("idealist.edition", true).catch(() => {});
  const t = $("#panneau-texte");
  t.focus();
  t.setSelectionRange(t.value.length, t.value.length);
}

const noteSaisie = () => $("#panneau-note").value.replace(/\r\n?/g, "\n").replace(/\s+$/, "");

function panneauModifie() {
  if (!edition || !edition.panneau) {
    return false;
  }
  return $("#panneau-texte").value.replace(/[\r\n\t]+/g, " ").trim() !== edition.texte.trim() || noteSaisie() !== edition.note.replace(/\s+$/, "");
}

function fermerPanneau() {
  const r = edition && edition.panneau ? edition.ref : null;
  $("#panneau").hidden = true;
  pw.call("idealist.edition", false).catch(() => {});
  finEdition();
  if (r) {
    const k = localiser(onglet(), r);
    focusCarte(k >= 0 ? k : r.index);
  }
}

function annulerPanneau() {
  if (edition.confirmer) {
    // Echap pendant la demande de confirmation : on reprend la saisie.
    edition.confirmer = false;
    bandeauPanneau("");
    return;
  }
  if (!panneauModifie()) {
    fermerPanneau();
    return;
  }
  edition.confirmer = true;
  bandeauPanneau("Abandonner les modifications ?", "", [
    ["Abandonner", fermerPanneau],
    ["Continuer la saisie", () => annulerPanneau()],
  ]);
}

async function enregistrerPanneau(ecraser) {
  const e = edition;
  if (!e || !e.panneau) {
    return;
  }
  const texte = $("#panneau-texte").value.replace(/[\r\n\t]+/g, " ").trim();
  if (!texte) {
    bandeauPanneau("Le texte d'une idée ne peut pas être vide.", "erreur");
    return;
  }
  if (!panneauModifie()) {
    fermerPanneau();
    return;
  }
  const o = onglets.find((x) => x.chemin === e.chemin);
  const op = { type: "texte", cible: e.ref, texte, note: noteSaisie() };
  if (!ecraser) {
    op.noteAvant = e.note;
  }
  const r = await envoyer(op, o, true);
  if (edition !== e) {
    return;
  }
  if (r && !r.erreur) {
    fermerPanneau();
    focusCarte(r.resultat.index);
    return;
  }
  const message = r ? r.erreur : "Enregistrement impossible.";
  const frais = onglets.find((x) => x.chemin === e.chemin);
  const k = frais ? localiser(frais, e.ref) : -1;
  if (/note a été modifiée/.test(message) && k >= 0) {
    bandeauPanneau("La note a été modifiée ailleurs pendant la saisie.", "", [
      ["Recharger (perdre ma saisie)", () => reprendreFichier(frais, k)],
      ["Écraser avec ma version", () => enregistrerPanneau(true)],
    ]);
  } else if (k < 0) {
    bandeauPanneau("Cette idée a été modifiée ou supprimée ailleurs : impossible de l'enregistrer. Copiez votre saisie avant de fermer.", "erreur");
  } else {
    bandeauPanneau(message, "erreur");
  }
}

// Reprend dans le panneau la version du fichier de l'idee k de l'onglet o.
function reprendreFichier(o, k) {
  const it = o.idees[k];
  edition.ref = refDans(o, k);
  edition.texte = it.texte;
  edition.note = it.note || "";
  edition.confirmer = false;
  $("#panneau-texte").value = it.texte;
  $("#panneau-note").value = it.note || "";
  bandeauPanneau("");
}

// Fichier modifie ailleurs pendant que le panneau est ouvert : sans saisie
// en cours, le panneau suit le fichier ; avec une saisie, il le signale.
function suivrePanneau(o) {
  const e = edition;
  const k = localiser(o, e.ref);
  if (k < 0) {
    bandeauPanneau("Cette idée a été modifiée ou supprimée ailleurs. Votre saisie reste ici : copiez-la avant de fermer.", "erreur");
    return;
  }
  const it = o.idees[k];
  if (it.texte === e.texte && (it.note || "") === e.note) {
    return;
  }
  if (!panneauModifie()) {
    reprendreFichier(o, k);
    bandeauPanneau("Idée mise à jour : le fichier a été modifié ailleurs.", "info");
    return;
  }
  bandeauPanneau("L'idée a été modifiée ailleurs pendant la saisie.", "", [
    ["Recharger (perdre ma saisie)", () => reprendreFichier(o, k)],
    ["Garder ma version", () => {
      // La version du fichier devient la base : enregistrer l'ecrasera.
      e.ref = refDans(o, k);
      e.texte = it.texte;
      e.note = it.note || "";
      bandeauPanneau("");
    }],
  ]);
}

function bandeauPanneau(texte, classe, actions) {
  const b = $("#panneau-bandeau");
  b.replaceChildren();
  b.className = "il-bandeau" + (classe ? " " + classe : "");
  b.hidden = !texte;
  if (!texte) {
    return;
  }
  b.append(el("div", "", texte));
  if (actions && actions.length) {
    const zone = el("div", "il-actions");
    for (const [libelle, action] of actions) {
      const bt = el("button", "bouton", libelle);
      bt.type = "button";
      bt.addEventListener("click", action);
      zone.append(bt);
    }
    b.append(zone);
  }
}

// --------------------------------------------------------------- actions

function changerNiveau(i, delta) {
  const l = idees();
  if (i < 0 || i >= l.length) {
    return Promise.resolve(null);
  }
  const max = i > 0 && !l[i].debut ? l[i - 1].niveau + 1 : 0;
  const niveau = Math.max(0, Math.min(l[i].niveau + delta, max));
  if (niveau === l[i].niveau) {
    return Promise.resolve(null);
  }
  const pos = apresSousListe(i);
  return envoyer({ type: "deplacer", cible: ref(i), avant: pos.avant, section: pos.section, niveau });
}

// Deplacement d'une idee (et de ses sous-idees) parmi ses soeurs. Une idee
// de tete en bord de section passe dans la section voisine : a la fin de la
// precedente, au debut de la suivante.
function deplacerVoisin(i, sens) {
  const l = idees();
  const it = l[i];
  const niveau = it.niveau;
  let op;
  if (sens < 0) {
    let j = i - 1;
    while (j >= 0 && l[j].niveau > niveau && l[j].section === it.section) {
      j--;
    }
    if (j >= 0 && l[j].section === it.section && l[j].niveau === niveau) {
      op = { avant: ref(j), section: null, niveau };
    } else if (niveau === 0 && i > 0 && l[i - 1].section !== it.section) {
      op = { avant: null, section: refSection(l[i - 1].section), niveau: 0 };
    } else {
      return;
    }
  } else {
    const suivante = finSousListe(i);
    if (suivante >= l.length) {
      return;
    }
    if (l[suivante].section !== it.section) {
      if (niveau !== 0) {
        return;
      }
      op = { avant: ref(suivante), section: null, niveau: 0 };
    } else {
      if (l[suivante].niveau !== niveau) {
        return;
      }
      op = { ...apresSousListe(suivante), niveau };
    }
  }
  envoyer({ type: "deplacer", cible: ref(i), ...op }).then((r) => r && focusCarte(r.resultat.index));
}

function toucheCarte(e, i) {
  const l = idees();
  if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
    e.preventDefault();
    deplacerVoisin(i, e.key === "ArrowUp" ? -1 : 1);
  } else if (e.altKey && (e.key === "ArrowLeft" || e.key === "ArrowRight")) {
    e.preventDefault();
    changerNiveau(i, e.key === "ArrowLeft" ? -1 : 1).then((r) => r && focusCarte(r.resultat.index));
  } else if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "e") {
    e.preventDefault();
    ouvrirPanneau(i);
  } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
    // Idee ou en-tete affiche voisin : celles des sections repliees sont
    // sautees.
    e.preventDefault();
    naviguer(e.target.closest(".il-carte"), e.key === "ArrowUp" ? -1 : 1);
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
    annulable = { chemin: o.chemin, idees: retirees, avant: r.resultat.avant || null, section: r.resultat.section || null };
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
    envoyer({ type: "inserer", avant: a.avant, section: a.avant ? null : a.section, niveau: a.idees[0].niveau, idees: a.idees }, o);
  }
}

function choisirOnglet(k) {
  if (k === actif || glisse || (edition && edition.panneau)) {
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
  const cartes = Array.from(document.querySelectorAll("#liste .il-carte[data-index]"));
  const source = cartes[i];
  const rect = source.getBoundingClientRect();

  const fantome = source.cloneNode(true);
  fantome.classList.add("il-fantome");
  Object.assign(fantome.style, { left: rect.left + "px", top: rect.top + "px", width: rect.width + "px" });
  document.body.append(fantome);

  const fin = finSousListe(i);
  // Element qui suit la sous-liste : y deposer ne deplace rien.
  const suivant = cartes[fin - 1].nextElementSibling;
  for (let k = i; k < fin; k++) {
    cartes[k].classList.add("il-masquee");
  }

  const poignee = e.currentTarget;
  glisse = {
    i, fin, poignee, fantome, suivant,
    x0: e.clientX, y0: e.clientY,
    emplacement: el("li", "il-emplacement"),
    devant: suivant,
    cible: null,
    niveau: l[i].niveau,
  };
  document.body.classList.add("glisser");
  poignee.setPointerCapture(e.pointerId);
  poignee.addEventListener("pointermove", bougerGlisser);
  poignee.addEventListener("pointerup", lacherGlisser);
  poignee.addEventListener("pointercancel", annulerGlisser);
  placerEmplacement(e.clientX, e.clientY);
}

// L'emplacement se place devant une carte ou un en-tete de section. Devant
// un en-tete, c'est la fin de la section precedente ; juste apres, le debut
// de la sienne.
function placerEmplacement(x, y) {
  const g = glisse;
  const l = idees();
  const ul = $("#liste");
  const elements = Array.from(ul.children).filter((e) =>
    (e.classList.contains("il-section") || e.classList.contains("il-carte")) && !e.classList.contains("il-masquee"));

  let devant = null;
  for (const e of elements) {
    const r = e.getBoundingClientRect();
    if (y < r.top + r.height / 2) {
      devant = e;
      break;
    }
  }
  // Section de l'emplacement : celle du dernier en-tete qui le precede.
  // Idee qui le precede dans cette section : elle borne le niveau.
  let section = -1;
  let prec = -1;
  for (const e of elements) {
    if (e === devant) {
      break;
    }
    if (e.classList.contains("il-section")) {
      section = Number(e.dataset.section);
      prec = -1;
    } else {
      prec = Number(e.dataset.index);
    }
  }
  const devantCarte = devant && devant.classList.contains("il-carte");
  if (devantCarte && l[Number(devant.dataset.index)].debut) {
    prec = -1;
  }
  const max = prec >= 0 ? l[prec].niveau + 1 : 0;
  const voulu = l[g.i].niveau + Math.round((x - g.x0) / DECALAGE);
  g.niveau = Math.max(0, Math.min(voulu, max));
  g.devant = devant;
  g.cible = devantCarte ? { avant: Number(devant.dataset.index), section: null } : { avant: null, section };
  g.emplacement.style.setProperty("--niveau", g.niveau);

  if (devant) {
    ul.insertBefore(g.emplacement, devant);
  } else {
    ul.append(g.emplacement);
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
  document.querySelectorAll("#liste .il-masquee").forEach((c) => c.classList.remove("il-masquee"));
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
  const memePlace = g.devant === g.suivant;
  if (!(memePlace && g.niveau === l[g.i].niveau) && g.cible) {
    const avant = g.cible.avant;
    envoyer({
      type: "deplacer",
      cible: ref(g.i),
      avant: avant === null ? null : ref(avant),
      section: avant === null ? refSection(g.cible.section) : null,
      niveau: g.niveau,
    });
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
$("#panneau-fermer").addEventListener("click", () => annulerPanneau());
$("#panneau-annuler").addEventListener("click", () => annulerPanneau());
$("#panneau-enregistrer").addEventListener("click", () => enregistrerPanneau(false));

document.addEventListener("keydown", (e) => {
  if (glisse) {
    if (e.key === "Escape") {
      e.preventDefault();
      annulerGlisser();
    }
    return;
  }
  if (edition && edition.panneau) {
    if (e.key === "Escape") {
      e.preventDefault();
      annulerPanneau();
    } else if (e.key === "Enter" && e.ctrlKey) {
      e.preventDefault();
      enregistrerPanneau(false);
    }
    return;
  }
  if (e.target.matches && e.target.matches(".il-saisie")) {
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
  if (edition && edition.panneau && d.onglet.chemin === edition.chemin) {
    suivrePanneau(d.onglet);
  }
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
    if (edition && edition.panneau) {
      $("#panneau").hidden = true;
      pw.call("idealist.edition", false).catch(() => {});
    }
    edition = null;
    afficher();
  } catch (err) {
    bandeau("Lecture impossible : " + err.message, "erreur");
  }
}

charger();
