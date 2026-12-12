package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"conceito-cloud/sync/internal/bandeja"
	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/servidorteste"
)

type saidaFalsa struct {
	trava sync.Mutex
	b     strings.Builder
}

func (t *saidaFalsa) Write(p []byte) (int, error) {
	t.trava.Lock()
	defer t.trava.Unlock()
	return t.b.Write(p)
}

func (t *saidaFalsa) String() string {
	t.trava.Lock()
	defer t.trava.Unlock()
	return t.b.String()
}

func TestRodar(t *testing.T) {
	s := servidorteste.Iniciar(t)
	var pastas, dirs []string
	for _, c := range s.Contas {
		dir, pasta := t.TempDir(), filepath.Join(t.TempDir(), "Nuvem")
		dirs, pastas = append(dirs, dir), append(pastas, pasta)
		t.Setenv("CONCEITO_SYNC_DIR", dir)
		entrada := strings.NewReader(s.URL + "\n" + c.Usuario + "\n" + c.Senha + "\n" + pasta + "\n")
		if err := executar(context.Background(), []string{"entrar"}, entrada, &saidaFalsa{}); err != nil {
			t.Fatal(err)
		}
	}
	// rodar sincroniza a conta k até f valer.
	rodar := func(k int, f func(saida string) bool) {
		t.Helper()
		t.Setenv("CONCEITO_SYNC_DIR", dirs[k])
		ctx, parar := context.WithCancel(context.Background())
		defer parar()
		saida, fim := &saidaFalsa{}, make(chan error, 1)
		go func() { fim <- executar(ctx, []string{"rodar"}, strings.NewReader(""), saida) }()
		for limite := time.Now().Add(20 * time.Second); !f(saida.String()); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(limite) {
				t.Fatalf("não aconteceu; saída:\n%s", saida)
			}
		}
		if err := executar(ctx, []string{"rodar"}, strings.NewReader(""), &saidaFalsa{}); !errors.Is(err, bandeja.ErrJaRodando) {
			t.Error("deixou abrir duas vezes:", err)
		}
		parar()
		if err := <-fim; err != nil {
			t.Fatal(err)
		}
	}
	pronto := func(s string) bool { return strings.Contains(s, "tudo sincronizado") }
	rodar(0, pronto)
	if err := os.WriteFile(filepath.Join(pastas[0], "Empresa", "a.txt"), []byte("oi"), 0o644); err != nil {
		t.Fatal(err)
	}
	velho := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(pastas[0], "Empresa", "a.txt"), velho, velho)
	rodar(0, pronto)
	rodar(1, func(string) bool {
		b, _ := os.ReadFile(filepath.Join(pastas[1], "Empresa", "a.txt"))
		return string(b) == "oi"
	})

	// Um estado com defeito é posto de lado, e os dois lados se reencontram.
	if err := os.WriteFile(filepath.Join(dirs[1], "estado.db"), []byte(strings.Repeat("lixo", 2000)), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dirs[1], "estado.db-wal"))
	rodar(1, pronto)
	achados, _ := filepath.Glob(filepath.Join(dirs[1], "estado.db.antigo-*"))
	if len(achados) != 1 {
		t.Error("não guardou o estado com defeito:", achados)
	}
	itens, _ := os.ReadDir(filepath.Join(pastas[1], "Empresa"))
	if len(itens) != 1 {
		t.Error("duplicou:", itens)
	}
	log, _ := os.ReadFile(filepath.Join(dirs[1], "sincronizacao.log"))
	if !strings.Contains(string(log), "posto de lado") || strings.Contains(string(log), s.Contas[1].Senha) {
		t.Errorf("registro:\n%s", log)
	}

	// A nuvem mudou de endereço: mesma conta, mesma pasta, e tudo continua.
	t.Setenv("CONCEITO_SYNC_DIR", dirs[0])
	novo := strings.Replace(s.URL, "127.0.0.1", "localhost", 1)
	entrada := strings.NewReader(novo + "\n\n" + s.Contas[0].Senha + "\n\n")
	if err := executar(context.Background(), []string{"entrar"}, entrada, &saidaFalsa{}); err != nil {
		t.Fatal(err)
	}
	rodar(0, pronto)

	// Outra conta na mesma pasta é recusada: os arquivos pessoais de uma iriam para a outra.
	c, _ := config.Ler(dirs[1])
	c.Pasta = pastas[0]
	if err := c.Gravar(dirs[1]); err != nil {
		t.Fatal(err)
	}
	rodar(1, func(s string) bool { return strings.Contains(s, "outra conta") })
}

func TestRegistroNaoCresceSemFim(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "r.log")
	r, err := abrirRegistro(caminho)
	if err != nil {
		t.Fatal(err)
	}
	grande := strings.Repeat("x", 1<<20)
	for range 14 {
		r.anotar(grande)
	}
	r.fechar()
	r.anotar("depois de fechar não quebra")
	for _, c := range []string{caminho, caminho + ".1"} {
		if i, err := os.Stat(c); err != nil || i.Size() > 7<<20 {
			t.Error(c, i, err)
		}
	}
}

func TestLinha(t *testing.T) {
	l := linha(modelo.Status{Estado: modelo.Sincronizado, Avisos: []modelo.Aviso{{Caminho: "Empresa/con", Motivo: "reservado"}}})
	if !strings.HasPrefix(l, "tudo sincronizado\n") || !strings.Contains(l, "Empresa/con: reservado") {
		t.Error(l)
	}
}
