//go:build !windows

package main

import "io"

// Fora do Windows o programa só roda em desenvolvimento.
func ocultarDigitacao(io.Reader) func() { return func() {} }
