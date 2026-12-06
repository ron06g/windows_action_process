//go:build windows

package ui

import (
	"strconv"
	"strings"

	"procwatch/internal/config"
)

// formatSeconds affiche une duree en secondes avec la virgule decimale
// francaise : "2 s", "0,5 s".
func formatSeconds(s float64) string {
	return strings.Replace(strconv.FormatFloat(s, 'f', -1, 64), ".", ",", 1) + " s"
}

// detectionSummary resume le mode de detection pour les libelles d'etat.
func detectionSummary(cfg config.Config) string {
	if cfg.DetectionMode.Normalized() == config.DetectEvents {
		return "evenements Windows"
	}
	return "scrutation toutes les " + formatSeconds(cfg.PollIntervalSeconds)
}
