package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/janela"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/servidorteste"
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
		fim <- tl.etapa(t.Context(), janela.Estado{Tela: janela.Entrar}, "entrar", func(ctx context.Context, p janela.Pedido) error {
			return conectar(ctx, dir, p)
		})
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
