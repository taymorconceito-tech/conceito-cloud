package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"conceito-cloud/sync/internal/bandeja"
	"conceito-cloud/sync/internal/cofre"
	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/instalador"
	"conceito-cloud/sync/internal/janela"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/motor"
	"conceito-cloud/sync/internal/nuvem"
	"conceito-cloud/sync/internal/tunel"
	"conceito-cloud/sync/internal/varredura"
)

var (
	errNaoFechou      = errors.New("o programa está aberto e não fechou. Clique no ícone ao lado do relógio, escolha Sair e tente de novo")
	errAcao           = errors.New("este botão não vale mais nesta tela")
	errFaltaAutorizar = errors.New("falta autorizar este computador no servidor. Rode lá o comando abaixo e clique em Entrar com o Google de novo")
	errMudou          = errors.New("a lista de exclusões mudou nesse meio-tempo, então nada foi feito. Confira de novo")
)

// tela é a janela do programa e o que ela mostra agora. A mesma janela passa de uma etapa a outra.
type tela struct {
	trava sync.Mutex
	// estado e agir são trocados a cada etapa.
	estado func() janela.Estado
	agir   func(context.Context, janela.Pedido) error
	// comando é o que a etapa de entrar pede para rodar no servidor.
	comando string
	// desistir interrompe a espera pelo navegador, se houver uma.
	desistir context.CancelFunc
	// fazendo deixa passar um pedido por vez.
	fazendo sync.Mutex
	j       *janela.Janela
}

func novaTela(perfil string) (*tela, error) {
	t := &tela{}
	t.mudar(func() janela.Estado { return janela.Estado{} }, nil)
	j, err := janela.Nova(perfil, t.ver, t.pedir)
	t.j = j
	return t, err
}

func (t *tela) mudar(estado func() janela.Estado, agir func(context.Context, janela.Pedido) error) {
	t.trava.Lock()
	defer t.trava.Unlock()
	t.estado, t.agir = estado, agir
}

func (t *tela) ver() janela.Estado {
	t.trava.Lock()
	f, comando := t.estado, t.comando
	t.trava.Unlock()
	e := f()
	e.Versao, e.Comando = nuvem.Versao, comando
	return e
}

func (t *tela) pedir(ctx context.Context, p janela.Pedido) error {
	// Qualquer clique novo vale mais que uma espera pelo navegador, que pode ter sido abandonada.
	t.pararEspera()
	if p.Acao == "cancelar" {
		return nil
	}
	t.fazendo.Lock()
	defer t.fazendo.Unlock()
	t.trava.Lock()
	f := t.agir
	t.trava.Unlock()
	if f == nil {
		return errAcao
	}
	return f(ctx, p)
}

// esperar devolve um contexto que pararEspera encerra.
func (t *tela) esperar(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancelar := context.WithCancel(ctx)
	t.trava.Lock()
	defer t.trava.Unlock()
	t.desistir = cancelar
	return ctx, cancelar
}

func (t *tela) pararEspera() {
	t.trava.Lock()
	defer t.trava.Unlock()
	if t.desistir != nil {
		t.desistir()
		t.desistir = nil
	}
}

// etapa mostra e até uma das ações dar certo (true) ou a pessoa fechar a janela (false).
func (t *tela) etapa(ctx context.Context, e janela.Estado, f func(context.Context, janela.Pedido) error, acoes ...string) bool {
	feito := make(chan struct{})
	t.mudar(func() janela.Estado { return e }, func(ctx context.Context, p janela.Pedido) error {
		if !slices.Contains(acoes, p.Acao) {
			return errAcao
		}
		if err := f(ctx, p); err != nil {
			return err
		}
		t.mudar(func() janela.Estado { return e }, nil)
		close(feito)
		return nil
	})
	select {
	case <-feito:
		return true
	case <-ctx.Done():
	case <-t.j.Fechada():
	}
	// Fechar a janela no meio não interrompe o que já começou, só a espera pelo navegador.
	t.pararEspera()
	t.fazendo.Lock()
	defer t.fazendo.Unlock()
	select {
	case <-feito:
		return true
	default:
		t.mudar(func() janela.Estado { return e }, nil)
		return false
	}
}

