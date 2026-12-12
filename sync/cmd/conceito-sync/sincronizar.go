package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"conceito-cloud/sync/internal/bandeja"
	"conceito-cloud/sync/internal/cofre"
	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/motor"
	"conceito-cloud/sync/internal/nuvem"
)

func semConta() bool {
	dir, err := config.Diretorio()
	if err != nil {
		return false
	}
	_, err = config.Ler(dir)
	return errors.Is(err, config.ErrNaoConfigurado)
}

// preparar abre tudo o que a sincronização usa. fechar solta, na ordem certa.
func preparar() (m *motor.Motor, c config.Config, fechar func(), err error) {
	var passos []func()
	desfazer := func() {
		for i := len(passos) - 1; i >= 0; i-- {
			passos[i]()
		}
	}
	defer func() {
		if err != nil {
			desfazer()
		}
	}()
	dir, err := config.Diretorio()
	if err != nil {
		return nil, c, nil, err
	}
	if c, err = config.Ler(dir); err != nil {
		return nil, c, nil, err
	}
	senha, err := cofre.Ler(c.Servidor, c.Usuario)
	if err != nil {
		return nil, c, nil, err
	}
	soltar, err := bandeja.InstanciaUnica(dir)
	if err != nil {
		return nil, c, nil, err
	}
	passos = append(passos, soltar)
	r, err := abrirRegistro(filepath.Join(dir, "sincronizacao.log"))
	if err != nil {
		return nil, c, nil, err
	}
	passos = append(passos, r.fechar)
	r.anotar("aberto, versão " + nuvem.Versao)
	e, err := abrirEstado(dir, c, r.anotar)
	if err != nil {
		r.anotar("estado: " + err.Error())
		return nil, c, nil, err
	}
	passos = append(passos, func() {
		if err := e.Fechar(); err != nil {
			r.anotar("estado: " + err.Error())
		}
	})
	m, err = motor.Novo(motor.Opcoes{Raiz: c.Pasta, Servidor: c.Servidor, Usuario: c.Usuario,
		Nuvem: nuvem.Novo(c.Servidor, c.Usuario, senha), Estado: e, Anotar: r.anotar})
	return m, c, desfazer, err
}

