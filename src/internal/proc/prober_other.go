//go:build !windows

package proc

import "log/slog"

// systemProber n'existe que pour conserver la compilation et l'execution des
// tests unitaires hors Windows (integration continue Linux, poste de dev macOS).
type systemProber struct{}

// NewSystemProber retourne un inventaire inoperant sur les plateformes non
// Windows.
func NewSystemProber(_ *slog.Logger) Prober { return systemProber{} }

func (systemProber) List() ([]Process, error) { return nil, ErrUnsupportedPlatform }

func (systemProber) Cmdline(int32) (string, error) { return "", ErrUnsupportedPlatform }

func (systemProber) Windows() ([]Window, error) { return nil, ErrUnsupportedPlatform }
