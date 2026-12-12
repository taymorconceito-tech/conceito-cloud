//go:build !windows

package main

// comJanelas: fora do Windows os comandos usam só o terminal.
const comJanelas = false

func falhaAoAbrir(err error) error { return err }
