package engine

// EventOptions decrit la couverture demandee a la source d'evenements.
// Les processus sont toujours surveilles ; les fenetres ne le sont que si au
// moins une regle filtre sur un titre, car ces evenements sont bien plus
// frequents.
type EventOptions struct {
	Windows bool
}

// EventSource est une souscription aux notifications du systeme : plutot que
// de scruter l'inventaire a intervalle fixe, le moteur est reveille quand un
// processus apparait ou disparait (et, sur demande, quand une fenetre change).
//
// La source ne detecte rien elle-meme : chaque notification declenche, apres
// anti-rafale, exactement le meme cycle de verification qu'en scrutation. La
// methode de recherche (nom, titre de fenetre, filtre d'arguments) est donc
// strictement identique dans les deux modes.
type EventSource interface {
	// Subscribe demarre la souscription. wake est appele a chaque evenement,
	// depuis des goroutines internes a la source ; name est le nom du
	// processus concerne, ou vide si l'evenement n'est pas attribuable a un
	// processus (evenement de fenetre par exemple). wake ne doit jamais
	// bloquer.
	Subscribe(opts EventOptions, wake func(name string)) error
	// Unsubscribe arrete la souscription. Idempotent.
	Unsubscribe()
}
