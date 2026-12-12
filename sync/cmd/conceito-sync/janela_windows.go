package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"

	"conceito-cloud/sync/internal/bandeja"
)

const comJanelas = true

// noTerminal diz se a pessoa digitou o comando num terminal. O programa é gerado sem janela preta
// própria; num terminal, escreve no dele.
var noTerminal = ligarAoTerminal()

func ligarAoTerminal() bool {
	const doPai = ^uintptr(0) // ATTACH_PARENT_PROCESS
	if r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(doPai); r == 0 {
		return false
	}
	for _, saida := range []**os.File{&os.Stdout, &os.Stderr} {
		// Se a saída foi desviada para um arquivo, fica como está.
		if _, err := (*saida).Stat(); err == nil {
			continue
		}
		if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
			*saida = f
		}
	}
	return true
}

// falhaAoAbrir mostra o erro numa janela: aberto com o Windows, não há terminal para lê-lo.
func falhaAoAbrir(err error) error {
	if err == nil {
		return nil
	}
	if noTerminal {
		return err
	}
	if errors.Is(err, bandeja.ErrJaRodando) {
		err = errors.New("o programa já está aberto: procure o ícone ao lado do relógio")
	}
	texto, e := windows.UTF16PtrFromString(err.Error())
	if e != nil {
		return err
	}
	titulo, _ := windows.UTF16PtrFromString("Conceito Cloud")
	_, _ = windows.MessageBox(0, texto, titulo, windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
	return err
}