// mostrarTela abre a janela e a entrega a f.
func mostrarTela(perfil string, f func(*tela) error) error {
	t, err := novaTela(perfil)
	if err != nil {
		return err
	}
	defer t.j.Encerrar()
	return f(t)
}

func instalarNaJanela(ctx context.Context) error {
	return mostrarTela("instalador", func(t *tela) error {
		e := janela.Estado{Tela: janela.Instalar, Instalada: instalador.VersaoInstalada()}
		t.mudar(func() janela.Estado { return e }, nil)
		if err := t.j.Mostrar(); err != nil {
			return err
		}
		t.etapa(ctx, e, func(context.Context, janela.Pedido) error {
			if err := fecharPrograma(); err != nil {
				return err
			}
			if err := instalador.Instalar(nuvem.Versao); err != nil {
				return err
			}
			// O programa instalado abre a janela dele, e esta se fecha.
			return instalador.Abrir()
		}, "instalar")
		return nil
	})
}

func desinstalarNaJanela(ctx context.Context) error {
	return mostrarTela("instalador", func(t *tela) error {
		e := janela.Estado{Tela: janela.Remover}
		t.mudar(func() janela.Estado { return e }, nil)
		if err := t.j.Mostrar(); err != nil {
			return err
		}
		if !t.etapa(ctx, e, func(context.Context, janela.Pedido) error { return remover() }, "remover") {
			return nil
		}
		t.mudar(func() janela.Estado {
			return janela.Estado{Tela: janela.Fim, Mensagem: "A Conceito Cloud foi removida. Na nuvem, em Configurações, revogue a senha de app deste computador."}
		}, nil)
		select {
		case <-ctx.Done():
		case <-t.j.Fechada():
		}
		return nil
	})
}

func remover() error {
	if err := fecharPrograma(); err != nil {
		return err
	}
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	if c, err := config.Ler(dir); err == nil {
		if err := cofre.Apagar(c.Nuvem(), c.Usuario); err != nil {
			return err
		}
	}
	return instalador.Desinstalar(dir)
}

func fecharPrograma() error {
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	if err := bandeja.PedirSaida(dir); errors.Is(err, bandeja.ErrJaRodando) {
		return errNaoFechou
	} else if err != nil {
		return err
	}
	return nil
}

// conectarNaJanela troca a conta ou a pasta e segue sincronizando.
func conectarNaJanela(ctx context.Context) error {
	if err := fecharPrograma(); err != nil {
		return err
	}
	return mostrarTela("conta", func(t *tela) error { return conectarEAbrir(ctx, t) })
}

// abrirNaJanela é o clique duplo no programa instalado.
func abrirNaJanela(ctx context.Context) error {
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	if bandeja.PedirPainel(dir) {
		return nil // já está aberto, e vai mostrar o painel dele
	}
	return mostrarTela("programa", func(t *tela) error {
		c, err := config.Ler(dir)
		if err == nil {
			_, err = cofre.Ler(c.Nuvem(), c.Usuario)
		}
		if errors.Is(err, config.ErrNaoConfigurado) || errors.Is(err, cofre.ErrSemSenha) {
			return conectarEAbrir(ctx, t)
		}
		return sincronizarCom(ctx, t, true)
	})
}

func conectarEAbrir(ctx context.Context, t *tela) error {
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	anterior, err := config.Ler(dir)
	if err != nil && !errors.Is(err, config.ErrNaoConfigurado) {
		return err
	}
	primeira := anterior.Servidor == ""
	if anterior.Pasta == "" {
		if anterior.Pasta, err = config.PastaPadrao(); err != nil {
			return err
		}
	}
	e := janela.Estado{Tela: janela.Entrar, SSH: anterior.SSH, Pasta: anterior.Pasta}
	if anterior.SSH == "" {
		e.Servidor = strings.TrimPrefix(anterior.Servidor, "https://")
	}
	t.mudar(func() janela.Estado { return e }, nil)
	if err := t.j.Mostrar(); err != nil {
		return err
	}
	conectou := t.etapa(ctx, e, func(ctx context.Context, p janela.Pedido) error {
		return t.conectar(ctx, dir, e.Pasta, p)
	}, "google")
	if !conectou {
		return nil
	}
	if primeira {
		// Só na primeira vez: depois vale o que a pessoa escolher. Se falhar, o painel mostra desmarcado.
		_ = bandeja.IniciarComWindows(true, "abrir")
	}
	return sincronizarCom(ctx, t, false)
}

