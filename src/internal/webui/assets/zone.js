// Zone de texte des visionneuses : numeros de ligne, coloration, resultats
// de recherche et marques d'erreur, pour des fichiers de plusieurs Mo.
//
// Principe : une zone de saisie native (textarea), au texte transparent, pose
// au-dessus d'un calque qui affiche le meme texte colore. La saisie garde
// tout ce que le navigateur sait faire (curseur, selection, copier, annuler) ;
// le calque et la gouttiere des numeros ne construisent que les lignes
// visibles. Les deux partagent police, interligne et marges a l'identique.
//
// Au-dela de GRAND (texte tres volumineux), la zone de saisie est remplacee
// par une simple surface de defilement : lecture seule, la selection se
// limite aux lignes affichees.
"use strict";

// Mesure : chaque image recalcule toute la zone de saisie, environ 3 ms par Mo.
const GRAND = 4 * 1024 * 1024;
// Au-dela, le retour a la ligne est refuse : il oblige a mesurer chaque ligne.
const RETOUR_MAX_LIGNES = 5000;
const MARGE_HAUT = 8;
const MARGE_GAUCHE = 12;

const echapper = (s) => s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

class Zone {
  // options : colorer(ligne, i) -> [[debut, fin, classe], ...] ;
  // libelle(i) -> numero affiche ; pli(i) -> null | "ouvert" | "ferme" ;
  // auPli(i) ; auChangement() ; auCurseur() ; auDefilement().
  constructor(parent, options) {
    this.o = options || {};
    this.racine = document.createElement("div");
    this.racine.className = "zone";
    this.racine.innerHTML =
      '<div class="gouttiere" aria-hidden="true"><div class="gouttiere-int"></div></div>' +
      '<div class="corps"><div class="calque" aria-hidden="true"><div class="calque-int"></div></div>' +
      '<textarea class="saisie" spellcheck="false" autocomplete="off" wrap="off" aria-label="Contenu du fichier"></textarea>' +
      '<div class="defile" hidden><div class="espace"></div><div class="lignes"></div></div>' +
      '<div class="reperes" aria-hidden="true"></div></div>';
    parent.append(this.racine);
    this.gouttiere = this.racine.querySelector(".gouttiere-int");
    this.calque = this.racine.querySelector(".calque");
    this.calqueInt = this.racine.querySelector(".calque-int");
    this.saisie = this.racine.querySelector(".saisie");
    this.defile = this.racine.querySelector(".defile");
    this.espace = this.racine.querySelector(".espace");
    this.lignesSimples = this.racine.querySelector(".lignes");
    this.reperes = this.racine.querySelector(".reperes");

    this.lignes = [""];
    this.debuts = [0];
    this.numeros = true;
    this.retour = false;
    this.simple = false;
    this.resultats = [];      // [{ligne, debut, fin}] sur le texte entier
    this.courant = -1;
    this.erreur = 0;          // ligne en erreur (a partir de 1), 0 sinon
    this.lh = 21;

    this.saisie.addEventListener("input", () => {
      this.decouper(this.saisie.value);
      this.rendre();
      if (this.o.auChangement) this.o.auChangement();
    });
    const curseur = () => {
      if (this.o.auCurseur) this.o.auCurseur();
    };
    this.saisie.addEventListener("keyup", curseur);
    this.saisie.addEventListener("click", curseur);
    this.saisie.addEventListener("select", curseur);
    this.saisie.addEventListener("scroll", () => this.defiler());
    this.defile.addEventListener("scroll", () => this.defiler());
    this.saisie.addEventListener("keydown", (e) => this.touche(e));
    this.racine.querySelector(".gouttiere").addEventListener("click", (e) => {
      const p = e.target.closest("[data-pli]");
      if (p && this.o.auPli) this.o.auPli(Number(p.dataset.pli));
    });
    new ResizeObserver(() => this.rendre()).observe(this.racine);
  }

  // ---- contenu

  get texte() {
    return this.simple ? this.lignes.join("\n") : this.saisie.value;
  }

  definir(texte, garder) {
    const haut = this.defileur().scrollTop;
    const gauche = this.defileur().scrollLeft;
    this.simple = texte.length > GRAND;
    this.saisie.hidden = this.simple;
    this.calque.hidden = this.simple;
    this.defile.hidden = !this.simple;
    if (!this.simple) {
      this.saisie.value = texte;
    }
    this.decouper(texte);
    this.ajusterRetour();
    if (garder) {
      this.defileur().scrollTop = haut;
      this.defileur().scrollLeft = gauche;
    } else {
      this.defileur().scrollTop = 0;
      this.defileur().scrollLeft = 0;
      if (!this.simple) this.saisie.setSelectionRange(0, 0);
    }
    this.rendre();
  }

