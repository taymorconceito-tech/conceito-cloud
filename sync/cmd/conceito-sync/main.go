// Programa de sincronização da Conceito Cloud (ADR 0006).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"conceito-cloud/sync/internal/cofre"
	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/instalador"
	"conceito-cloud/sync/internal/nuvem"
	"conceito-cloud/sync/internal/tunel"
)

const uso = `Uso: conceito-sync <comando>

  entrar   liga este computador à nuvem (pede o endereço, o e-mail e a senha de app)
  abrir    sincroniza, com um ícone ao lado do relógio
  rodar    sincroniza sem ícone, mostrando o andamento aqui, até Ctrl+C
  status   mostra a conta e confere a conexão
  sair     esquece a conta neste computador; os arquivos da pasta ficam

  instalar      abre a janela que põe o programa no Windows, com atalho no menu Iniciar
  desinstalar   abre a janela que tira o programa e a conta deste computador; os arquivos da pasta ficam
`

func main() {
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt)
	defer parar()
	if err := executar(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func executar(ctx context.Context, args []string, entrada io.Reader, saida io.Writer) error {
	comando := ""
	if len(args) > 0 {
		comando, args = args[0], args[1:]
	}
	switch comando {
	case "entrar":
		if comJanelas {
			return falhaAoAbrir(conectarNaJanela(ctx))
		}
		return entrar(ctx, args, entrada, saida)
	case "status":
		return status(ctx, saida)
	case "sair":
		return sair(saida)
	case "abrir":
		return falhaAoAbrir(abrir(ctx))
	case "rodar":
		return rodar(ctx, saida)
	case "instalar":
		return falhaAoAbrir(instalarNaJanela(ctx))
	case "desinstalar":
		return falhaAoAbrir(desinstalarNaJanela(ctx))
	case "":
		if !comJanelas {
			fmt.Fprint(saida, uso)
			return nil
		}
		if !instalador.Instalado() {
			return falhaAoAbrir(instalarNaJanela(ctx))
		}
		return falhaAoAbrir(abrirNaJanela(ctx))
	case "ajuda", "-h", "--help":
		fmt.Fprint(saida, uso)
		return nil
	}
	return fmt.Errorf("comando desconhecido: %s\n\n%s", comando, uso)
}

func entrar(ctx context.Context, args []string, entrada io.Reader, saida io.Writer) error {
	opcoes := flag.NewFlagSet("entrar", flag.ContinueOnError)
	opcoes.SetOutput(saida)
	servidor := opcoes.String("servidor", "", "endereço da nuvem")
	usuario := opcoes.String("usuario", "", "e-mail da conta")
	pasta := opcoes.String("pasta", "", "pasta a sincronizar neste computador")
	// Sem opção para a senha: ela ficaria no histórico do terminal.
	if err := opcoes.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	anterior, err := config.Ler(dir)
	if err != nil && !errors.Is(err, config.ErrNaoConfigurado) {
		return err
	}
	if anterior.Pasta == "" {
		if anterior.Pasta, err = config.PastaPadrao(); err != nil {
			return err
		}
	}

	linhas := bufio.NewReader(entrada)
	perguntar := func(valor, texto, padrao string) (string, error) {
		if valor != "" {
			return valor, nil
		}
		if padrao != "" {
			texto += " [" + padrao + "]"
		}
		fmt.Fprint(saida, texto+": ")
		l, err := linhas.ReadString('\n')
		if err != nil && l == "" {
			return "", errors.New("cancelado")
		}
		if l = strings.TrimSpace(l); l == "" {
			l = padrao
		}
		return l, nil
	}

	var c config.Config
	if c.Servidor, err = perguntar(*servidor, "Endereço da nuvem", anterior.Servidor); err != nil {
		return err
	}
	if c.Servidor, err = config.NormalizarServidor(c.Servidor); err != nil {
		return err
	}
	if c.Usuario, err = perguntar(*usuario, "E-mail", anterior.Usuario); err != nil {
		return err
	}
	fmt.Fprintln(saida, "Crie uma senha de app na nuvem, em Configurações. Não é a senha do Google.")
	mostrar := ocultarDigitacao(entrada)
	senha, err := perguntar("", "Senha de app", "")
	mostrar()
	fmt.Fprintln(saida)
	if err != nil {
		return err
	}

	nome, err := conferirConta(ctx, &c, senha)
	if err != nil {
		return err
	}
	if c.Pasta, err = perguntar(*pasta, "Pasta neste computador", anterior.Pasta); err != nil {
		return err
	}
	if err := guardarConta(dir, &c, senha); err != nil {
		return err
	}
	fmt.Fprintf(saida, "Pronto, %s. A pasta da nuvem neste computador é %s\n", nome, c.Pasta)
	return nil
}

// conferirConta pergunta à nuvem se a senha vale, e acerta em c o e-mail como está lá.
func conferirConta(ctx context.Context, c *config.Config, senha string) (nome string, err error) {
	quem, err := nuvem.Novo(c.Servidor, c.Usuario, senha).Quem(ctx)
	if err != nil {
		return "", explicar(err)
	}
	c.Usuario = quem.Email
	return quem.Nome, nil
}

// guardarConta troca a conta deste computador por c, já conferida, e cria a pasta.
func guardarConta(dir string, c *config.Config, senha string) error {
	anterior, err := config.Ler(dir)
	if err != nil && !errors.Is(err, config.ErrNaoConfigurado) {
		return err
	}
	if c.Pasta, err = config.PrepararPasta(c.Pasta); err != nil {
		return err
	}
	if err := cofre.Guardar(c.Nuvem(), c.Usuario, senha); err != nil {
		return fmt.Errorf("não consegui guardar a senha: %w", err)
	}
	if err := c.Gravar(dir); err != nil {
		return err
	}
	if anterior.Servidor != "" && (anterior.Nuvem() != c.Nuvem() || anterior.Usuario != c.Usuario) {
		// A senha da conta anterior não serve mais para nada aqui. Se não der para apagar, paciência.
		_ = cofre.Apagar(anterior.Nuvem(), anterior.Usuario)
	}
	return nil
}

func status(ctx context.Context, saida io.Writer) error {
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	c, err := config.Ler(dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(saida, "Nuvem: %s\nConta: %s\nPasta: %s\n", c.Nuvem(), c.Usuario, c.Pasta)
	senha, err := cofre.Ler(c.Nuvem(), c.Usuario)
	if err != nil {
		return err
	}
	if c.SSH != "" {
		t, err := ligarTunel(ctx, dir, c.SSH)
		if errors.Is(err, tunel.ErrPortaOcupada) {
			return errors.New("o programa está aberto: veja o andamento no painel dele")
		}
		if err != nil {
			return err
		}
		defer t.Fechar()
	}
	if _, err := nuvem.Novo(c.Servidor, c.Usuario, senha).Quem(ctx); err != nil {
		return explicar(err)
	}
	fmt.Fprintln(saida, "Conexão: funcionando")
	return nil
}

func sair(saida io.Writer) error {
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	c, err := config.Ler(dir)
	if err != nil {
		return err
	}
	if err := errors.Join(cofre.Apagar(c.Nuvem(), c.Usuario), config.Apagar(dir)); err != nil {
		return err
	}
	fmt.Fprintf(saida, "Conta removida deste computador. Os arquivos continuam em %s\n", c.Pasta)
	fmt.Fprintln(saida, "Para cancelar a senha de app, use Configurações na nuvem.")
	return nil
}

// explicar troca os erros mais comuns por algo que a pessoa consegue resolver.
func explicar(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case nuvem.TemStatus(err, 401):
		return errors.New("e-mail ou senha de app incorretos, ou a senha foi revogada. A senha de app é a que a nuvem cria em Configurações, e não a que você usa para entrar")
	case nuvem.TemStatus(err, 301), nuvem.TemStatus(err, 302), nuvem.TemStatus(err, 303), nuvem.TemStatus(err, 307), nuvem.TemStatus(err, 308):
		return errors.New("este endereço leva a outra página antes de chegar à nuvem, como uma tela de login. Confira o endereço")
	case nuvem.TemStatus(err, 429):
		return errors.New("muitas tentativas: espere 15 minutos")
	case nuvem.TemStatus(err, 404):
		return errors.New("a nuvem neste endereço não tem este recurso. Confira o endereço, ou peça a quem cuida dela para atualizar")
	case errors.Is(err, nuvem.ErrSemConexao):
		return fmt.Errorf("não consegui falar com a nuvem. Confira o endereço e, se vocês usam o Tailscale, se ele está ligado. Detalhe: %w", err)
	}
	return err
}
