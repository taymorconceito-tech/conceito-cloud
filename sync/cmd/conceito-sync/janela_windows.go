package main

import (
	"errors"
	"fmt"
	"io"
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
	if err == nil {
		return nil
	}
	if errors.Is(err, bandeja.ErrJaRodando) && cliqueDuplo() {
		err = errors.New("o programa já está aberto: procure o ícone ao lado do relógio")
	}
	if !cliqueDuplo() {
		return err
	}
	mostrar(err.Error(), windows.MB_ICONWARNING)
	return err
}

// mostrar devolve o botão escolhido, ou 0 se a janela não abrir.
func mostrar(texto string, tipo uint32) int32 {
	t, err := windows.UTF16PtrFromString(texto)
	if err != nil {
		return 0
	}
	titulo, _ := windows.UTF16PtrFromString("Conceito Cloud")
	r, _ := windows.MessageBox(0, t, titulo, tipo|windows.MB_SETFOREGROUND)
	return r
}

// perguntarNaJanela só pergunta a quem clicou: quem digitou o comando já decidiu.
func perguntarNaJanela(texto string) bool {
	const ok = 1 // IDOK
	return !cliqueDuplo() || mostrar(texto, windows.MB_OKCANCEL|windows.MB_ICONQUESTION) == ok
}

func avisarNaJanela(saida io.Writer, texto string) {
	if cliqueDuplo() {
		mostrar(texto, windows.MB_ICONINFORMATION)
		return
	}
	fmt.Fprintln(saida, texto)
}
