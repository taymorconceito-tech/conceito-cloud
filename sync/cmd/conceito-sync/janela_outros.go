//go:build !windows

package main

import (
	"fmt"
	"io"
)

func cliqueDuplo() bool { return false }

func soltarJanela() {}

func falhaAoAbrir(err error) error { return err }

func perguntarNaJanela(string) bool { return true }

func avisarNaJanela(saida io.Writer, texto string) { fmt.Fprintln(saida, texto) }
