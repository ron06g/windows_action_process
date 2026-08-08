package engine

import "slices"

// EventOptions decrit la couverture demandee a la source d'evenements. Les
// criteres des regles actives y sont transmis pour que le filtrage ait lieu
// a la source : un evenement etranger aux regles ne doit pas reveiller le
// moteur, ni meme, autant que possible, etre livre au processus.
type EventOptions struct {
	// ProcessNames est la liste des noms de processus vises par au moins une
	// regle active, sous leurs formes indexees (normalisees, avec et sans
	// .exe). La source restreint sa souscription a ces noms.
	ProcessNames []string
	// WindowTitles est la liste des criteres de titre (syntaxe TextFilter :
	// sous-chaine insensible a la casse ou "re:") des regles actives qui en
	// dependent. Vide, les fenetres ne sont pas surveillees du tout.
	WindowTitles []string
}

// equal compare deux couvertures. Les listes sont triees et dedoublonnees a
// la construction (eventOptions), la comparaison element a element suffit.
func (o EventOptions) equal(p EventOptions) bool {
	return slices.Equal(o.ProcessNames, p.ProcessNames) &&
		slices.Equal(o.WindowTitles, p.WindowTitles)
}

// EventSource est une souscription aux notifications du systeme : plutot que
// de scruter l'inventaire a intervalle fixe, le moteur est reveille quand un
// processus surveille apparait ou disparait (et, sur demande, quand une
// fenetre dont le titre correspond a une regle apparait, disparait ou change).
//
// La source ne detecte rien elle-meme : chaque notification declenche, apres
// anti-rafale, exactement le meme cycle de verification qu'en scrutation. La
// methode de recherche (nom, titre de fenetre, filtre d'arguments) est donc
// strictement identique dans les deux modes.
type EventSource interface {
	// Subscribe demarre la souscription. wake est appele a chaque evenement
	// pertinent, depuis des goroutines internes a la source ; name est le nom
	// du processus concerne, ou vide si l'evenement n'est pas attribuable a
	// un processus (evenement de fenetre par exemple). wake ne doit jamais
	// bloquer.
	Subscribe(opts EventOptions, wake func(name string)) error
	// Unsubscribe arrete la souscription. Idempotent.
	Unsubscribe()
}
