package execucao

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/varredura"
)

// nomeNoDisco pergunta ao Windows como o nome está escrito. Os nomes já conferidos não têm
// curingas.
func nomeNoDisco(pasta, nome string) (string, error) {
	p, err := windows.UTF16PtrFromString(varredura.Longo(filepath.Join(pasta, nome)))
	if err != nil {
		return "", err
	}
	var dados windows.Win32finddata
	h, err := windows.FindFirstFile(p, &dados)
	if err != nil {
		return "", &fs.PathError{Op: "procurar", Path: filepath.Join(pasta, nome), Err: err}
	}
	windows.FindClose(h)
	real := windows.UTF16ToString(dados.FileName[:])
	// O nome curto de outro arquivo (PROGRA~1) também é achado.
	if modelo.Chave(real) != modelo.Chave(nome) {
		return "", fmt.Errorf("o Windows usa o nome %q para %q", nome, real)
	}
	return real, nil
}

// moverSemTrocar falha se já houver algo no destino.
func moverSemTrocar(de, para string) error {
	d, err := windows.UTF16PtrFromString(varredura.Longo(de))
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(varredura.Longo(para))
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(d, p, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &fs.PathError{Op: "mover", Path: de, Err: err}
	}
	return nil
}

// emUso: outro programa está com o arquivo, ou algo dentro da pasta, aberto. O Windows responde
// "acesso negado" ao mover uma pasta nessa situação.
func emUso(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, fs.ErrExist)
}

var shFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// operacaoDoShell é a SHFILEOPSTRUCTW de 64 bits.
type operacaoDoShell struct {
	janela         uintptr
	funcao         uint32
	de, para       *uint16
	opcoes         uint16
	abortada       int32
	nomes          uintptr
	tituloDaJanela *uint16
}

// naLixeira tenta a lixeira do Windows e diz se conseguiu. Só em disco fixo: nos outros não há
// lixeira, e o Windows apagaria de vez. Ela também não aceita caminhos longos.
func naLixeira(abs string) bool {
	if unsafe.Sizeof(uintptr(0)) != 8 || len(abs) >= windows.MAX_PATH {
		return false
	}
	volume, err := windows.UTF16PtrFromString(filepath.VolumeName(abs) + `\`)
	if err != nil || windows.GetDriveType(volume) != windows.DRIVE_FIXED {
		return false
	}
	lista, err := syscall.UTF16FromString(abs)
	if err != nil {
		return false
	}
	lista = append(lista, 0) // a lista termina com dois zeros
	const (
		excluir       = 3
		silencioso    = 0x0004 | 0x0010 | 0x0200 | 0x0400 // sem progresso, perguntas nem erros
		permiteVoltar = 0x0040
	)
	op := operacaoDoShell{funcao: excluir, de: &lista[0], opcoes: silencioso | permiteVoltar}
	r, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	return r == 0 && op.abortada == 0
}
