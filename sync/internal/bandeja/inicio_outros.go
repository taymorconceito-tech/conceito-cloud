//go:build !windows

package bandeja

import "errors"

// IniciaComWindows só existe no Windows.
func IniciaComWindows() (bool, error) { return false, errors.ErrUnsupported }

// IniciarComWindows só existe no Windows.
func IniciarComWindows(bool, ...string) error { return errors.ErrUnsupported }
