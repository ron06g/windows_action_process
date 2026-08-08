//go:build !windows

package autostart

import "errors"

var errUnsupported = errors.New("demarrage automatique disponible uniquement sous Windows")

func Enabled(string) (bool, string, error) { return false, "", nil }

func Enable(string, string) error { return errUnsupported }

func Disable(string) error { return errUnsupported }
