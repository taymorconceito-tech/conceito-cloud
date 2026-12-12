// Package modelo é o vocabulário comum da sincronização (ADR 0006): as três árvores comparadas
// ("como estava", "como está aqui" e "como está lá"), as ações que saem da comparação e o que o
// motor mostra à interface. Só tipos e regras puras, sem disco, rede nem banco.
package modelo

import "time"

// Caminho é relativo à pasta sincronizada, sempre com "/" e começando pelo nome do espaço:
// "Empresa/Contratos/a.pdf". As pastas dos espaços ("Empresa") não são itens: não aparecem em
// nenhuma das três árvores nem em ações.
type Caminho = string

// Base é um item no último momento em que os dois lados estavam iguais.
type Base struct {
	ID      string
	Caminho Caminho
	Pasta   bool
	// Etag é o sha256 do conteúdo, em hexadecimal, igual nos dois lados. Vazia em pastas.
	Etag string
	// Tamanho e Mtime são os do arquivo local. Servem para a varredura não recalcular o hash.
	Tamanho int64
	Mtime   time.Time
}

// Local é um item encontrado na pasta do computador.
type Local struct {
	Caminho Caminho
	Pasta   bool
	Tamanho int64
	Mtime   time.Time
	// Hash é o sha256 do conteúdo. Vazio em pastas.
	Hash string
}

// Varredura é a árvore local inteira.
type Varredura struct {
	Itens []Local
	// Incertos são caminhos que existem mas não puderam ser lidos agora: arquivo bloqueado ou ainda
	// sendo gravado, pasta sem permissão. Nada neles nem abaixo deles pode gerar ação: a ausência
	// em Itens não significa exclusão.
	Incertos []Caminho
	Avisos   []Aviso
}

// Remoto é um item da nuvem.
type Remoto struct {
	ID      string
	Caminho Caminho
	Pasta   bool
	Tamanho int64
	Etag    string
	Mtime   time.Time
}

// Aviso é um item que fica de fora e que a pessoa precisa saber por quê.
type Aviso struct {
	Caminho Caminho
	Motivo  string
}

type TipoAcao string

const (
	// CriarPastaLocal e CriarPastaRemota criam Caminho. A local traz o ID da pasta da nuvem.
	CriarPastaLocal  TipoAcao = "criar-pasta-local"
	CriarPastaRemota TipoAcao = "criar-pasta-remota"
	// Baixar traz o conteúdo Etag do item ID para Caminho. Hash é o que deve estar lá agora;
	// vazio significa que não deve existir nada.
	Baixar TipoAcao = "baixar"
	// Enviar manda Caminho, de conteúdo Hash. Etag é a que deve estar na nuvem agora; vazia
	// significa que não deve existir nada com esse nome.
	Enviar TipoAcao = "enviar"
	// MoverLocal e MoverRemoto levam o item ID de Caminho para Destino, inclusive só renomear.
	MoverLocal  TipoAcao = "mover-local"
	MoverRemoto TipoAcao = "mover-remoto"
	// ExcluirLocal guarda Caminho entre os excluídos por 30 dias; Hash é o conteúdo que pode ir.
	// ExcluirRemoto manda o item ID para a lixeira da nuvem; Etag é o conteúdo que pode ir.
	// Em pastas, tudo o que havia dentro já foi tratado por ações anteriores: a pasta só sai se
	// estiver vazia do que é sincronizado.
	ExcluirLocal  TipoAcao = "excluir-local"
	ExcluirRemoto TipoAcao = "excluir-remoto"
	// SepararConflito renomeia o arquivo local de Caminho para Destino, sem tocar na nuvem. O item
	// deixa de ter par local; Baixar e Enviar, na sequência, levam as duas versões aos dois lados.
	SepararConflito TipoAcao = "separar-conflito"
	// Registrar anota na base que os dois lados já estão iguais em Caminho (ID, Etag).
	Registrar TipoAcao = "registrar"
	// Esquecer tira o item ID da base: já não existe em nenhum lado, ou deixou de ter par.
	Esquecer TipoAcao = "esquecer"
)

// Acao é um passo do plano. Quem executa confere de novo as condições (Hash, Etag) na hora. Se
// algo mudou, pula a ação e o próximo ciclo decide outra vez.
type Acao struct {
	Tipo    TipoAcao
	ID      string
	Caminho Caminho
	Destino Caminho
	Pasta   bool
	Etag    string
	Hash    string
	Tamanho int64
}

// Plano traz as ações na ordem em que devem ser executadas.
type Plano struct {
	Acoes  []Acao
	Avisos []Aviso
}

// Estado é o que a bandeja mostra.
type Estado string

const (
	Sincronizado  Estado = "sincronizado"
	Sincronizando Estado = "sincronizando"
	Pausado       Estado = "pausado"
	SemConexao    Estado = "sem-conexao"
	// AguardandoConfirmacao: exclusões demais num ciclo só; nada anda até a pessoa decidir.
	AguardandoConfirmacao Estado = "aguardando-confirmacao"
	ComErro               Estado = "erro"
)

type Status struct {
	Estado Estado
	// Detalhe explica o estado numa frase, se houver o que explicar.
	Detalhe string
	// Pendentes é quantas ações faltam no ciclo atual.
	Pendentes int
	// Exclusoes é quantas exclusões esperam confirmação.
	Exclusoes int
	Avisos    []Aviso
	// Ultima é o fim do último ciclo completo; zero se ainda não houve.
	Ultima time.Time
}

// Motor é o que a interface pode pedir à sincronização. Todos os métodos voltam na hora e podem
// ser chamados de qualquer goroutine.
type Motor interface {
	Status() Status
	// Observar devolve um canal com o status atual e os seguintes. Quem lê devagar perde os do
	// meio, nunca o último. cancelar fecha o canal.
	Observar() (status <-chan Status, cancelar func())
	Pausar()
	Retomar()
	SincronizarAgora()
	// ResolverExclusoes responde a AguardandoConfirmacao: true exclui, false traz tudo de volta.
	ResolverExclusoes(excluir bool)
}
