package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/cofre"
	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/janela"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/servidorteste"
	"conceito-cloud/sync/internal/varredura"
)

// Conecta pela etapa da janela, com a nuvem de verdade, sem abrir navegador.
func TestConectarPelaJanela(t *testing.T) {
	s := servidorteste.Iniciar(t)
	dir, pasta := t.TempDir(), filepath.Join(t.TempDir(), "Nuvem")
	t.Setenv("CONCEITO_SYNC_DIR", dir)
	tl, err := novaTela("teste")
	if err != nil {
		t.Fatal(err)
	}
	defer tl.j.Encerrar()
	fim := make(chan bool, 1)
	go func() {
		fim <- tl.etapa(t.Context(), janela.Estado{Tela: janela.Entrar}, func(ctx context.Context, p janela.Pedido) error {
			return tl.conectar(ctx, dir, pasta, p)
		}, "entrar")
	}()
	for limite := time.Now().Add(5 * time.Second); tl.ver().Tela != janela.Entrar; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatal("a etapa não apareceu")
		}
	}
	conta := s.Contas[0]
	p := janela.Pedido{Acao: "entrar", Servidor: s.URL, Usuario: conta.Usuario, Senha: "errada", Pasta: pasta}
	if err := tl.pedir(t.Context(), p); err == nil || !strings.Contains(err.Error(), "incorretos") {
		t.Fatalf("senha errada: %v", err)
	}
	if err := tl.pedir(t.Context(), janela.Pedido{Acao: "remover"}); err == nil {
		t.Fatal("aceitou o botão de outra tela")
	}
	p.Senha = " " + conta.Senha + " " // colada com espaços
	if err := tl.pedir(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if !<-fim {
		t.Fatal("a etapa não terminou")
	}
	if c, err := config.Ler(dir); err != nil || c.Pasta != pasta {
		t.Fatalf("configuração: %+v, %v", c, err)
	}
	if err := tl.pedir(t.Context(), p); err == nil {
		t.Fatal("aceitou conectar duas vezes")
	}
}

// Entra pelo navegador com a nuvem de verdade; o teste faz o papel da página e da pessoa.
func TestConectarPeloNavegador(t *testing.T) {
	s := servidorteste.Iniciar(t)
	dir, casa := t.TempDir(), t.TempDir()
	t.Setenv("CONCEITO_SYNC_DIR", dir)
	t.Setenv("HOME", casa)
	t.Setenv("USERPROFILE", casa)
	padrao := filepath.Join(casa, "Conceito Cloud")
	tl, err := novaTela("teste")
	if err != nil {
		t.Fatal(err)
	}
	defer tl.j.Encerrar()

	pagina := make(chan url.Values, 1)
	original := abrirNavegador
	defer func() { abrirNavegador = original }()
	abrirNavegador = func(endereco string) error {
		u, err := url.Parse(endereco)
		if err != nil || !strings.HasPrefix(endereco, s.URL+"/conectar-computador?") {
			t.Errorf("abriu %s: %v", endereco, err)
		}
		pagina <- u.Query()
		return nil
	}
	voltar := func(q url.Values, resposta url.Values) int {
		r, err := http.Get("http://127.0.0.1:" + q.Get("porta") + "/volta?" + resposta.Encode())
		if err != nil {
			t.Error(err)
			return 0
		}
		r.Body.Close()
		return r.StatusCode
	}
	autorizar := func(conta int, q url.Values) string {
		corpo, _ := json.Marshal(map[string]string{"nome": q.Get("nome"), "desafio": q.Get("desafio")})
		r, _ := http.NewRequest("POST", s.URL+"/api/v1/auth/computador", bytes.NewReader(corpo))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Conceito-CSRF", "1")
		r.Header.Set("Cookie", s.Contas[conta].Cookie)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Error(err)
			return ""
		}
		defer res.Body.Close()
		var c struct{ Codigo string }
		if err := json.NewDecoder(res.Body).Decode(&c); err != nil || c.Codigo == "" {
			t.Errorf("autorizar: %d %v", res.StatusCode, err)
		}
		return c.Codigo
	}
	// clicar começa um pedido, como o botão da janela.
	tl.mudar(tl.ver, func(ctx context.Context, p janela.Pedido) error { return tl.conectar(ctx, dir, padrao, p) })
	clicar := func(pasta string) chan error {
		fim := make(chan error, 1)
		go func() { fim <- tl.pedir(t.Context(), janela.Pedido{Acao: "google", Servidor: s.URL, Pasta: pasta}) }()
		return fim
	}
	entrar := func(conta int, pasta string) error {
		fim := clicar(pasta)
		q := <-pagina
		codigo := autorizar(conta, q)
		if st := voltar(q, url.Values{"codigo": {codigo}, "estado": {"outro"}}); st != 404 {
			t.Errorf("aceitou a volta de outro pedido: %d", st)
		}
		if st := voltar(q, url.Values{"codigo": {codigo}, "estado": {q.Get("estado")}}); st != 200 {
			t.Errorf("volta: %d", st)
		}
		return <-fim
	}
	conferir := func(conta int, pasta string) {
		t.Helper()
		c, err := config.Ler(dir)
		if err != nil || c.Usuario != s.Contas[conta].Usuario || c.Pasta != pasta {
			t.Fatalf("configuração: %+v, %v", c, err)
		}
		if _, err := cofre.Ler(c.Servidor, c.Usuario); err != nil {
			t.Fatal(err)
		}
	}

	// Desistir na janela, e depois na página.
	fim := clicar(padrao)
	<-pagina
	if err := tl.pedir(t.Context(), janela.Pedido{Acao: "cancelar"}); err != nil {
		t.Fatal(err)
	}
	if err := <-fim; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelar na janela: %v", err)
	}
	fim = clicar(padrao)
	q := <-pagina
	voltar(q, url.Values{"cancelado": {"1"}, "estado": {q.Get("estado")}})
	if err := <-fim; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelar na página: %v", err)
	}

	if err := entrar(0, padrao); err != nil {
		t.Fatal(err)
	}
	conferir(0, padrao)
	// A sincronização marca a pasta; a segunda conta não pode cair nela.
	if err := varredura.PrepararRaiz(padrao, s.Contas[0].Usuario, nil); err != nil {
		t.Fatal(err)
	}
	if err := entrar(1, padrao); err != nil {
		t.Fatal(err)
	}
	conferir(1, padrao+" - "+s.Contas[1].Usuario)
	if err := entrar(0, padrao+" "); err != nil {
		t.Fatal(err)
	}
	conferir(0, padrao)
}

