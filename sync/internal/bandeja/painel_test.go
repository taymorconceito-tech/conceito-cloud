package bandeja

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// motorFalso segue o contrato de modelo.Motor: o canal guarda só o último status.
type motorFalso struct {
	mu       sync.Mutex
	s        modelo.Status
	canal    chan modelo.Status
	chamadas []string
}

func (m *motorFalso) mudar(s modelo.Status) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.s = s
	if m.canal != nil {
		select {
		case <-m.canal:
		default:
		}
		m.canal <- s
	}
}

func (m *motorFalso) Status() modelo.Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.s
}

func (m *motorFalso) Observar() (<-chan modelo.Status, func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.canal = make(chan modelo.Status, 1)
	m.canal <- m.s
	return m.canal, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		close(m.canal)
		m.canal = nil
	}
}

func (m *motorFalso) anotar(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.chamadas = append(m.chamadas, s)
}

func (m *motorFalso) feitas() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.chamadas)
}

func (m *motorFalso) Pausar()           { m.anotar("pausar") }
func (m *motorFalso) Retomar()          { m.anotar("retomar") }
func (m *motorFalso) SincronizarAgora() { m.anotar("agora") }
func (m *motorFalso) ResolverExclusoes(excluir bool) {
	if excluir {
		m.anotar("excluir")
	} else {
		m.anotar("trazer")
	}
}

type barraFalsa struct {
	mu     sync.Mutex
	v      visao
	trocas int
}

func (b *barraFalsa) icone(f figura) { b.mu.Lock(); b.v.figura = f; b.mu.Unlock() }
func (b *barraFalsa) dica(s string)  { b.mu.Lock(); b.v.dica = s; b.trocas++; b.mu.Unlock() }
func (b *barraFalsa) item(i item, l linha) {
	b.mu.Lock()
	b.v.itens[i] = l
	b.mu.Unlock()
}
func (b *barraFalsa) linha(i item) linha { b.mu.Lock(); defer b.mu.Unlock(); return b.v.itens[i] }

type sistemaFalso struct {
	mu        sync.Mutex
	abertos   []string
	avisos    []string
	perguntas chan string
	respostas chan bool
	inicio    bool
	falha     error
}

func (s *sistemaFalso) abrir(a string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.abertos = append(s.abertos, a)
	return s.falha
}

func (s *sistemaFalso) confirmar(ctx context.Context, texto string) bool {
	s.perguntas <- texto
	select {
	case r := <-s.respostas:
		return r
	case <-ctx.Done():
		return false
	}
}

func (s *sistemaFalso) avisar(_ context.Context, t string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.avisos = append(s.avisos, t)
}

func (s *sistemaFalso) avisou(parte string) func() bool {
	return func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.ContainsFunc(s.avisos, func(a string) bool { return strings.Contains(a, parte) })
	}
}

func (s *sistemaFalso) iniciaJunto() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inicio, nil
}

func (s *sistemaFalso) iniciarJunto(l bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.falha == nil {
		s.inicio = l
	}
	return s.falha
}

type cena struct {
	t     *testing.T
	motor *motorFalso
	barra *barraFalsa
	sis   *sistemaFalso
	p     *painel
	parar context.CancelCauseFunc
	fim   chan struct{}
	erro  error // o que rodar devolveu; leia só depois de terminou
}

func abrirCena(t *testing.T, s modelo.Status) *cena {
	antes := runtime.NumGoroutine()
	c := &cena{t: t, motor: &motorFalso{s: s}, barra: &barraFalsa{}, fim: make(chan struct{}),
		sis: &sistemaFalso{perguntas: make(chan string, 9), respostas: make(chan bool)}}
	c.p = novoPainel(c.motor, c.barra, c.sis, Opcoes{Pasta: "/nuvem", Nuvem: "https://n.ts.net", Versao: "1.2"})
	ctx, parar := context.WithCancelCause(context.Background())
	c.parar = parar
	go func() { defer close(c.fim); c.erro = c.p.rodar(ctx) }()
	t.Cleanup(func() {
		parar(nil)
		c.terminou()
		c.ate("goroutine presa", func() bool { return runtime.NumGoroutine() <= antes })
	})
	c.ate("primeira tela", func() bool { return c.barra.linha(itemSair).visivel })
	return c
}

