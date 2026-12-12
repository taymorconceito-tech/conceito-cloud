package janela

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func abrirTeste(t *testing.T, agir func(context.Context, Pedido) error) (*Janela, string, string) {
	t.Helper()
	var endereco string
	j, err := nova(func() Estado { return Estado{Tela: Entrar, Usuario: "ana@exemplo.com"} }, agir,
		func(e string) error { endereco = e; return nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.Encerrar)
	if err := j.Mostrar(); err != nil {
		t.Fatal(err)
	}
	base, senha, _ := strings.Cut(endereco, "/#")
	return j, base, senha
}

func TestSoAPropriaJanelaConversa(t *testing.T) {
	agiu := 0
	_, base, senha := abrirTeste(t, func(context.Context, Pedido) error { agiu++; return errors.New("não deu") })
	pedir := func(metodo, caminho, senha, host, origem string) (int, string) {
		t.Helper()
		r, _ := http.NewRequest(metodo, base+caminho, strings.NewReader(`{"acao":"x"}`))
		r.Header.Set("X-Senha", senha)
		if host != "" {
			r.Host = host
		}
		if origem != "" {
			r.Header.Set("Origin", origem)
		}
		resposta, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resposta.Body.Close()
		b, _ := io.ReadAll(resposta.Body)
		return resposta.StatusCode, string(b)
	}
	for nome, c := range map[string][5]string{
		"sem senha":         {"POST", "/acao", "", "", ""},
		"senha errada":      {"POST", "/acao", "errada", "", ""},
		"outro nome":        {"POST", "/acao", senha, "mau.exemplo.com", ""},
		"outra página":      {"POST", "/acao", senha, "", "https://mau.exemplo.com"},
		"estado sem senha":  {"GET", "/estado", "", "", ""},
		"página outro nome": {"GET", "/", "", "mau.exemplo.com", ""},
	} {
		if n, _ := pedir(c[0], c[1], c[2], c[3], c[4]); n != http.StatusForbidden {
			t.Errorf("%s: veio %d", nome, n)
		}
	}
	if agiu != 0 {
		t.Fatal("um pedido recusado foi feito")
	}
	if n, b := pedir("POST", "/acao", senha, "", base); n != 200 || !strings.Contains(b, "não deu") || agiu != 1 {
		t.Fatalf("veio %d %s", n, b)
	}
	if n, b := pedir("GET", "/", "", "", ""); n != 200 || !strings.Contains(b, "janela.js") {
		t.Fatalf("página: %d", n)
	}
}

func TestLigacaoDizSeAJanelaEstaAberta(t *testing.T) {
	j, base, senha := abrirTeste(t, nil)
	ligar := func() *http.Response {
		t.Helper()
		r, err := http.Get(base + "/estado?senha=" + senha)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	esperar := func(r *http.Response, trecho string) {
		t.Helper()
		for l := bufio.NewScanner(r.Body); l.Scan(); {
			if strings.Contains(l.Text(), trecho) {
				return
			}
		}
		t.Fatalf("não veio %q", trecho)
	}
	primeira := ligar()
	defer primeira.Body.Close()
	esperar(primeira, "ana@exemplo.com")
	segunda := ligar()
	esperar(segunda, "ana@exemplo.com")
	esperar(primeira, "event: fechar") // a nova toma o lugar
	select {
	case <-j.Fechada():
		t.Fatal("ainda há uma janela aberta")
	case <-time.After(semJanela + time.Second):
	}
	segunda.Body.Close()
	select {
	case <-j.Fechada():
	case <-time.After(semJanela + 5*time.Second):
		t.Fatal("não percebeu que a janela fechou")
	}
}
