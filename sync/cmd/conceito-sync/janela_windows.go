package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"

	"conceito-cloud/sync/internal/bandeja"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	freeConsole           = kernel32.NewProc("FreeConsole")
)

// cliqueDuplo diz se a janela preta é só deste programa: foi o Windows que a abriu, no clique duplo
// ou ao iniciar a sessão, e não a pessoa num terminal.
func cliqueDuplo() bool {
	var ids [2]uint32
	n, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

// soltarJanela fecha a janela preta, se for só nossa. Num terminal, solta o programa dele.
func soltarJanela() { _, _, _ = freeConsole.Call() }

// falhaAoAbrir mostra o erro numa janela: aberto com o Windows, não há terminal para lê-lo.
func falhaAoAbrir(err error) error {
	if errors.Is(err, bandeja.ErrJaRodando) && cliqueDuplo() {
		err = errors.New("o programa já está aberto: procure o ícone ao lado do relógio")
	}
	if !cliqueDuplo() {
		return err
	}
	texto, e := windows.UTF16PtrFromString(err.Error())
	if e != nil {
		return err
	}
	titulo, _ := windows.UTF16PtrFromString("Conceito Cloud")
	_, _ = windows.MessageBox(0, texto, titulo, windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
	return err
}