// conectar liga a conta que a pessoa escolheu no navegador. sugerida é a pasta que a janela propôs.
func (t *tela) conectar(ctx context.Context, dir, sugerida string, p janela.Pedido) error {
	var c config.Config
	var err error
	espera, cancelar := t.esperar(ctx)
	defer cancelar()
	t.pedirComando("")
	if p.SSH != "" {
		d, err := tunel.LerDestino(p.SSH)
		if err != nil {
			return err
		}
		c.SSH, c.Servidor = d.String(), tunel.Endereco
		tl, err := ligarTunel(espera, dir, c.SSH)
		if errors.Is(err, tunel.ErrNaoAutorizado) {
			comando, err := tunel.Comando(tunel.Pasta(dir), d, nomeDoComputador())
			if err != nil {
				return err
			}
			t.pedirComando(comando)
			return errFaltaAutorizar
		}
		if err != nil {
			return explicar(err)
		}
		// Quem sincroniza abre o dele.
		defer tl.Fechar()
	} else if c.Servidor, err = config.NormalizarServidor(p.Servidor); err != nil {
		return err
	}
	var senha string
	if c.Usuario, senha, err = nuvem.EntrarPeloNavegador(espera, c.Servidor, nomeDoComputador(), abrirNavegador); err != nil {
		if c.SSH != "" && errors.Is(err, nuvem.ErrSemConexao) {
			return errors.New("o servidor aceitou este computador, mas a nuvem não respondeu nele. Veja se ela está ligada")
		}
		return explicar(err)
	}
	if _, err := conferirConta(ctx, &c, senha); err != nil {
		return err
	}
	if c.Pasta, err = pastaDaConta(p.Pasta, sugerida, c.Usuario); err != nil {
		return err
	}
	return guardarConta(dir, &c, senha)
}

func (t *tela) pedirComando(comando string) {
	t.trava.Lock()
	defer t.trava.Unlock()
	t.comando = comando
}

// abrirNavegador é trocado nos testes.
var abrirNavegador = bandeja.Abrir

func nomeDoComputador() string {
	if n, err := os.Hostname(); err == nil && n != "" {
		return n
	}
	return "Computador"
}

// pastaDaConta evita misturar contas: cada uma tem a sua pasta. Se a pessoa deixou a pasta sugerida,
// e ela é de outra conta, acha uma; se escolheu a pasta, só avisa.
func pastaDaConta(pedida, sugerida, usuario string) (string, error) {
	quem := motor.Identidade(usuario)
	pedida = strings.TrimSpace(pedida)
	if pedida == "" || !varredura.RaizDeOutraConta(pedida, quem) {
		return pedida, nil
	}
	if pedida == strings.TrimSpace(sugerida) {
		padrao, err := config.PastaPadrao()
		if err != nil {
			return "", err
		}
		for _, p := range []string{padrao, padrao + " - " + quem} {
			// Uma pasta que já existe só serve se for desta conta.
			if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) || varredura.ConferirRaiz(p, quem, nil) == nil {
				return p, nil
			}
		}
	}
	return "", errors.New("esta pasta já é de outra conta. Escolha outra pasta para " + usuario)
}

// abrir sincroniza com o ícone, sem mostrar a janela: é como o programa inicia com o Windows.
func abrir(ctx context.Context) error {
	return mostrarTela("programa", func(t *tela) error { return sincronizarCom(ctx, t, false) })
}

