package sobdemanda

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// provedor identifica este programa para o Windows. Não pode mudar.
var provedor = windows.GUID{Data1: 0x7d1c5a2e, Data2: 0x3b64, Data3: 0x4f0a, Data4: [8]byte{0x9a, 0x51, 0xc0, 0x2c, 0xe1, 0x70, 0x0c, 0x1d}}

// Pasta é uma pasta sincronizada ligada ao Windows. Enquanto estiver aberta, abrir um marcador baixa
// o conteúdo; fechada, quem tentar recebe um erro.
type Pasta struct {
	raiz    string
	buscar  Buscar
	anotar  func(string)
	conexao int64

	ctx   context.Context
	parar context.CancelFunc
	grupo sync.WaitGroup
	trava sync.Mutex
	// andando traz como cancelar cada busca, pela transferência.
	andando map[int64]context.CancelFunc
}

// As funções que o Windows chama são criadas uma vez só: o Go não as libera. contexto diz de qual
// pasta é o pedido.
var (
	abertas    sync.Map // uintptr -> *Pasta
	proxima    uintptr
	travaNova  sync.Mutex
	aoBuscar   = sync.OnceValue(func() uintptr { return windows.NewCallback(receberBusca) })
	aoDesistir = sync.OnceValue(func() uintptr { return windows.NewCallback(receberDesistencia) })
)

// Abrir liga a pasta, registrando-a se preciso. identidade é de quem ela é.
func Abrir(raiz, identidade string, buscar Buscar, anotar func(string)) (*Pasta, error) {
	if cfRegisterSyncRoot.Find() != nil {
		return nil, ErrIndisponivel
	}
	if err := conferirDisco(raiz); err != nil {
		return nil, err
	}
	if err := registrar(raiz, identidade); err != nil {
		return nil, fmt.Errorf("não consegui ligar os arquivos sob demanda: %w", err)
	}
	p := &Pasta{raiz: raiz, buscar: buscar, anotar: anotar, andando: map[int64]context.CancelFunc{}}
	p.ctx, p.parar = context.WithCancel(context.Background())
	travaNova.Lock()
	proxima++
	contexto := proxima
	travaNova.Unlock()
	abertas.Store(contexto, p)
	onde, err := windows.UTF16PtrFromString(raiz)
	if err != nil {
		return nil, err
	}
	tabela := []chamada{{pedidoBuscar, aoBuscar()}, {pedidoCancelar, aoDesistir()}, {pedidoNenhum, 0}}
	if err := cf(cfConnectSyncRoot, uintptr(unsafe.Pointer(onde)), uintptr(unsafe.Pointer(&tabela[0])), contexto,
		conectarSemSi, uintptr(unsafe.Pointer(&p.conexao))); err != nil {
		abertas.Delete(contexto)
		return nil, fmt.Errorf("não consegui ligar os arquivos sob demanda: %w", err)
	}
	return p, nil
}

// conferirDisco: o Windows só tem marcadores em discos NTFS.
func conferirDisco(raiz string) error {
	p, err := windows.UTF16PtrFromString(raiz)
	if err != nil {
		return err
	}
	var volume, sistema [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumePathName(p, &volume[0], uint32(len(volume))); err != nil {
		return err
	}
	if err := windows.GetVolumeInformation(&volume[0], nil, 0, nil, nil, nil, &sistema[0], uint32(len(sistema))); err != nil {
		return err
	}
	if s := windows.UTF16ToString(sistema[:]); !strings.EqualFold(s, "NTFS") {
		return fmt.Errorf("%w: o disco é %s, e não NTFS", ErrIndisponivel, s)
	}
	return nil
}

func registrar(raiz, identidade string) error {
	onde, err := windows.UTF16PtrFromString(raiz)
	if err != nil {
		return err
	}
	nome, _ := windows.UTF16PtrFromString("Conceito Cloud")
	versao, _ := windows.UTF16PtrFromString("1")
	quem := []byte(identidade)
	r := registro{nome: nome, versao: versao, identidade: unsafe.SliceData(quem), tamIdentidade: uint32(len(quem)), provedor: provedor}
	r.tamanho = uint32(unsafe.Sizeof(r))
	// A pasta é sempre preenchida por nós, com todos os nomes; só o conteúdo vem sob demanda.
	p := politicas{hidratacao: hidratarInteiro, populacao: popularSempre}
	p.tamanho = uint32(unsafe.Sizeof(p))
	return cf(cfRegisterSyncRoot, uintptr(unsafe.Pointer(onde)), uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(&p)),
		registrarAtualiza|registrarSemPopular|registrarEmDia)
}