  decouper(texte) {
    this.lignes = texte.split("\n");
    this.debuts = new Array(this.lignes.length);
    let p = 0;
    for (let i = 0; i < this.lignes.length; i++) {
      this.debuts[i] = p;
      p += this.lignes[i].length + 1;
    }
    if (this.o.apresDecoupe) this.o.apresDecoupe(this.lignes);
  }

  set lectureSeule(v) {
    this.saisie.readOnly = v;
    this.racine.classList.toggle("lecture", v);
  }

  get lectureSeule() {
    return this.simple || this.saisie.readOnly;
  }

  definirApparence({ numeros, retour, police, taille, sombre }) {
    if (numeros !== undefined) this.numeros = numeros;
    if (retour !== undefined) this.retourVoulu = retour;
    if (police) this.racine.style.setProperty("--police-zone", `"${police}", "Cascadia Mono", Consolas, monospace`);
    if (taille) {
      this.taille = taille;
      this.racine.style.setProperty("--taille-zone", taille + "px");
    }
    if (sombre !== undefined) this.racine.classList.toggle("sombre", sombre);
    this.racine.classList.toggle("sans-numeros", !this.numeros);
    this.ajusterRetour();
    this.rendre();
  }

  // Le retour a la ligne n'est applique qu'aux textes de taille raisonnable.
  ajusterRetour() {
    this.retour = !!this.retourVoulu && !this.simple && this.lignes.length <= RETOUR_MAX_LIGNES;
    this.saisie.setAttribute("wrap", this.retour ? "soft" : "off");
    this.racine.classList.toggle("retour", this.retour);
  }

  get retourPossible() {
    return !this.simple && this.lignes.length <= RETOUR_MAX_LIGNES;
  }

  defileur() {
    return this.simple ? this.defile : this.saisie;
  }

  // ---- position

  ligneDe(offset) {
    let bas = 0;
    let haut = this.debuts.length - 1;
    while (bas < haut) {
      const m = (bas + haut + 1) >> 1;
      if (this.debuts[m] <= offset) bas = m;
      else haut = m - 1;
    }
    return bas;
  }

  curseur() {
    if (this.simple) {
      return { ligne: this.premiereVisible() + 1, colonne: 1, selection: 0 };
    }
    const d = this.saisie.selectionStart;
    const i = this.ligneDe(d);
    return { ligne: i + 1, colonne: d - this.debuts[i] + 1, selection: this.saisie.selectionEnd - d };
  }

  premiereVisible() {
    return Math.max(0, Math.floor((this.defileur().scrollTop - MARGE_HAUT) / this.lh));
  }

  // allerA place le curseur (ligne et colonne a partir de 1) et l'amene au
  // tiers de la hauteur visible.
  allerA(ligne, colonne, longueur, focus) {
    const i = Math.min(Math.max(ligne - 1, 0), this.lignes.length - 1);
    const d = this.debuts[i] + Math.min(Math.max((colonne || 1) - 1, 0), this.lignes[i].length);
    const el = this.defileur();
    if (this.retour) {
      const ligneEl = this.calqueInt.querySelector(`[data-i="${i}"]`);
      if (ligneEl) el.scrollTop = Math.max(0, ligneEl.offsetTop - el.clientHeight / 3);
    } else {
      const y = MARGE_HAUT + i * this.lh;
      if (y < el.scrollTop || y > el.scrollTop + el.clientHeight - 2 * this.lh) {
        el.scrollTop = Math.max(0, y - el.clientHeight / 3);
      }
    }
    if (!this.simple) {
      if (focus !== false) this.saisie.focus({ preventScroll: true });
      this.saisie.setSelectionRange(d, d + (longueur || 0));
      // setSelectionRange fait defiler le navigateur : on retablit le nôtre.
      if (!this.retour) {
        const y = MARGE_HAUT + i * this.lh;
        if (y < el.scrollTop || y > el.scrollTop + el.clientHeight - 2 * this.lh) {
          el.scrollTop = Math.max(0, y - el.clientHeight / 3);
        }
      }
    }
    this.rendre();
    if (this.o.auCurseur) this.o.auCurseur();
  }

  // ---- edition

  // inserer remplace la selection par un texte en gardant l'historique
  // d'annulation du navigateur.
  inserer(texte) {
    if (this.lectureSeule) return;
    this.saisie.focus();
    if (!document.execCommand("insertText", false, texte)) {
      this.saisie.setRangeText(texte, this.saisie.selectionStart, this.saisie.selectionEnd, "end");
      this.saisie.dispatchEvent(new Event("input"));
    }
  }

