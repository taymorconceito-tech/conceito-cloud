package instalador

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	coCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

	fim             = [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}
	classeAtalho    = windows.GUID{Data1: 0x00021401, Data4: fim} // CLSID_ShellLink
	interfaceAtalho = windows.GUID{Data1: 0x000214F9, Data4: fim} // IID_IShellLinkW
	interfaceGravar = windows.GUID{Data1: 0x0000010B, Data4: fim} // IID_IPersistFile
)

// Posição de cada método na tabela das interfaces, na ordem do shobjidl_core.h e do objidl.h.
const (
	metodoConsultar = 0 // IUnknown::QueryInterface
	metodoSoltar    = 2 // IUnknown::Release

	metodoPasta   = 9  // IShellLinkW::SetWorkingDirectory
	metodoIcone   = 17 // IShellLinkW::SetIconLocation
	metodoCaminho = 20 // IShellLinkW::SetPath

	metodoGravar = 6 // IPersistFile::Save
)

// objeto é um objeto COM: o primeiro campo aponta para a tabela de métodos.
type objeto struct{ metodos *[21]uintptr }

// Os endereços chegam como números: a diretiva impede que o Go mova o que eles apontam.
//
//go:uintptrescapes
func (o *objeto) chamar(metodo int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.metodos[metodo], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return resultado(r)
}

// resultado lê um HRESULT: negativo é falha.
func resultado(r uintptr) error {
	if int32(r) < 0 {
		return syscall.Errno(uint32(r))
	}
	return nil
}

// comCOM roda f com COM iniciado na thread, como o Windows pede para atalhos e ShellExecute.
func comCOM(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	return f()
}

func criarAtalho(atalho, programa, pasta, icone string) error {
	var textos [4]*uint16
	for i, s := range []string{atalho, programa, pasta, icone} {
		p, err := windows.UTF16PtrFromString(s)
		if err != nil {
			return err
		}
		textos[i] = p
	}
	return comCOM(func() error {
		const noProprioProcesso = 1 // CLSCTX_INPROC_SERVER
		var o, g *objeto
		r, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&classeAtalho)), 0, noProprioProcesso,
			uintptr(unsafe.Pointer(&interfaceAtalho)), uintptr(unsafe.Pointer(&o)))
		if err := resultado(r); err != nil {
			return err
		}
		defer func() { _ = o.chamar(metodoSoltar) }()
		if err := o.chamar(metodoCaminho, uintptr(unsafe.Pointer(textos[1]))); err != nil {
			return err
		}
		if err := o.chamar(metodoPasta, uintptr(unsafe.Pointer(textos[2]))); err != nil {
			return err
		}
		if err := o.chamar(metodoIcone, uintptr(unsafe.Pointer(textos[3])), 0); err != nil {
			return err
		}
		if err := o.chamar(metodoConsultar, uintptr(unsafe.Pointer(&interfaceGravar)), uintptr(unsafe.Pointer(&g))); err != nil {
			return err
		}
		defer func() { _ = g.chamar(metodoSoltar) }()
		err := g.chamar(metodoGravar, uintptr(unsafe.Pointer(textos[0])), 1)
		runtime.KeepAlive(textos)
		return err
	})
}
