package main

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// ocultarDigitacao desliga o eco do console e devolve como religar.
func ocultarDigitacao(entrada io.Reader) func() {
	f, ok := entrada.(*os.File)
	if !ok {
		return func() {}
	}
	h := windows.Handle(f.Fd())
	var modo uint32
	if windows.GetConsoleMode(h, &modo) != nil || windows.SetConsoleMode(h, modo&^windows.ENABLE_ECHO_INPUT) != nil {
		return func() {} // entrada redirecionada: não há eco
	}
	return func() { _ = windows.SetConsoleMode(h, modo) }
}
