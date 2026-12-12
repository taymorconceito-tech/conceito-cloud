package sobdemanda

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Estruturas e constantes de cfapi.h, para 64 bits.

var (
	cldapi               = windows.NewLazySystemDLL("cldapi.dll")
	cfRegisterSyncRoot   = cldapi.NewProc("CfRegisterSyncRoot")
	cfUnregisterSyncRoot = cldapi.NewProc("CfUnregisterSyncRoot")
	cfConnectSyncRoot    = cldapi.NewProc("CfConnectSyncRoot")
	cfDisconnectSyncRoot = cldapi.NewProc("CfDisconnectSyncRoot")
	cfGetSyncRootInfo    = cldapi.NewProc("CfGetSyncRootInfoByPath")
	cfExecute            = cldapi.NewProc("CfExecute")
	cfCreatePlaceholders = cldapi.NewProc("CfCreatePlaceholders")
	cfConvert            = cldapi.NewProc("CfConvertToPlaceholder")
	cfUpdate             = cldapi.NewProc("CfUpdatePlaceholder")
	cfDehydrate          = cldapi.NewProc("CfDehydratePlaceholder")
	cfGetPlaceholderInfo = cldapi.NewProc("CfGetPlaceholderInfo")
)

const (
	registrarAtualiza   = 1 // CF_REGISTER_FLAG_UPDATE
	registrarSemPopular = 2 // CF_REGISTER_FLAG_DISABLE_ON_DEMAND_POPULATION_ON_ROOT
	registrarEmDia      = 4 // CF_REGISTER_FLAG_MARK_IN_SYNC_ON_ROOT

	hidratarInteiro = 2 // CF_HYDRATION_POLICY_FULL
	popularSempre   = 3 // CF_POPULATION_POLICY_ALWAYS_FULL

	// conectarSemSi impede que uma leitura do próprio programa baixe o arquivo sem querer.
	conectarSemSi = 8 // CF_CONNECT_FLAG_BLOCK_SELF_IMPLICIT_HYDRATION

	pedidoBuscar   = 0 // CF_CALLBACK_TYPE_FETCH_DATA
	pedidoCancelar = 2 // CF_CALLBACK_TYPE_CANCEL_FETCH_DATA
	pedidoNenhum   = 0xffffffff

	operacaoTransferir = 0 // CF_OPERATION_TYPE_TRANSFER_DATA

	criarEmDia      = 2 // CF_PLACEHOLDER_CREATE_FLAG_MARK_IN_SYNC
	converterEmDia  = 1 // CF_CONVERT_FLAG_MARK_IN_SYNC
	atualizarEmDia  = 2 // CF_UPDATE_FLAG_MARK_IN_SYNC
	infoPadrao      = 1 // CF_PLACEHOLDER_INFO_STANDARD
	maiorIdentidade = 4096

	naoConsegui = 0xC000CF06 // STATUS_CLOUD_FILE_UNSUCCESSFUL
	semRede     = 0xC000CF0C // STATUS_CLOUD_FILE_NETWORK_UNAVAILABLE
)

type registro struct {
	tamanho       uint32
	nome, versao  *uint16
	identidade    *byte
	tamIdentidade uint32
	arquivo       *byte
	tamArquivo    uint32
	provedor      windows.GUID
}

type politicas struct {
	tamanho                            uint32
	hidratacao, hidratacaoExtra        uint16
	populacao, populacaoExtra          uint16
	emDia, ligacoesRigidas, marcadores uint32
}

type chamada struct {
	tipo   uint32
	funcao uintptr
}

type infoDoPedido struct {
	tamanho          uint32
	conexao          int64
	contexto         uintptr
	guidDoVolume     *uint16
	letraDoVolume    *uint16
	serie            uint32
	idDaRaiz         int64
	identidadeDaRaiz *byte
	tamDaRaiz        uint32
	idDoArquivo      int64
	tamDoArquivo     int64
	identidade       *byte
	tamIdentidade    uint32
	caminho          *uint16
	transferencia    int64
	prioridade       uint8
	correlacao       uintptr
	processo         uintptr
	pedido           int64
}

// parametrosDoPedido vale para buscar; em cancelar, de e quanto estão nos mesmos lugares.
type parametrosDoPedido struct {
	tamanho    uint32
	_          uint32
	opcoes     uint32
	_          uint32
	de, quanto int64
}

type infoDaOperacao struct {
	tamanho       uint32
	tipo          uint32
	conexao       int64
	transferencia int64
	correlacao    uintptr
	situacao      uintptr
	pedido        int64
}

type transferir struct {
	tamanho    uint32
	_          uint32
	opcoes     uint32
	situacao   uint32
	dados      *byte
	de, quanto int64
}

type metadados struct {
	criado, lido, gravado, mudado int64
	atributos                     uint32
	_                             uint32
	tamanho                       int64
}

type novoMarcador struct {
	nome          *uint16
	meta          metadados
	identidade    *byte
	tamIdentidade uint32
	opcoes        uint32
	resultado     int32
	usn           int64
}

type infoDoMarcador struct {
	noDisco, validado, modificado, propriedades int64
	fixado, emDia                               uint32
	idDoArquivo, idDaRaiz                       int64
	tamIdentidade                               uint32
	identidade                                  [maiorIdentidade]byte
}

// cf chama a função e traduz o HRESULT. Os endereços chegam como números: a diretiva impede que o
// Go mova o que eles apontam.
//
//go:uintptrescapes
func cf(f *windows.LazyProc, args ...uintptr) error {
	if f.Find() != nil {
		return ErrIndisponivel
	}
	r, _, _ := syscall.SyscallN(f.Addr(), args...)
	return resultado(int32(r))
}

// resultado transforma um HRESULT que embrulha um erro do Windows no próprio erro.
func resultado(r int32) error {
	if r >= 0 {
		return nil
	}
	if uint32(r)>>16 == 0x8007 {
		return windows.Errno(uint32(r) & 0xffff)
	}
	return windows.Errno(uint32(r))
}

func primeiro(b []byte) uintptr { return uintptr(unsafe.Pointer(unsafe.SliceData(b))) }