func (c *cena) ate(oque string, ok func() bool) {
	c.t.Helper()
	for limite := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(limite) {
			c.t.Fatalf("não aconteceu: %s; chamadas %v", oque, c.motor.feitas())
		}
	}
}

func (c *cena) terminou() {
	c.t.Helper()
	select {
	case <-c.fim:
	case <-time.After(5 * time.Second):
		c.t.Fatal("rodar não voltou")
	}
}

func (c *cena) fez(quer ...string) {
	c.t.Helper()
	c.ate("chamadas "+strings.Join(quer, ", "), func() bool { return slices.Equal(c.motor.feitas(), quer) })
}

// assentar garante que os cliques anteriores já foram tratados.
func (c *cena) assentar() {
	c.t.Helper()
	n := len(c.motor.feitas())
	c.p.cliques <- itemSincronizar
	c.ate("assentar", func() bool { f := c.motor.feitas(); return len(f) > n && f[len(f)-1] == "agora" })
}

func TestPedidosSimples(t *testing.T) {
	c := abrirCena(t, modelo.Status{Estado: modelo.Sincronizado})
	for _, i := range []item{itemSincronizar, itemPausar, itemRetomar, itemEstado, itemAviso} {
		c.p.cliques <- i
	}
	c.fez("agora", "pausar", "retomar")
	if l := c.barra.linha(itemVersao); l.texto != "Versão 1.2" || l.ativo {
		t.Errorf("versão: %+v", l)
	}
	c.p.cliques <- itemPasta
	c.ate("abrir a pasta", func() bool {
		c.sis.mu.Lock()
		defer c.sis.mu.Unlock()
		return slices.Equal(c.sis.abertos, []string{"/nuvem"})
	})
	c.p.cliques <- itemWeb
	c.ate("abrir a web", func() bool {
		c.sis.mu.Lock()
		defer c.sis.mu.Unlock()
		return slices.Equal(c.sis.abertos, []string{"/nuvem", "https://n.ts.net"})
	})
	c.p.cliques <- itemSair
	c.terminou()
}

func TestFalhasDoSistemaSaoAvisadas(t *testing.T) {
	c := abrirCena(t, modelo.Status{})
	c.p.cliques <- itemInicio
	c.ate("marcar", func() bool { return c.barra.linha(itemInicio).marcado })
	c.sis.mu.Lock()
	c.sis.falha = errSemPasta
	c.sis.mu.Unlock()
	c.p.cliques <- itemInicio
	c.ate("aviso do início", c.sis.avisou("início com o Windows"))
	if !c.barra.linha(itemInicio).marcado {
		t.Error("desmarcou sem ter desligado")
	}
	c.p.cliques <- itemPasta
	c.ate("aviso da pasta", c.sis.avisou(textoSemPasta))
	c.p.cliques <- itemWeb
	c.ate("aviso da web", c.sis.avisou("https://n.ts.net"))
}

func TestRajadaMostraOUltimo(t *testing.T) {
	c := abrirCena(t, modelo.Status{Estado: modelo.Sincronizando})
	for i := range 5000 {
		c.motor.mudar(modelo.Status{Estado: modelo.Sincronizando, Pendentes: 5000 - i})
	}
	c.motor.mudar(modelo.Status{Estado: modelo.Sincronizado})
	c.ate("último status", func() bool { return c.barra.linha(itemEstado).texto == "Tudo sincronizado" })
	c.barra.mu.Lock()
	defer c.barra.mu.Unlock()
	if c.barra.trocas > 20 || c.barra.v.figura != figuraOk {
		t.Errorf("%d trocas, figura %d", c.barra.trocas, c.barra.v.figura)
	}
}

