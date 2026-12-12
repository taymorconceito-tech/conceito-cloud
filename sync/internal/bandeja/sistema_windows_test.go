package bandeja

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Só o desligamento cancelado é engolido; o de verdade e o resto chegam a quem já tratava.
func TestFiltroDoDesligamentoCancelado(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	classe, _ := windows.UTF16PtrFromString("STATIC")
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(classe)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer func() { _, _, _ = user32.NewProc("DestroyWindow").Call(h) }()

	const outra = 0x8001 // WM_APP + 1
	var chegou [][2]uintptr
	_, _, _ = setWindowLongPtr.Call(h, ^uintptr(3), windows.NewCallback(func(_, m, w, _ uintptr) uintptr {
		if m == mensagemFimDaSessao || m == outra {
			chegou = append(chegou, [2]uintptr{m, w})
		}
		return 7
	}))
	filtrarDesligamentoCancelado(h)

	enviar := user32.NewProc("SendMessageW")
	for _, m := range [][2]uintptr{{mensagemFimDaSessao, 0}, {outra, 0}, {mensagemFimDaSessao, 1}} {
		_, _, _ = enviar.Call(h, m[0], m[1], 0)
	}
	if quer := [][2]uintptr{{outra, 0}, {mensagemFimDaSessao, 1}}; !slices.Equal(chegou, quer) {
		t.Errorf("chegou %v, queria %v", chegou, quer)
	}
}
