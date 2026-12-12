package bandeja

import (
	"context"
	"errors"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// barra é o pouco que o painel usa da bandeja de verdade.
type barra interface {
	icone(figura)
	dica(string)
	item(item, linha)
}

// sistema são os pedidos ao sistema operacional.
type sistema interface {
	// abrir mostra uma pasta ou uma página no programa padrão da pessoa.
	abrir(alvo string) error
	// confirmar pergunta com a opção segura como padrão. Devolve false se ctx terminar antes.
	confirmar(ctx context.Context, texto string) bool
	avisar(ctx context.Context, texto string)
	iniciaJunto() (bool, error)
	iniciarJunto(ligar bool) error
}

// pausaEntreTrocas segura o ritmo com que a bandeja é redesenhada numa rajada de status.
const pausaEntreTrocas = 150 * time.Millisecond

// resposta é o que a pessoa decidiu, com a versão do pedido a que ela respondeu.
type resposta struct {
	versao  int
	excluir bool
}

// painel liga o motor à bandeja. Tudo acontece na goroutine de rodar; só as janelas e as chamadas
// ao sistema, que podem demorar, ficam de fora, e elas nunca falam com o motor.
type painel struct {
	motor   modelo.Motor
	barra   barra
	sis     sistema
	op      Opcoes
	cliques chan item
	agora   func() time.Time

	status    modelo.Status
	mostrada  *visao
	versao    int // conta as mudanças do pedido de exclusão e as respostas a ele
	perguntou bool
	fechar    context.CancelFunc // fecha a pergunta aberta; nil antes da primeira
	respostas chan resposta
	inicio    linha
}

func novoPainel(motor modelo.Motor, b barra, sis sistema, op Opcoes) *painel {
	return &painel{
		motor: motor, barra: b, sis: sis, op: op, agora: time.Now,
		cliques:   make(chan item, 8),
		respostas: make(chan resposta, 1), // só uma pergunta por vez: quem responde nunca espera
	}
}

// rodar volta quando a pessoa escolhe Sair ou ctx termina. Depois disso o motor não é mais chamado.
// Só devolve erro quando ctx terminou por ErrFimDaSessao.
func (p *painel) rodar(ctx context.Context) error {
	ctx, parar := context.WithCancel(ctx) // fecha as janelas que ainda estiverem abertas
	defer parar()
	canal, cancelar := p.motor.Observar()
	defer cancelar()
	p.lerInicio()
	p.receber(p.motor.Status())

	// De minuto em minuto, para "hoje às" não ficar velho depois da meia-noite.
	minuto := time.NewTicker(time.Minute)
	defer minuto.Stop()
	aberto := canal
	var espera <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			if err := context.Cause(ctx); errors.Is(err, ErrFimDaSessao) {
				return err
			}
			return nil
		case s, ok := <-aberto:
			if !ok {
				canal, aberto = nil, nil
				continue
			}
			p.receber(s)
			aberto, espera = nil, time.After(pausaEntreTrocas)
		case <-espera:
			aberto, espera = canal, nil
		case <-minuto.C:
			p.mostrar()
		case r := <-p.respostas:
			p.responder(ctx, r)
		case i := <-p.cliques:
			if i == itemSair {
				return nil
			}
			if ctx.Err() == nil {
				p.clicar(ctx, i)
			}
		}
	}
}

func (p *painel) receber(s modelo.Status) {
	// Um ciclo novo com o mesmo número pode ser outra lista: Ultima também conta.
	if s.Estado != p.status.Estado || s.Exclusoes != p.status.Exclusoes || !s.Ultima.Equal(p.status.Ultima) {
		p.versao++
	}
	p.status = s
	p.mostrar()
}

