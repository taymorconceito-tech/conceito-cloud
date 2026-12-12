package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/servidorteste"
)

func TestEnderecoQueLevaAOutraPagina(t *testing.T) {
	s := httptest.NewServer(http.RedirectHandler("/login", http.StatusFound))
	defer s.Close()
	_, err := conferirConta(t.Context(), &config.Config{Servidor: s.URL, Usuario: "ana@exemplo.com"}, "x")
	if err == nil || !strings.Contains(err.Error(), "outra página") {
		t.Fatalf("veio %v", err)
	}
}

func TestEntrarStatusESair(t *testing.T) {
	s := servidorteste.Iniciar(t)
	dir, pasta := t.TempDir(), filepath.Join(t.TempDir(), "Nuvem")
	t.Setenv("CONCEITO_SYNC_DIR", dir)
	rodar := func(entrada string, args ...string) (string, error) {
		var saida strings.Builder
		err := executar(context.Background(), args, strings.NewReader(entrada), &saida)
		return saida.String(), err
	}
	conta := s.Contas[0]
	precisaErro := func(err error, trecho string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), trecho) {
			t.Fatalf("queria erro com %q, veio %v", trecho, err)
		}
	}

	_, err := rodar("", "status")
	precisaErro(err, "ainda não configurado")
	_, err = rodar(s.URL+"\n"+conta.Usuario+"\nerrada\n"+pasta+"\n", "entrar")
	precisaErro(err, "senha de app incorretos")
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		t.Fatal("senha errada não pode deixar configuração")
	}

	saida, err := rodar(s.URL+"\n"+strings.ToUpper(conta.Usuario)+"\n"+conta.Senha+"\n"+pasta+"\n", "entrar")
	if err != nil || !strings.Contains(saida, "Pronto, Ana") {
		t.Fatalf("entrar: %v\n%s", err, saida)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "config.json")); strings.Contains(string(b), conta.Senha) {
		t.Fatal("a senha foi parar no config.json")
	}
	if saida, err = rodar("", "status"); err != nil || !strings.Contains(saida, "funcionando") {
		t.Fatalf("status: %v\n%s", err, saida)
	}
	// De novo, aceitando tudo o que já estava: só a senha é pedida.
	if _, err = rodar("\n\n"+conta.Senha+"\n\n", "entrar"); err != nil {
		t.Fatal(err)
	}
	if _, err = rodar("", "sair"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pasta); err != nil {
		t.Fatal("sair não pode apagar a pasta")
	}
	_, err = rodar("", "status")
	precisaErro(err, "ainda não configurado")
}
