package bandeja

import (
	"context"
	"os"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	sinalDeAtalho = "&"
	prazoDaBarra  = 2 * time.Minute
	mensagemSair  = 0x0012 // WM_QUIT
	idOK          = 1

	mensagemFimDaSessao = 0x0016 // WM_ENDSESSION
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	findWindow        = user32.NewProc("FindWindowW")
	postThreadMessage = user32.NewProc("PostThreadMessageW")
	findWindowEx      = user32.NewProc("FindWindowExW")
	getWindowLongPtr  = user32.NewProc("GetWindowLongPtrW")
	setWindowLongPtr  = user32.NewProc("SetWindowLongPtrW")
	callWindowProc    = user32.NewProc("CallWindowProcW")
	classeDaBarra, _  = windows.UTF16PtrFromString("Shell_TrayWnd")
	classeDoIcone, _  = windows.UTF16PtrFromString("SystrayClass") // a da biblioteca
	tituloDasJanelas  = windows.StringToUTF16Ptr(tituloDoPrograma)
	verboAbrir        = windows.StringToUTF16Ptr("open")
)

func dadosDoIcone(f figura) []byte { return emICO(f, tamanhosDoICO...) }

// esperarBarra espera a barra de tarefas existir: quando o programa inicia junto com o Windows, ele
// pode chegar antes dela, e a biblioteca não tenta de novo.
func esperarBarra(ctx context.Context) error {
	limite := time.Now().Add(prazoDaBarra)
	for {
		if h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(classeDaBarra)), 0); h != 0 {
			return nil
		}
		if time.Now().After(limite) {
			return ErrSemIcone
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// ignorarDesligamentoCancelado evita que o ícone suma quando a pessoa desiste de desligar. O Windows
// manda WM_ENDSESSION também nesse caso, com wParam zero, e a biblioteca encerra sem olhar para ele.
// Se a janela da biblioteca não for achada, tudo segue como antes e Rodar devolve ErrFimDaSessao.
func ignorarDesligamentoCancelado() {
	var h uintptr
	for {
		h, _, _ = findWindowEx.Call(0, h, uintptr(unsafe.Pointer(classeDoIcone)), 0)
		if h == 0 {
			return
		}
		// Outros programas usam a mesma biblioteca e a mesma classe.
		var processo uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(h), &processo)
		if processo == windows.GetCurrentProcessId() {
			filtrarDesligamentoCancelado(h)
			return
		}
	}
}

// filtrarDesligamentoCancelado põe na frente do tratamento de mensagens da janela um que só engole
// o desligamento cancelado.
func filtrarDesligamentoCancelado(h uintptr) {
	if setWindowLongPtr.Find() != nil { // não existe no Windows de 32 bits
		return
	}
	const tratamento = ^uintptr(3) // GWLP_WNDPROC, -4
	anterior, _, _ := getWindowLongPtr.Call(h, tratamento)
	if anterior == 0 {
		return
	}
	_, _, _ = setWindowLongPtr.Call(h, tratamento, windows.NewCallback(func(h, mensagem, w, l uintptr) uintptr {
		if uint32(mensagem) == mensagemFimDaSessao && w == 0 {
			return 0
		}
		r, _, _ := callWindowProc.Call(anterior, h, mensagem, w, l)
		return r
	}))
}

// interruptor devolve como encerrar, de outra thread, o laço de mensagens ou a janela da thread
// atual.
func interruptor() func() {
	id := windows.GetCurrentThreadId()
	return func() { _, _, _ = postThreadMessage.Call(uintptr(id), mensagemSair, 0, 0) }
}

type sistemaReal struct{ argumentos []string }

// abrir entrega o alvo direto ao Windows, sem linha de comando. Recebe só a pasta e o endereço da
// configuração, já conferidos em Rodar.
func (sistemaReal) abrir(alvo string) error {
	if !ehEndereco(alvo) {
		if i, err := os.Stat(alvo); err != nil || !i.IsDir() {
			return errSemPasta
		}
		// Sem a barra no fim, "C:\Nuvem" poderia abrir um "C:\Nuvem.exe" ao lado.
		if !os.IsPathSeparator(alvo[len(alvo)-1]) {
			alvo += `\`
		}
	}
	p, err := windows.UTF16PtrFromString(alvo)
	if err != nil {
		return err
	}
	// O Windows pede COM iniciado na thread que chama ShellExecute.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	return windows.ShellExecute(0, verboAbrir, p, nil, nil, windows.SW_SHOWNORMAL)
}

func (sistemaReal) confirmar(ctx context.Context, texto string) bool {
	// Cancelar é o botão padrão e também o que Esc e o X fazem.
	return janela(ctx, texto, windows.MB_OKCANCEL|windows.MB_DEFBUTTON2|windows.MB_ICONWARNING) == idOK
}

func (sistemaReal) avisar(ctx context.Context, texto string) {
	janela(ctx, texto, windows.MB_OK|windows.MB_ICONINFORMATION)
}

// janela devolve o botão escolhido, ou 0 se ctx terminar antes.
func janela(ctx context.Context, texto string, tipo uint32) int32 {
	p, err := windows.UTF16PtrFromString(texto)
	if err != nil || ctx.Err() != nil {
		return 0
	}
	fechar, escolha := make(chan func(), 1), make(chan int32, 1)
	go func() {
		// Sem soltar a thread: ela pode ficar com um pedido de saída na fila e morre com a goroutine.
		runtime.LockOSThread()
		fechar <- interruptor()
		r, err := windows.MessageBox(0, p, tituloDasJanelas, tipo|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
		if err != nil {
			r = 0
		}
		escolha <- r
	}()
	select {
	case r := <-escolha:
		return r
	case <-ctx.Done():
		(<-fechar)()
		return 0
	}
}
