//go:build !windows

package instalador

import "errors"

// VersaoInstalada só existe no Windows.
func VersaoInstalada() string { return "" }

// Instalar só existe no Windows.
func Instalar(string) error { return errors.ErrUnsupported }

// Abrir só existe no Windows.
func Abrir(...string) error { return errors.ErrUnsupported }

// Desinstalar só existe no Windows.
func Desinstalar(string) error { return errors.ErrUnsupported }
