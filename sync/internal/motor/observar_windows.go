package motor

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/varredura"
)

// observar chama mudou a cada mudança em qualquer nível da pasta, e comecou quando já está olhando.
// Só volta com ctx ou com uma falha, depois da qual mudanças podem ter passado.
//
// Usa a API do Windows direto, e não o fsnotify: ele só observa uma pasta de cada vez, e cada
// observação mantém a pasta aberta, o que impediria a pessoa de renomear as pastas de cima. Aqui há
// uma observação só, na raiz, que vale para tudo o que está dentro.
func observar(ctx context.Context, raiz string, comecou, mudou func()) error {
	p, err := windows.UTF16PtrFromString(varredura.Longo(raiz))
	if err != nil {
		return err
	}
	pasta, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return fmt.Errorf("não consegui observar %s: %w", raiz, err)
	}
	defer windows.CloseHandle(pasta)
	chegou, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(chegou)
	parar, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	// O evento só pode fechar depois que ninguém mais for acioná-lo.
	acabou, avisado := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(avisado)
		select {
		case <-ctx.Done():
			_ = windows.SetEvent(parar)
		case <-acabou:
		}
	}()
	defer func() { close(acabou); <-avisado; windows.CloseHandle(parar) }()

	// Mais de 64 KB não funciona em pastas de rede. Alinhado em 4 bytes, como a API exige.
	buffer := make([]uint32, 16<<10)
	// O Windows escreve aqui enquanto o Go roda: a memória não pode mudar de lugar.
	var preso runtime.Pinner
	defer preso.Unpin()
	preso.Pin(&buffer[0])
	op := new(windows.Overlapped)
	preso.Pin(op)
	const mudancas = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	for primeira := true; ; primeira = false {
		_ = windows.ResetEvent(chegou)
		*op = windows.Overlapped{HEvent: chegou}
		err := windows.ReadDirectoryChanges(pasta, (*byte)(unsafe.Pointer(&buffer[0])), uint32(len(buffer)*4), true, mudancas, nil, op, 0)
		if err != nil {
			return fmt.Errorf("a observação falhou: %w", err)
		}
		if primeira {
			comecou()
		}
		qual, err := windows.WaitForMultipleObjects([]windows.Handle{parar, chegou}, false, windows.INFINITE)
		var n uint32
		if err != nil || qual == windows.WAIT_OBJECT_0 {
			// O Windows ainda pode escrever no buffer: espera o cancelamento terminar.
			_ = windows.CancelIoEx(pasta, op)
			_ = windows.GetOverlappedResult(pasta, op, &n, true)
			return errors.Join(ctx.Err(), err)
		}
		err = windows.GetOverlappedResult(pasta, op, &n, false)
		if err != nil && !errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) {
			return fmt.Errorf("a observação falhou: %w", err)
		}
		// n zero: mudou mais do que cabe no buffer.
		if err != nil || n == 0 || interessa(buffer, n) {
			mudou()
		}
	}
}

// interessa diz se alguma das mudanças não é dos arquivos do próprio programa, na raiz.
func interessa(buffer []uint32, n uint32) bool {
	inicio := unsafe.Pointer(&buffer[0])
	for pos := uint32(0); pos+12 <= n; {
		m := (*windows.FileNotifyInformation)(unsafe.Add(inicio, pos))
		nome := windows.UTF16ToString(unsafe.Slice(&m.FileName, m.FileNameLength/2))
		if !strings.HasPrefix(nome, modelo.PrefixoInterno) {
			return true
		}
		if m.NextEntryOffset == 0 {
			break
		}
		pos += m.NextEntryOffset
	}
	return false
}