// abrirEstado abre a base desta conta e pasta. Uma base com defeito, ou de outra conta ou pasta, é
// posta de lado e começa outra vazia: sem base, o que existe nos dois lados é comparado do zero.
// No pior caso, algo excluído há pouco volta; nada some.
func abrirEstado(dir string, c config.Config, anotar func(string)) (*estado.Estado, error) {
	arquivo := filepath.Join(dir, "estado.db")
	for tentativa := 0; ; tentativa++ {
		e, err := estado.Abrir(arquivo)
		if err == nil {
			if err = e.Vincular(estado.Conta{Servidor: c.Servidor, Usuario: c.Usuario, Pasta: c.Pasta}); err == nil {
				return e, nil
			}
			e.Fechar()
		}
		if tentativa > 0 || !errors.Is(err, estado.ErrCorrompido) && !errors.Is(err, estado.ErrOutraConta) {
			return nil, err
		}
		anotar("estado posto de lado: " + err.Error())
		lado := arquivo + time.Now().Format(".antigo-20060102-150405")
		for _, fim := range []string{"-wal", "-shm", ""} {
			if err := os.Rename(arquivo+fim, lado+fim); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
	}
}

// aoPedirSaida deixa o instalador fechar o programa para atualizar ou remover.
func aoPedirSaida(parar context.CancelFunc) {
	if dir, err := config.Diretorio(); err == nil {
		bandeja.AoPedirSaida(dir, parar)
	}
}

// abrir sincroniza com o ícone, até a pessoa escolher Sair.
func abrir(ctx context.Context, saida io.Writer) error {
	m, c, fechar, err := preparar()
	if err != nil {
		return falhaAoAbrir(err)
	}
	defer fechar()
	fmt.Fprintln(saida, "Sincronizando. O ícone fica ao lado do relógio.")
	soltarJanela()
	ctx, parar := context.WithCancel(ctx)
	defer parar()
	aoPedirSaida(parar)
	fim := make(chan struct{})
	go func() { defer close(fim); _ = m.Rodar(ctx) }()
	err = bandeja.Rodar(ctx, m, bandeja.Opcoes{Pasta: c.Pasta, Nuvem: c.Servidor, Versao: nuvem.Versao, ArgumentosInicio: []string{"abrir"}})
	if errors.Is(err, bandeja.ErrFimDaSessao) || errors.Is(err, bandeja.ErrSemIcone) {
		// Sem o ícone a sincronização continua valendo.
		<-fim
		return nil
	}
	parar()
	<-fim
	return err
}

// rodar sincroniza mostrando cada mudança de estado numa linha.
func rodar(ctx context.Context, saida io.Writer) error {
	m, c, fechar, err := preparar()
	if err != nil {
		return err
	}
	defer fechar()
	ctx, parar := context.WithCancel(ctx)
	defer parar()
	aoPedirSaida(parar)
	fmt.Fprintf(saida, "Sincronizando %s com %s. Ctrl+C para parar.\n", c.Pasta, c.Servidor)
	status, cancelar := m.Observar()
	var grupo sync.WaitGroup
	grupo.Go(func() {
		anterior := ""
		for s := range status {
			if l := linha(s); l != anterior {
				anterior = l
				fmt.Fprintln(saida, time.Now().Format("15:04:05"), l)
			}
		}
	})
	err = m.Rodar(ctx)
	cancelar()
	grupo.Wait()
	return err
}

func linha(s modelo.Status) string {
	l := map[modelo.Estado]string{
		modelo.Sincronizado:          "tudo sincronizado",
		modelo.Sincronizando:         "sincronizando",
		modelo.Pausado:               "pausado",
		modelo.SemConexao:            "sem conexão; tento de novo em instantes",
		modelo.AguardandoConfirmacao: fmt.Sprintf("parado: %d exclusões de uma vez. Feche com Ctrl+C e rode conceito-sync abrir para decidir no ícone", s.Exclusoes),
		modelo.ComErro:               "erro: " + s.Detalhe,
	}[s.Estado]
	for _, a := range s.Avisos {
		l += fmt.Sprintf("\n         de fora: %s: %s", a.Caminho, a.Motivo)
	}
	return l
}

// registro é o arquivo que conta o que aconteceu, para investigar depois. Fica em dois arquivos de
// no máximo 5 MB, neste computador. Traz nomes de arquivos, mas nunca conteúdo nem senha.
type registro struct {
	trava   sync.Mutex
	caminho string
	f       *os.File
	tamanho int64
}

const tamanhoDoRegistro = 5 << 20

func abrirRegistro(caminho string) (*registro, error) {
	r := &registro{caminho: caminho}
	return r, r.abrir()
}

func (r *registro) abrir() error {
	f, err := os.OpenFile(r.caminho, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.tamanho = f, info.Size()
	return nil
}

// anotar nunca atrapalha a sincronização: se não der para gravar, segue sem registro.
func (r *registro) anotar(l string) {
	r.trava.Lock()
	defer r.trava.Unlock()
	if r.f == nil {
		return
	}
	if r.tamanho > tamanhoDoRegistro {
		r.f.Close()
		r.f = nil
		_ = os.Rename(r.caminho, r.caminho+".1")
		if r.abrir() != nil {
			return
		}
	}
	n, _ := fmt.Fprintln(r.f, time.Now().Format(time.RFC3339), l)
	r.tamanho += int64(n)
}

func (r *registro) fechar() {
	r.trava.Lock()
	defer r.trava.Unlock()
	if r.f != nil {
		r.f.Close()
		r.f = nil
	}
}
