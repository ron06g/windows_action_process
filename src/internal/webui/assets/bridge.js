// Pont entre une page et ProcWatch.
//
//   pw.call("methode", donnees) -> Promise de la reponse de Go
//   pw.on("evenement", fonction) -> abonnement aux evenements pousses par Go
//
// Les messages transitent par window.chrome.webview, fourni par WebView2 :
// aucune connexion reseau n'est en jeu.
"use strict";

(() => {
  const webview = window.chrome && window.chrome.webview;
  const pending = new Map();
  const listeners = new Map();
  let nextId = 1;
  let dernierEtatModifie = false;

  if (webview) {
    webview.addEventListener("message", (e) => {
      const m = e.data;
      if (!m || typeof m !== "object") {
        return;
      }
      if (typeof m.id === "number") {
        const p = pending.get(m.id);
        if (p) {
          pending.delete(m.id);
          if (m.ok) {
            p.resolve(m.data);
          } else {
            p.reject(new Error(m.error || "erreur inconnue"));
          }
        }
        return;
      }
      if (typeof m.event === "string") {
        for (const fn of listeners.get(m.event) || []) {
          try {
            fn(m.data);
          } catch (err) {
            console.error(err);
          }
        }
      }
    });
  }

  window.pw = Object.freeze({
    call(method, data) {
      if (!webview) {
        return Promise.reject(new Error("page ouverte hors de ProcWatch"));
      }
      return new Promise((resolve, reject) => {
        const id = nextId++;
        pending.set(id, { resolve, reject });
        webview.postMessage({ id, method, data });
      });
    },
    on(event, fn) {
      if (!listeners.has(event)) {
        listeners.set(event, []);
      }
      listeners.get(event).push(fn);
    },
    // Signale des modifications non enregistrees : ProcWatch demandera
    // confirmation si l'utilisateur ferme la fenetre.
    modifie(etat) {
      etat = !!etat;
      if (etat !== dernierEtatModifie) {
        dernierEtatModifie = etat;
        window.pw.call("webui.modifie", etat).catch(() => {});
      }
    },
  });
})();
