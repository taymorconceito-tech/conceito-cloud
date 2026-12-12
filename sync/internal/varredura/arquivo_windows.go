package varredura

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// abrirParaLer compartilha tudo, inclusive exclusão: o os.Open impediria a pessoa de renomear ou
// salvar por cima do arquivo enquanto o hash é calculado. Também não segue um link que tenha
// tomado o lugar do arquivo.
func abrirParaLer(caminho string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(longo(caminho))
	if err != nil {
		return nil, &fs.PathError{Op: "abrir", Path: caminho, Err: err}
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_SEQUENTIAL_SCAN, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "abrir", Path: caminho, Err: err}
	}
	return os.NewFile(uintptr(h), caminho), nil
}

// longo põe o prefixo que libera caminhos de mais de 260 caracteres. Exige caminho absoluto e
// limpo, como os de filepath.Join.
func longo(caminho string) string {
	switch {
	case strings.HasPrefix(caminho, `\\?\`), strings.HasPrefix(caminho, `\\.\`):
		return caminho
	case strings.HasPrefix(caminho, `\\`):
		return `\\?\UNC\` + caminho[2:]
	}
	return `\\?\` + caminho
}

// bloqueado: outro programa está com o arquivo aberto só para ele.
func bloqueado(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// soNaNuvem reconhece o arquivo "só online" do OneDrive e parecidos: ler o conteúdo baixaria tudo.
func soNaNuvem(info fs.FileInfo) bool {
	const fora = windows.FILE_ATTRIBUTE_OFFLINE | windows.FILE_ATTRIBUTE_RECALL_ON_OPEN | windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&fora != 0
}

// ocultar é só aparência: se falhar, a marca funciona do mesmo jeito.
func ocultar(caminho string) {
	if p, err := windows.UTF16PtrFromString(caminho); err == nil {
		_ = windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_HIDDEN)
	}
}