  // entourer place un texte avant et apres la selection (**gras**).
  entourer(avant, apres, defaut) {
    const s = this.saisie;
    const sel = s.value.slice(s.selectionStart, s.selectionEnd) || defaut || "";
    const debut = s.selectionStart;
    this.inserer(avant + sel + apres);
    s.setSelectionRange(debut + avant.length, debut + avant.length + sel.length);
  }

  // prefixer ajoute un prefixe au debut des lignes selectionnees (« - »).
  prefixer(prefixe) {
    const s = this.saisie;
    const i0 = this.ligneDe(s.selectionStart);
    const i1 = this.ligneDe(Math.max(s.selectionStart, s.selectionEnd - 1));
    const debut = this.debuts[i0];
    const fin = this.debuts[i1] + this.lignes[i1].length;
    const bloc = this.lignes.slice(i0, i1 + 1).map((l) => prefixe + l).join("\n");
    s.setSelectionRange(debut, fin);
    this.inserer(bloc);
  }

  touche(e) {
    if (e.key === "Tab" && !e.ctrlKey && !e.altKey && !this.lectureSeule) {
      e.preventDefault();
      this.inserer(this.o.tabulation || "\t");
    }
  }

  // ---- affichage

  defiler() {
    if (this.retour) {
      // Lignes deja toutes construites : seul le decalage change.
      const haut = this.saisie.scrollTop;
      this.calqueInt.style.transform = `translate(0, ${-haut}px)`;
      this.gouttiere.style.transform = `translateY(${-haut}px)`;
    } else {
      this.rendre();
    }
    if (this.o.auDefilement) this.o.auDefilement();
  }

  mesurer() {
    const cs = getComputedStyle(this.saisie);
    const lh = parseFloat(cs.lineHeight);
    if (lh > 0) this.lh = lh;
    const chiffres = String(this.lignes.length).length;
    this.racine.style.setProperty("--chiffres", Math.max(chiffres, 2));
  }

  rendre() {
    if (!this.racine.isConnected) return;
    // Toutes les lectures de mise en page avant la moindre ecriture : une
    // lecture apres une ecriture obligerait le navigateur a recalculer la
    // zone de saisie et ses Mo de texte.
    this.mesurer();
    const el = this.defileur();
    const haut = el.scrollTop;
    const gauche = el.scrollLeft;
    const hauteur = el.clientHeight;
    const largeurSaisie = this.retour ? this.saisie.clientWidth : 0;
    const ligneCurseur = !this.simple && document.activeElement === this.saisie ? this.ligneDe(this.saisie.selectionStart) : -1;
    const n = this.lignes.length;

    // Repartition des resultats de recherche par ligne.
    const parLigne = new Map();
    this.resultats.forEach((r, k) => {
      if (!parLigne.has(r.ligne)) parLigne.set(r.ligne, []);
      parLigne.get(r.ligne).push([r.debut, r.fin, k === this.courant ? "trouve courant" : "trouve"]);
    });
    const contenu = (i) => this.colorer(this.lignes[i], i, parLigne.get(i));
    const cibles = this.simple ? this.lignesSimples : this.calqueInt;

    if (this.retour) {
      // Toutes les lignes, dans le flux : leur hauteur vient du repli.
      cibles.style.width = largeurSaisie + "px";
      let html = "";
      for (let i = 0; i < n; i++) {
        html += `<div class="l${this.classeLigne(i, ligneCurseur)}" data-i="${i}">${contenu(i) || " "}</div>`;
      }
      cibles.innerHTML = html;
      cibles.style.transform = `translate(0, ${-haut}px)`;
      let g = "";
      for (const div of cibles.children) {
        const i = Number(div.dataset.i);
        g += this.numero(i, div.offsetTop, div.offsetHeight);
      }
      this.gouttiere.innerHTML = g;
      this.gouttiere.style.transform = `translateY(${-haut}px)`;
    } else {
      const premiere = Math.max(0, Math.floor((haut - MARGE_HAUT) / this.lh) - 3);
      const derniere = Math.min(n - 1, Math.ceil((haut + hauteur) / this.lh) + 3);
      let html = "";
      let g = "";
      for (let i = premiere; i <= derniere; i++) {
        const y = MARGE_HAUT + i * this.lh;
        html += `<div class="l${this.classeLigne(i, ligneCurseur)}" style="top:${y}px">${contenu(i)}</div>`;
        g += this.numero(i, y, this.lh);
      }
      cibles.innerHTML = html;
      this.gouttiere.innerHTML = g;
      this.gouttiere.style.transform = `translateY(${-haut}px)`;
      if (this.simple) {
        const large = this.lignes.reduce((m, l) => (l.length > m ? l.length : m), 0);
        this.espace.style.height = MARGE_HAUT * 2 + n * this.lh + "px";
        this.espace.style.width = `calc(${large}ch + 40px)`;
      } else {
        cibles.style.width = "";
        cibles.style.transform = `translate(${-gauche}px, ${-haut}px)`;
      }
    }
    this.rendreReperes();
  }