func TestPastaEscolhidaDeOutraContaSoAvisa(t *testing.T) {
	pasta := t.TempDir()
	if err := varredura.PrepararRaiz(pasta, "ana@exemplo.com", nil); err != nil {
		t.Fatal(err)
	}
	if p, err := pastaDaConta(pasta, "outra", "Ana@exemplo.com"); err != nil || p != pasta {
		t.Fatalf("a própria conta: %q, %v", p, err)
	}
	if _, err := pastaDaConta(pasta, "outra", "beto@exemplo.com"); err == nil || !strings.Contains(err.Error(), "outra conta") {
		t.Fatalf("a pasta de outra conta: %v", err)
	}
}

type motorParado struct {
	modelo.Motor
	s        modelo.Status
	resposta []bool
}

func (m *motorParado) Status() modelo.Status          { return m.s }
func (m *motorParado) ResolverExclusoes(excluir bool) { m.resposta = append(m.resposta, excluir) }

// A resposta a uma lista de exclusões não pode valer para outra.
func TestPainelSoExcluiAListaQueEstavaNaTela(t *testing.T) {
	m := &motorParado{s: modelo.Status{Estado: modelo.AguardandoConfirmacao, Exclusoes: 60, Ultima: time.Unix(1, 0)}}
	p := &painel{motor: m}
	e := p.ver()
	if e.Exclusoes != 60 || e.Figura != "atencao" {
		t.Fatalf("painel: %+v", e)
	}
	m.s.Ultima = time.Unix(2, 0)
	if err := p.agir(t.Context(), janela.Pedido{Acao: "excluir", Pedido: e.Pedido}); err == nil || len(m.resposta) != 0 {
		t.Fatal("excluiu uma lista que a pessoa não viu")
	}
	if err := p.agir(t.Context(), janela.Pedido{Acao: "excluir", Pedido: p.ver().Pedido}); err != nil || len(m.resposta) != 1 {
		t.Fatalf("não excluiu: %v", err)
	}
	m.s.Estado = modelo.Sincronizado
	if err := p.agir(t.Context(), janela.Pedido{Acao: "trazer", Pedido: p.ver().Pedido}); err == nil {
		t.Fatal("respondeu a um pedido que não existe mais")
	}
}