// Registrada diz se o Windows ainda conhece a pasta como sincronizada.
func Registrada(raiz string) bool {
	p, err := windows.UTF16PtrFromString(raiz)
	if err != nil {
		return false
	}
	var id int64 // CF_SYNC_ROOT_INFO_BASIC: o ID da pasta
	return cf(cfGetSyncRootInfo, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&id)), unsafe.Sizeof(id), 0) == nil
}

// Desfazer devolve a pasta ao normal. Os marcadores sem conteúdo deixam de abrir ou somem: quem chama
// precisa esquecer o estado da sincronização, ou a falta deles pareceria exclusão.
func Desfazer(raiz string) error {
	if !Registrada(raiz) {
		return nil
	}
	p, err := windows.UTF16PtrFromString(raiz)
	if err != nil {
		return err
	}
	return cf(cfUnregisterSyncRoot, uintptr(unsafe.Pointer(p)))
}

func (p *Pasta) Fechar() {
	p.parar()
	if err := cf(cfDisconnectSyncRoot, uintptr(p.conexao)); err != nil {
		p.anotar("desligar os arquivos sob demanda: " + err.Error())
	}
	p.grupo.Wait()
}

// Criar põe em caminho um marcador de a. caminho precisa estar livre e dentro da raiz.
func (p *Pasta) Criar(caminho string, a Arquivo) error {
	pasta, err := windows.UTF16PtrFromString(filepath.Dir(caminho))
	if err != nil {
		return err
	}
	nome, err := windows.UTF16PtrFromString(filepath.Base(caminho))
	if err != nil {
		return err
	}
	quem := a.identidade()
	m := novoMarcador{nome: nome, identidade: unsafe.SliceData(quem), tamIdentidade: uint32(len(quem)), opcoes: criarEmDia}
	data := emFiletime(a.Mtime)
	m.meta = metadados{criado: data, lido: data, gravado: data, mudado: data, atributos: windows.FILE_ATTRIBUTE_NORMAL, tamanho: a.Tamanho}
	if err := cf(cfCreatePlaceholders, uintptr(unsafe.Pointer(pasta)), uintptr(unsafe.Pointer(&m)), 1, 0, 0); err != nil {
		return fmt.Errorf("não consegui criar o marcador: %w", err)
	}
	return resultado(m.resultado)
}

func emFiletime(t time.Time) int64 {
	f := windows.NsecToFiletime(t.UnixNano())
	return int64(f.HighDateTime)<<32 | int64(f.LowDateTime)
}

// Liberar tira do disco o conteúdo de um arquivo que está igual na nuvem. Com o arquivo fechado para
// gravação, hash o lê de novo: só sai o que for mesmo a.Etag.
func (p *Pasta) Liberar(caminho string, a Arquivo, hash func() (string, error)) error {
	c, err := windows.UTF16PtrFromString(caminho)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(c, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	tem, err := hash()
	if err != nil {
		return err
	}
	if tem != a.Etag {
		return errors.New("o arquivo não está igual ao da nuvem")
	}
	quem := a.identidade()
	if _, ehMarcador := lerMarcador(h); ehMarcador {
		err = cf(cfUpdate, uintptr(h), 0, primeiro(quem), uintptr(len(quem)), 0, 0, atualizarEmDia, 0, 0)
	} else {
		err = cf(cfConvert, uintptr(h), primeiro(quem), uintptr(len(quem)), converterEmDia, 0, 0)
	}
	runtime.KeepAlive(quem)
	if err != nil {
		return fmt.Errorf("não consegui marcar o arquivo: %w", err)
	}
	if err := cf(cfDehydrate, uintptr(h), 0, ^uintptr(0), 0, 0); err != nil {
		return fmt.Errorf("não consegui liberar o espaço: %w", err)
	}
	return nil
}

// Para o Go, um marcador exposto não é um arquivo comum. Disfarçado, é: continua a ter o atributo de
// "conteúdo ausente", que é só o que interessa.
func init() {
	const disfarcado = 1 // PHCM_DISGUISE_PLACEHOLDER
	if f := windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlSetProcessPlaceholderCompatibilityMode"); f.Find() == nil {
		_, _, _ = f.Call(disfarcado)
	}
}

var depurar = func(string, ...any) {} // só nos testes

func lerMarcador(h windows.Handle) (infoDoMarcador, bool) {
	var m infoDoMarcador
	var n uint32
	err := cf(cfGetPlaceholderInfo, uintptr(h), infoPadrao, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m), uintptr(unsafe.Pointer(&n)))
	depurar("marcador: %v, modificado %d, em dia %d, identidade %d", err, m.modificado, m.emDia, m.tamIdentidade)
	return m, err == nil && m.tamIdentidade <= maiorIdentidade
}

