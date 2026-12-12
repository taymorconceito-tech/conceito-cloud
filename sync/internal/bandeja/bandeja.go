// Package bandeja mostra a sincronização num ícone ao lado do relógio do Windows: o estado, os
// avisos e os poucos pedidos que a pessoa pode fazer (ADR 0006).
package bandeja

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/modelo"

	"fyne.io/systray"
)

var (
	// ErrSemIcone: a barra de tarefas não apareceu ou recusou o ícone. A sincronização funciona sem
	// ele; quem chama decide se continua.
	ErrSemIcone = errors.New("não consegui mostrar o ícone na barra de tarefas")
	// ErrJaRodando: ver InstanciaUnica.
	ErrJaRodando = errors.New("o programa já está aberto nesta conta")

	// ErrFimDaSessao: o Windows avisou que a sessão está terminando, e o ícone já saiu. Não foi a
	// pessoa que escolheu Sair.
	ErrFimDaSessao = errors.New("a sessão do Windows está terminando")

	errSemPasta = errors.New("a pasta não existe")
)

type Opcoes struct {
	// Pasta é o caminho absoluto da pasta sincronizada.
	Pasta string
	// Nuvem é a origem do servidor, como em config.Config.Servidor. É a única página que se abre.
	Nuvem string
	// Versao aparece no menu. Vazia, some.
	Versao string
	// AbrirPainel mostra a janela do programa. Nil, o item some do menu.
	AbrirPainel func()
	// ArgumentosInicio vão depois do executável quando o programa inicia com o Windows.
	ArgumentosInicio []string
}

// prazoDoIcone é quanto esperar a bandeja responder depois que a barra de tarefas já existe.
const prazoDoIcone = 15 * time.Second

var rodou atomic.Bool

// Rodar mostra o ícone e bloqueia até a pessoa escolher Sair ou ctx acabar; nesses casos devolve
// nil, e quem chama encerra a sincronização. O motor não é mais usado depois que Rodar volta.
//
// Com ErrFimDaSessao, não encerre como se fosse Sair: siga sincronizando sem o ícone até o Windows
// fechar o processo. Um desligamento cancelado não deveria chegar aqui (ver
// ignorarDesligamentoCancelado), mas, se chegar, parar deixaria a pessoa sem sincronizar e sem aviso.
//
// Chame direto de main, numa goroutine só dela, com a sincronização em outras: no Windows, a janela
// invisível do ícone só recebe mensagens na thread que a criou, e é esta chamada que as atende.
// (Importar systray já prende main à thread principal; Rodar prende a sua goroutine de todo modo.)
// Só pode ser chamada uma vez por processo, porque a biblioteca não reinicia. No fim da sessão o
// Windows pode matar o processo sem esperar: a sincronização precisa aguentar isso.
func Rodar(ctx context.Context, motor modelo.Motor, op Opcoes) error {
	if !filepath.IsAbs(op.Pasta) {
		return fmt.Errorf("a pasta precisa ser um caminho absoluto: %q", op.Pasta)
	}
	nuvem, err := config.NormalizarServidor(op.Nuvem)
	if err != nil {
		return err
	}
	op.Nuvem = nuvem
	if !rodou.CompareAndSwap(false, true) {
		return errors.New("a bandeja só pode ser aberta uma vez")
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, parar := context.WithCancelCause(ctx)
	defer parar(nil)
	if err := esperarBarra(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}

	interromper := interruptor()
	pronto, fim := make(chan struct{}), make(chan error, 1)
	go func() {
		select {
		case <-pronto:
		case <-time.After(prazoDoIcone):
			// A biblioteca só registra a falha no log e ficaria esperando para sempre.
			fim <- ErrSemIcone
			interromper()
			return
		}
		ignorarDesligamentoCancelado()
		b := novaBarra()
		p := novoPainel(motor, b, sistemaReal{op.ArgumentosInicio}, op)
		b.encaminhar(ctx, p.cliques)
		fim <- p.rodar(ctx)
		systray.Quit()
	}()
	// A saída também é chamada depois de Quit, mas aí p.rodar já voltou e a causa não conta. Antes
	// disso, é o fim da sessão do Windows. Não chame Quit daqui: trava.
	systray.Run(func() { close(pronto) }, func() { parar(ErrFimDaSessao) })
	parar(nil)
	return <-fim
}

// barraReal é a bandeja do sistema. Os itens são criados uma vez e só mudam de texto ou somem.
type barraReal struct {
	itens   [totalItens]*systray.MenuItem
	oculto  [totalItens]bool
	figuras [totalFiguras][]byte
}

func novaBarra() *barraReal {
	b := &barraReal{}
	for f := range totalFiguras {
		b.figuras[f] = dadosDoIcone(f)
	}
	for i := range item(totalItens) {
		switch i {
		case itemPainel, itemSincronizar, itemInicio, itemSair:
			systray.AddSeparator()
		}
		switch {
		case i >= itemAviso && i <= itemMaisAvisos:
			b.itens[i] = b.itens[itemAvisos].AddSubMenuItem("", "")
		case i == itemInicio:
			b.itens[i] = systray.AddMenuItemCheckbox("", "", false)
		default:
			b.itens[i] = systray.AddMenuItem("", "")
		}
	}
	return b
}

// encaminhar leva os cliques ao painel até ctx terminar. Cada item tem quem o escute o tempo todo:
// a biblioteca descarta o clique que não encontra ninguém.
func (b *barraReal) encaminhar(ctx context.Context, cliques chan<- item) {
	for i, m := range b.itens {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-m.ClickedCh:
				}
				select {
				case <-ctx.Done():
					return
				case cliques <- item(i):
				}
			}
		}()
	}
}

func (b *barraReal) icone(f figura) { systray.SetIcon(b.figuras[f]) }
func (b *barraReal) dica(s string)  { systray.SetTooltip(s) }

func (b *barraReal) item(i item, l linha) {
	m := b.itens[i]
	if !l.visivel {
		if !b.oculto[i] {
			m.Hide()
			b.oculto[i] = true
		}
		return
	}
	// No Windows, qualquer mudança num item oculto o traz de volta; por isso só se mexe nos visíveis.
	if l.ativo && m.Disabled() {
		m.Enable()
	} else if !l.ativo && !m.Disabled() {
		m.Disable()
	}
	if l.marcado && !m.Checked() {
		m.Check()
	} else if !l.marcado && m.Checked() {
		m.Uncheck()
	}
	// O sinal que marca a tecla de atalho num menu sumiria do nome do arquivo.
	m.SetTitle(strings.ReplaceAll(l.texto, sinalDeAtalho, sinalDeAtalho+sinalDeAtalho))
	if b.oculto[i] {
		m.Show()
		b.oculto[i] = false
	}
}
