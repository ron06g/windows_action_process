Cahier des Charges Technique & FonctionnelProjet : ProcWatch (Gestionnaire d'événements de processus)1. Présentation du ProjetProcWatch est un utilitaire léger fonctionnant en arrière-plan sous Windows. Il surveille l'apparition et la disparition de processus cibles afin d'exécuter des scripts ou commandes système définis (actions Start et Stop). L'application s'administre entièrement via la zone de notification Windows (Systray) et s'appuie sur un fichier de configuration JSON.2. Spécifications Techniques2.1 Stack & EnvironnementLangage : Go (Golang) $1.21+$Système cible : Windows (x64)Format de livraison : Fichier exécutable unique .exe autonome (compilé sans console apparente -ldflags="-H windowsgui").Consommation cible : Empreinte mémoire $< 15 \text{ Mo}$ RAM, processeur $< 0.5\%$.2.2 Dépendances / Packages Go RecommandésSystray : [github.com/getlantern/systray](https://github.com/getlantern/systray)UI (Popups & Dialogs) : [github.com/lxn/walk](https://github.com/lxn/walk) ou [github.com/ncruces/zenity](https://github.com/ncruces/zenity) (pour les boîtes de dialogue natives d'ouverture de fichiers).Processus Windows : golang.org/x/sys/windows ou [github.com/shirou/gopsutil/v3/process](https://github.com/shirou/gopsutil/v3/process) (pour la récupération de la liste et des arguments de ligne de commande).3. Découpage Fonctionnel+-------------------------------------------------------------+
|                         ProcWatch                           |
+-------------------------------------------------------------+
   |
   +--> [1] Module Systray (Menu contextuel dans la barre des tâches)
   |
   +--> [2] Module GUI (Popup d'ajout/édition de watcher + sélecteurs)
   |
   +--> [3] Engine de Surveillance (Boucle / Ticker asynchrone)
   |
   +--> [4] Gestionnaire de Config (Lecture / Écriture config.json)
3.1 Module SystrayL'application ne possède pas de fenêtre principale permanente. Elle vit dans la zone de notification Windows.Icône : Icône native ou .ico embarquée dans le binaire via go:embed.Menu contextuel (Clic droit) :Ajouter un suivi... $\rightarrow$ Ouvre la popup de création.Éditer la configuration... $\rightarrow$ Ouvre config.json dans le texte par défaut ou affiche la liste.Recharger la configuration $\rightarrow$ Force la relecture de config.json.Activer/Désactiver la surveillance $\rightarrow$ Toggle de l'état global.Quitter $\rightarrow$ Arrête la boucle de suivi et ferme l'application.3.2 Module GUI (Popup "Ajouter un suivi")Lors du clic sur Ajouter un suivi, une fenêtre modale s'affiche avec les champs suivants :Nom de la règle : Champ texte libre (ex: "Steam Big Picture").Sélection du Processus :Champ texte (lecture seule ou éditable).Bouton "Sélectionner un processus..." $\rightarrow$ Ouvre une popup listant les processus Windows en cours d'exécution (triés par ordre alphabétique, filtrés par .exe).Filtre Arguments (Optionnel) : Champ texte pour cibler un argument spécifique (ex: -bigpicture ou -gamepadui).Commande / Script Start :Champ texte avec le chemin complet.Bouton "Parcourir..." $\rightarrow$ Boîte de dialogue Windows d'ouverture de fichier (.bat, .ps1, .exe, .cmd).Commande / Script Stop :Champ texte avec le chemin complet.Bouton "Parcourir..." $\rightarrow$ Boîte de dialogue Windows.Boutons d'action : Enregistrer et Annuler.3.3 Engine de Surveillance (Moteur de Suivi)Le moteur s'exécute dans une Goroutine dédiée.Fréquence de vérification : Intervalle configurable (par défaut : toutes les 2 secondes via un time.Ticker).Algorithme de détection :À chaque cycle, le moteur récupère la liste des processus actifs.Pour chaque règle active dans la configuration :Condition START : Si le processus (process_name + cmd_filter) est détecté ET que l'état interne de la règle était is_running = false :Passer is_running = true.Exécuter la commande/script start_script de manière asynchrone (non-bloquante pour la boucle).Condition STOP : Si le processus n'est plus détecté ET que l'état interne de la règle était is_running = true :Passer is_running = false.Exécuter la commande/script stop_script de manière asynchrone.3.4 Format de Configuration (config.json)Le fichier config.json est situé dans le même répertoire que l'exécutable (ou dans %APPDATA%\ProcWatch).JSON{
  "poll_interval_seconds": 2,
  "notifications_enabled": true,
  "watchers": [
    {
      "id": "rule-001",
      "name": "Steam Big Picture TV Switch",
      "process_name": "steam.exe",
      "cmd_filter": "-bigpicture",
      "start_script": "C:\\Tools\\DisplaySwitch\\tv_on.bat",
      "stop_script": "C:\\Tools\\DisplaySwitch\\tv_off.bat",
      "enabled": true
    }
  ]
}
4. Structures de Données Go (Exemple d'Architecture)Gopackage main

type Config struct {
	PollIntervalSeconds int       `json:"poll_interval_seconds"`
	Notifications       bool      `json:"notifications_enabled"`
	Watchers            []Watcher `json:"watchers"`
}

type Watcher struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ProcessName string `json:"process_name"`
	CmdFilter   string `json:"cmd_filter,omitempty"`
	StartScript string `json:"start_script"`
	StopScript  string `json:"stop_script"`
	Enabled     bool   `json:"enabled"`
	
	// État interne (non exporté dans le JSON)
	isRunning   bool   `json:"-"`
}
5. Exigences Qualité & Cas LimitesExécution non bloquante : L'appel aux scripts start_script et stop_script doit impérativement se faire dans des goroutines isolées (exec.Command(...)) pour ne pas figer la boucle de surveillance en cas de script long.Robustesse de détection :La recherche de processus doit être insensible à la casse (steam.exe == Steam.exe).Gérer les cas où le processus réclame des droits administrateur (capturer les erreurs de permission lors du listing des arguments sans faire crasher l'app).Persistance des données : L'ajout d'une règle via la GUI doit immédiatement mettre à jour le fichier config.json de façon atomique.6. Commande de CompilPour obtenir le binaire autonome sans fenêtre de console Windows :Bashgo build -ldflags="-H windowsgui -s -w" -o ProcWatch.exe main.go