func (p *painel) mostrar() {
	v := montar(p.status, p.agora())
	v.itens[itemInicio] = p.inicio
	v.itens[itemPainel] = linha{visivel: p.op.AbrirPainel != nil, ativo: true, texto: "Abrir o painel"}
	if p.op.Versao != "" {
		v.itens[itemVersao] = linha{visivel: true, texto: "Versão " + limpar(p.op.Versao)}
	}
	a := p.mostrada
	if a == nil || a.figura != v.figura {
		p.barra.icone(v.figura)
	}
	if a == nil || a.dica != v.dica {
		p.barra.dica(v.dica)
	}
	for i, l := range v.itens {
		if a == nil || a.itens[i] != l {
			p.barra.item(item(i), l)
		}
	}
	p.mostrada = &v
}

func (p *painel) lerInicio() {
	ligado, err := p.sis.iniciaJunto()
	p.inicio = linha{visivel: !errors.Is(err, errors.ErrUnsupported), ativo: true, marcado: ligado, texto: "Iniciar com o Windows"}
}

func (p *painel) clicar(ctx context.Context, i item) {
	switch i {
	case itemPainel:
		go p.op.AbrirPainel()
	case itemPasta:
		go func() {
			if err := p.sis.abrir(p.op.Pasta); errors.Is(err, errSemPasta) {
				p.sis.avisar(ctx, textoSemPasta)
			} else if err != nil {
				p.sis.avisar(ctx, "Não consegui abrir a pasta. "+err.Error())
			}
		}()
	case itemWeb:
		go func() {
			if err := p.sis.abrir(p.op.Nuvem); err != nil {
				p.sis.avisar(ctx, "Não consegui abrir o navegador. O endereço é "+p.op.Nuvem)
			}
		}()
	case itemSincronizar:
		p.motor.SincronizarAgora()
	case itemPausar:
		p.motor.Pausar()
	case itemRetomar:
		p.motor.Retomar()
	case itemInicio:
		// O pedido é o contrário do que estava na tela.
		if err := p.sis.iniciarJunto(!p.inicio.marcado); err != nil {
			go p.sis.avisar(ctx, "Não consegui mudar o início com o Windows. "+err.Error())
		}
		p.lerInicio()
		p.mostrar()
	case itemTrazer:
		if !p.pedidoVale() {
			go p.sis.avisar(ctx, textoMudou)
			return
		}
		p.resolver(false)
	case itemExcluir:
		if p.perguntou {
			return // a janela já está aberta
		}
		if !p.pedidoVale() {
			go p.sis.avisar(ctx, textoMudou)
			return
		}
		p.perguntou = true
		versao, n := p.versao, p.status.Exclusoes
		ctx, p.fechar = context.WithCancel(ctx)
		go func() {
			sim := p.sis.confirmar(ctx, textoDaConfirmacao(n))
			p.respostas <- resposta{versao, sim && ctx.Err() == nil}
		}()
	}
}

// pedidoVale confere, na hora, se o motor ainda espera pela mesma resposta que está na tela.
func (p *painel) pedidoVale() bool {
	versao := p.versao
	p.receber(p.motor.Status())
	return versao == p.versao && p.status.Estado == modelo.AguardandoConfirmacao && p.status.Exclusoes > 0
}

func (p *painel) responder(ctx context.Context, r resposta) {
	p.perguntou = false
	if !r.excluir || ctx.Err() != nil {
		return
	}
	// A comparação com a versão da pergunta pega também o que mudou e voltou nesse meio-tempo.
	if vale := p.pedidoVale(); !vale || r.versao != p.versao {
		go p.sis.avisar(ctx, textoMudou)
		return
	}
	p.resolver(true)
}

// resolver manda a resposta ao motor. O Status pode demorar a mudar, então o pedido é dado por
// respondido já aqui: a pergunta aberta se fecha, e um OK que já tenha saído dela não vale mais.
func (p *painel) resolver(excluir bool) {
	p.versao++
	if p.fechar != nil {
		p.fechar()
	}
	p.motor.ResolverExclusoes(excluir)
}