func esperando(n int) modelo.Status {
	return modelo.Status{Estado: modelo.AguardandoConfirmacao, Exclusoes: n}
}

func TestTrazerDeVolta(t *testing.T) {
	c := abrirCena(t, esperando(60))
	c.p.cliques <- itemTrazer
	c.fez("trazer")
}

func TestExcluirSoDepoisDeConfirmar(t *testing.T) {
	c := abrirCena(t, esperando(60))
	c.p.cliques <- itemExcluir
	if q := <-c.sis.perguntas; !strings.Contains(q, "Excluir 60 itens") {
		t.Errorf("pergunta: %q", q)
	}
	c.p.cliques <- itemExcluir // com a janela aberta, não abre outra
	c.assentar()
	if len(c.sis.perguntas) != 0 {
		t.Fatal("abriu duas perguntas")
	}
	c.sis.respostas <- false
	// Depois de um não, dá para perguntar de novo.
	c.ate("nova pergunta", func() bool {
		c.p.cliques <- itemExcluir
		time.Sleep(time.Millisecond)
		return len(c.sis.perguntas) > 0
	})
	if slices.Contains(c.motor.feitas(), "excluir") {
		t.Fatal("excluiu sem confirmação")
	}
	c.sis.respostas <- true
	c.fez("agora", "excluir")
}

func TestRespostaAntigaNaoVale(t *testing.T) {
	for nome, mudar := range map[string]func(c *cena){
		"outro número": func(c *cena) { c.motor.mudar(esperando(61)) },
		"outro estado": func(c *cena) { c.motor.mudar(modelo.Status{Estado: modelo.SemConexao, Exclusoes: 60}) },
		"outro ciclo, mesmo número": func(c *cena) {
			s := esperando(60)
			s.Ultima = meioDia
			c.motor.mudar(s)
		},
		"mudou e voltou": func(c *cena) {
			c.motor.mudar(esperando(61))
			c.ate("61", func() bool { return strings.Contains(c.barra.linha(itemExcluir).texto, "61") })
			c.motor.mudar(esperando(60))
			c.ate("60", func() bool { return strings.Contains(c.barra.linha(itemExcluir).texto, "60") })
		},
	} {
		t.Run(nome, func(t *testing.T) {
			c := abrirCena(t, esperando(60))
			c.p.cliques <- itemExcluir
			<-c.sis.perguntas
			mudar(c)
			c.sis.respostas <- true
			c.ate("aviso", c.sis.avisou(textoMudou))
			c.assentar()
			c.fez("agora")
		})
	}
}

// O motor pode demorar a trocar o Status depois de responder; este nunca troca.
func TestTrazerDesfazAPerguntaAberta(t *testing.T) {
	c := abrirCena(t, esperando(60))
	c.p.cliques <- itemExcluir
	<-c.sis.perguntas
	c.p.cliques <- itemTrazer
	c.fez("trazer")
	select {
	case c.sis.respostas <- true:
		t.Error("a pergunta continuou aberta")
	case <-time.After(300 * time.Millisecond):
	}
	c.assentar()
	c.fez("trazer", "agora")
	// Quem muda de ideia ainda pode pedir de novo, com outra pergunta.
	c.p.cliques <- itemExcluir
	<-c.sis.perguntas
	c.sis.respostas <- true
	c.fez("trazer", "agora", "excluir")
}

// O OK pode ter sido dado no instante em que a janela era fechada.
func TestRespostaDadaAntesDeTrazerNaoVale(t *testing.T) {
	m := &motorFalso{s: esperando(60)}
	p := novoPainel(m, &barraFalsa{}, &sistemaFalso{}, Opcoes{})
	p.receber(m.Status())
	versao := p.versao
	p.clicar(t.Context(), itemTrazer)
	p.responder(t.Context(), resposta{versao, true})
	if got := m.feitas(); !slices.Equal(got, []string{"trazer"}) {
		t.Errorf("chamadas %v", got)
	}
}

