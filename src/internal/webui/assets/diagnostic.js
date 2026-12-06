// Page de diagnostic : verifie le pont de messages et l'isolement reseau.
"use strict";

const $ = (id) => document.getElementById(id);

function afficher(id, texte, classe) {
  const el = $(id);
  el.textContent = texte;
  el.className = el.className.replace(/\b(ok|attention|erreur)\b/g, "").trim();
  if (classe) {
    el.classList.add(classe);
  }
}

pw.on("diag.ouverture", (d) => afficher("ouverture", d.ms + " ms"));

async function charger() {
  try {
    const info = await pw.call("diag.info");
    afficher("version", info.version);
    afficher("runtime", info.runtime);
    afficher("dossier", info.dossier);
    afficher("etat", "Pont actif");
  } catch (err) {
    afficher("etat", "Pont indisponible", "erreur");
    afficher("message", err.message, "erreur");
  }
}

async function mesurer() {
  const n = 50;
  const debut = performance.now();
  for (let i = 0; i < n; i++) {
    await pw.call("diag.ping", { i });
  }
  const moyenne = (performance.now() - debut) / n;
  afficher("ping", moyenne.toFixed(2).replace(".", ",") + " ms");
}

async function testerReseau() {
  try {
    await fetch("https://www.microsoft.com/", { mode: "no-cors" });
    afficher("reseau", "Non bloquee", "erreur");
  } catch {
    afficher("reseau", "Bloquee", "ok");
  }
}

$("mesurer").addEventListener("click", mesurer);
$("fermer").addEventListener("click", () => pw.call("diag.fermer"));

charger().then(mesurer);
testerReseau();
