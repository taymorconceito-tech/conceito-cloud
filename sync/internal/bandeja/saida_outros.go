//go:build !windows

package bandeja

import "context"

// AoPedirSaida só existe no Windows, onde há instalador.
func AoPedirSaida(string, context.CancelFunc) {}

// PedirSaida só existe no Windows.
func PedirSaida(string) error { return nil }