// O motor já mudou, mas o menu que a pessoa viu ainda era o anterior.
func TestCliqueNumMenuAntigo(t *testing.T) {
	for _, i := range []item{itemExcluir, itemTrazer} {
		c := abrirCena(t, esperando(60))
		c.motor.mu.Lock()
		c.motor.s = esperando(90) // sem passar pelo canal
		c.motor.mu.Unlock()
		c.p.cliques <- i
		c.ate("aviso", c.sis.avisou(textoMudou))
		c.fez()
		if len(c.sis.perguntas) != 0 {
			t.Error("perguntou com o número antigo")
		}
		if l := c.barra.linha(itemExcluir); !strings.Contains(l.texto, "90") {
			t.Errorf("menu ficou em %q", l.texto)
		}
	}
}

func TestEncerrarComPerguntaAberta(t *testing.T) {
	for _, como := range []func(c *cena){
		func(c *cena) { c.parar(nil) },
		func(c *cena) { c.p.cliques <- itemSair },
	} {
		c := abrirCena(t, esperando(60))
		c.p.cliques <- itemExcluir
		<-c.sis.perguntas
		como(c)
		c.terminou()
		c.fez()
	}
}

// Fim de sessão não pode parecer que a pessoa escolheu Sair.
func TestFimDaSessaoNaoPareceSair(t *testing.T) {
	for _, x := range []struct {
		como func(c *cena)
		quer error
	}{
		{func(c *cena) { c.parar(ErrFimDaSessao) }, ErrFimDaSessao},
		{func(c *cena) { c.parar(nil) }, nil},
		{func(c *cena) { c.p.cliques <- itemSair }, nil},
	} {
		c := abrirCena(t, modelo.Status{Estado: modelo.Sincronizado})
		x.como(c)
		c.terminou()
		if !errors.Is(c.erro, x.quer) {
			t.Errorf("veio %v, queria %v", c.erro, x.quer)
		}
	}
}

func TestCliquesEnquantoOStatusMuda(t *testing.T) {
	c := abrirCena(t, esperando(1))
	var g sync.WaitGroup
	g.Go(func() {
		for i := range 2000 {
			c.motor.mudar([]modelo.Status{esperando(i + 1), {Estado: modelo.Pausado}, {Estado: modelo.Sincronizado, Avisos: avisos(i % 15)}}[i%3])
		}
	})
	g.Go(func() {
		for i := range 2000 {
			c.p.cliques <- []item{itemExcluir, itemPausar, itemRetomar, itemSincronizar, itemPasta}[i%5]
		}
	})
	g.Wait()
	c.motor.mudar(modelo.Status{Estado: modelo.Pausado})
	c.ate("fim", func() bool { return c.barra.linha(itemRetomar).visivel })
	if slices.Contains(c.motor.feitas(), "excluir") {
		t.Error("excluiu sem resposta")
	}
}

func TestInstanciaUnica(t *testing.T) {
	dir := t.TempDir()
	soltar, err := InstanciaUnica(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstanciaUnica(dir); !errors.Is(err, ErrJaRodando) {
		t.Fatalf("segunda vez: %v", err)
	}
	outra, err := InstanciaUnica(t.TempDir())
	if err != nil {
		t.Fatalf("outra conta: %v", err)
	}
	outra()
	soltar()
	soltar()
	if soltar, err = InstanciaUnica(dir); err != nil {
		t.Fatalf("depois de soltar: %v", err)
	}
	soltar()
}

func TestRodarRecusaOpcoesRuins(t *testing.T) {
	for _, op := range []Opcoes{
		{Pasta: "nuvem", Nuvem: "https://n.ts.net"},
		{Pasta: t.TempDir(), Nuvem: "file:///c:/windows/system32/calc.exe"},
		{Pasta: t.TempDir(), Nuvem: ""},
	} {
		if err := Rodar(context.Background(), &motorFalso{}, op); err == nil || rodou.Load() {
			t.Errorf("aceitou %+v", op)
		}
	}
}