// sincronizarCom sincroniza com o ícone, até a pessoa escolher Sair. O painel abre já, se pedido, ou
// quando a pessoa quiser; fechá-lo não para nada.
func sincronizarCom(ctx context.Context, t *tela, mostrar bool) error {
	m, c, fechar, err := preparar()
	if err != nil {
		return err
	}
	defer fechar()
	ctx, parar := context.WithCancel(ctx)
	defer parar()
	aoPedirSaida(parar)
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	p := &painel{motor: m, conta: c}
	p.lerInicio()
	t.mudar(p.ver, p.agir)
	abrirPainel := func() {
		p.lerInicio()
		_ = t.j.Mostrar()
	}
	bandeja.AoPedirPainel(dir, abrirPainel)
	if mostrar {
		abrirPainel()
	}
	fim := make(chan struct{})
	go func() { defer close(fim); _ = m.Rodar(ctx) }()
	err = bandeja.Rodar(ctx, m, bandeja.Opcoes{Pasta: c.Pasta, Nuvem: c.Servidor, Versao: nuvem.Versao,
		AbrirPainel: abrirPainel, ArgumentosInicio: []string{"abrir"}})
	if errors.Is(err, bandeja.ErrFimDaSessao) || errors.Is(err, bandeja.ErrSemIcone) {
		// Sem o ícone a sincronização continua valendo.
		<-fim
		return nil
	}
	parar()
	<-fim
	return err
}

// painel é a etapa em que a sincronização já anda.
type painel struct {
	motor modelo.Motor
	conta config.Config

	trava     sync.Mutex
	inicio    bool
	temInicio bool
}

func (p *painel) lerInicio() {
	ligado, err := bandeja.IniciaComWindows()
	p.trava.Lock()
	defer p.trava.Unlock()
	p.inicio, p.temInicio = ligado, !errors.Is(err, errors.ErrUnsupported)
}

func (p *painel) ver() janela.Estado {
	s := p.motor.Status()
	r := bandeja.Resumir(s, time.Now())
	e := janela.Estado{Tela: janela.Painel, Servidor: p.conta.Servidor, SSH: p.conta.SSH, Usuario: p.conta.Usuario, Pasta: p.conta.Pasta,
		Figura: r.Figura, Titulo: r.Titulo, Detalhe: r.Detalhe, Pausado: s.Estado == modelo.Pausado}
	if s.Estado == modelo.AguardandoConfirmacao {
		e.Exclusoes, e.Pedido = s.Exclusoes, pedidoDe(s)
	}
	for _, a := range s.Avisos {
		e.Avisos = append(e.Avisos, janela.Aviso{Caminho: a.Caminho, Motivo: a.Motivo})
	}
	p.trava.Lock()
	defer p.trava.Unlock()
	e.Inicio, e.TemInicio = p.inicio, p.temInicio
	return e
}

// pedidoDe identifica as exclusões que esperam resposta: um ciclo novo pode trazer outra lista com
// o mesmo número.
func pedidoDe(s modelo.Status) string {
	return strconv.Itoa(s.Exclusoes) + "-" + strconv.FormatInt(s.Ultima.UnixNano(), 36)
}

func (p *painel) agir(_ context.Context, ped janela.Pedido) error {
	switch ped.Acao {
	case "pasta":
		return bandeja.Abrir(p.conta.Pasta)
	case "web":
		return bandeja.Abrir(p.conta.Servidor)
	case "sincronizar":
		p.motor.SincronizarAgora()
	case "pausar":
		p.motor.Pausar()
	case "retomar":
		p.motor.Retomar()
	case "trazer", "excluir":
		// Só vale para a lista que estava na tela.
		if s := p.motor.Status(); s.Estado != modelo.AguardandoConfirmacao || pedidoDe(s) != ped.Pedido {
			return errMudou
		}
		p.motor.ResolverExclusoes(ped.Acao == "excluir")
	case "inicio":
		err := bandeja.IniciarComWindows(ped.Ligar, "abrir")
		p.lerInicio()
		return err
	case "trocar":
		// Outro processo: ele fecha este e abre a janela da conta.
		return instalador.Abrir("entrar")
	default:
		return errAcao
	}
	return nil
}