// Etag devolve a do conteúdo que o marcador representa, sem baixá-lo. Só responde se ninguém mexeu
// nele desde que foi posto ali.
func Etag(caminho string) (string, bool) {
	c, err := windows.UTF16PtrFromString(caminho)
	if err != nil {
		return "", false
	}
	h, err := windows.CreateFile(c, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	m, ok := lerMarcador(h)
	if !ok || m.emDia == 0 || m.modificado != 0 {
		return "", false
	}
	_, etag, ok := lerIdentidade(m.identidade[:m.tamIdentidade])
	return etag, ok
}

// ---------- pedidos do Windows ----------

// As duas são chamadas em threads do Windows e precisam voltar logo: o trabalho fica para depois. O
// que o Windows passa só vale durante a chamada.

func receberBusca(info *infoDoPedido, par *parametrosDoPedido) uintptr {
	x, ok := abertas.Load(info.contexto)
	if !ok {
		return 0
	}
	p := x.(*Pasta)
	quem := append([]byte(nil), unsafe.Slice(info.identidade, info.tamIdentidade)...)
	op := infoDaOperacao{tipo: operacaoTransferir, conexao: info.conexao, transferencia: info.transferencia, pedido: info.pedido}
	op.tamanho = uint32(unsafe.Sizeof(op))
	de, total := par.de, info.tamDoArquivo
	quanto := par.quanto
	ctx, cancelar := context.WithCancel(p.ctx)
	p.trava.Lock()
	p.andando[op.transferencia] = cancelar
	p.trava.Unlock()
	p.grupo.Go(func() {
		defer func() {
			cancelar()
			p.trava.Lock()
			delete(p.andando, op.transferencia)
			p.trava.Unlock()
		}()
		if err := p.atender(ctx, op, quem, de, quanto, total); err != nil {
			p.anotar("arquivo sob demanda: " + err.Error())
			situacao := uint32(naoConsegui)
			if ctx.Err() == nil && errors.Is(err, errRede) {
				situacao = semRede
			}
			_ = entregar(op, nil, de, quanto, situacao)
		}
	})
	return 0
}

func receberDesistencia(info *infoDoPedido, _ *parametrosDoPedido) uintptr {
	if x, ok := abertas.Load(info.contexto); ok {
		p := x.(*Pasta)
		p.trava.Lock()
		if cancelar := p.andando[info.transferencia]; cancelar != nil {
			cancelar()
		}
		p.trava.Unlock()
	}
	return 0
}

var errRede = errors.New("não consegui baixar")

// atender baixa de em diante e entrega ao Windows aos poucos, para ele saber que a busca anda. O
// último bloco só vai depois de o hash conferir: até lá, o arquivo não é dado por completo.
func (p *Pasta) atender(ctx context.Context, op infoDaOperacao, quem []byte, de, quanto, total int64) error {
	id, etag, ok := lerIdentidade(quem)
	if !ok {
		return errors.New("marcador sem identidade")
	}
	corpo, err := p.buscar(ctx, id, etag, de)
	if err != nil {
		return fmt.Errorf("%w: %w", errRede, err)
	}
	defer corpo.Close()
	ate := min(de+quanto, total)
	resumo := sha256.New()
	buffer := make([]byte, bloco)
	for de < ate {
		pedaco := buffer[:min(int64(len(buffer)), ate-de)]
		if _, err := io.ReadFull(corpo, pedaco); err != nil {
			return fmt.Errorf("%w: %w", errRede, err)
		}
		resumo.Write(pedaco)
		proximo := de + int64(len(pedaco))
		// Só dá para conferir quando o pedido é do arquivo inteiro, que é o normal.
		if proximo == total && total-quanto == 0 && hex.EncodeToString(resumo.Sum(nil)) != etag {
			return errors.New("o conteúdo baixado não confere")
		}
		if err := entregar(op, pedaco, de, int64(len(pedaco)), 0); err != nil {
			return err
		}
		de = proximo
	}
	return nil
}

func entregar(op infoDaOperacao, dados []byte, de, quanto int64, situacao uint32) error {
	t := transferir{situacao: situacao, dados: unsafe.SliceData(dados), de: de, quanto: quanto}
	t.tamanho = uint32(unsafe.Sizeof(t))
	err := cf(cfExecute, uintptr(unsafe.Pointer(&op)), uintptr(unsafe.Pointer(&t)))
	if err != nil {
		return fmt.Errorf("o Windows recusou o conteúdo: %w", err)
	}
	return nil
}