  classeLigne(i, ligneCurseur) {
    let c = "";
    if (this.erreur === i + 1) c += " erreur";
    if (i === ligneCurseur) c += " active";
    return c;
  }

  numero(i, y, h) {
    const pli = this.o.pli ? this.o.pli(i) : null;
    const libelle = this.o.libelle ? this.o.libelle(i) : i + 1;
    const marque = this.erreur === i + 1 ? '<span class="point">●</span>' : "";
    const fleche = pli ? `<span class="pli" data-pli="${i}" title="${pli === "ferme" ? "Déplier" : "Replier"}">${pli === "ferme" ? "▸" : "▾"}</span>` : "";
    return `<div class="n${this.erreur === i + 1 ? " erreur" : ""}" style="top:${y}px;height:${h}px">${marque}${libelle}${fleche}</div>`;
  }

  // colorer compose le HTML d'une ligne : coloration du mode et resultats de
  // recherche, sur des tranches de caracteres sans chevauchement.
  colorer(ligne, i, trouves) {
    if (ligne.length > 20000) {
      ligne = ligne.slice(0, 20000);
    }
    const jetons = this.o.colorer ? this.o.colorer(ligne, i) : [];
    if (!jetons.length && !trouves) return echapper(ligne);
    const classes = new Array(ligne.length).fill("");
    for (const [d, f, c] of jetons) {
      for (let k = d; k < f && k < ligne.length; k++) classes[k] = c;
    }
    for (const [d, f, c] of trouves || []) {
      for (let k = d; k < f && k < ligne.length; k++) classes[k] = classes[k] ? classes[k] + " " + c : c;
    }
    let html = "";
    let k = 0;
    while (k < ligne.length) {
      let j = k + 1;
      while (j < ligne.length && classes[j] === classes[k]) j++;
      const t = echapper(ligne.slice(k, j));
      html += classes[k] ? `<span class="${classes[k]}">${t}</span>` : t;
      k = j;
    }
    return html;
  }

  // Reperes de la barre de defilement : resultats et erreur.
  rendreReperes() {
    const n = Math.max(this.lignes.length, 1);
    let html = "";
    const vus = new Set();
    for (const r of this.resultats) {
      const p = Math.round((r.ligne / n) * 200);
      if (vus.has(p)) continue;
      vus.add(p);
      html += `<span class="r" style="top:${(r.ligne / n) * 100}%"></span>`;
      if (vus.size > 400) break;
    }
    if (this.erreur) html += `<span class="r erreur" style="top:${((this.erreur - 1) / n) * 100}%"></span>`;
    this.reperes.innerHTML = html;
  }

  // ---- recherche

  chercher(requete, casse) {
    this.resultats = [];
    this.courant = -1;
    if (requete) {
      const q = casse ? requete : requete.toLowerCase();
      for (let i = 0; i < this.lignes.length && this.resultats.length < 10000; i++) {
        const l = casse ? this.lignes[i] : this.lignes[i].toLowerCase();
        let p = l.indexOf(q);
        while (p >= 0) {
          this.resultats.push({ ligne: i, debut: p, fin: p + q.length });
          p = l.indexOf(q, p + q.length);
        }
      }
    }
    this.rendre();
    return this.resultats.length;
  }

  // suivant va au resultat suivant (sens 1) ou precedent (-1) depuis le
  // curseur.
  suivant(sens) {
    if (!this.resultats.length) return -1;
    if (this.courant < 0) {
      const c = this.curseur();
      const pos = (c.ligne - 1) * 1e6 + c.colonne - 1;
      const k = this.resultats.findIndex((r) => r.ligne * 1e6 + r.debut >= pos);
      this.courant = sens > 0 ? (k < 0 ? 0 : k) : (k <= 0 ? this.resultats.length - 1 : k - 1);
    } else {
      this.courant = (this.courant + sens + this.resultats.length) % this.resultats.length;
    }
    const r = this.resultats[this.courant];
    this.allerA(r.ligne + 1, r.debut + 1, r.fin - r.debut, false);
    return this.courant;
  }
}
