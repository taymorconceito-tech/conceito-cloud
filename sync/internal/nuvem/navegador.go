package nuvem

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// prazoDoNavegador é o tempo para a pessoa escolher a conta.
const prazoDoNavegador = 5 * time.Minute

// EntrarPeloNavegador abre a nuvem no navegador, onde a pessoa entra com o Google e escolhe a conta,
// e devolve o e-mail e uma senha de app nova. A volta chega numa porta só deste computador, e o
// código que vem nela não serve a ninguém mais: só quem tem o verificador o troca pela senha.
func EntrarPeloNavegador(ctx context.Context, servidor, computador string, abrir func(string) error) (usuario, senha string, err error) {
	c := Novo(servidor, "", "")
	// Antes de abrir o navegador: com o endereço errado, o erro aparece aqui, e não numa página estranha.
	var e *Erro
	if err := c.json(ctx, "GET", "/auth/session", nil, nil); err == nil {
		return "", "", errors.New("este endereço não parece ser o da nuvem. Confira")
	} else if !errors.As(err, &e) || e.Codigo != "nao_autenticado" {
		return "", "", err
	}

	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	estado, verificador := rand.Text(), rand.Text()+rand.Text()
	type volta struct {
		codigo    string
		cancelado bool
	}
	chegou := make(chan volta, 1)
	maquina := ouvinte.Addr().String()
	s := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v := volta{q.Get("codigo"), q.Get("cancelado") != ""}
		if r.Method != "GET" || r.Host != maquina || r.URL.Path != "/volta" || q.Get("estado") != estado || v.codigo == "" && !v.cancelado {
			http.NotFound(w, r)
			return
		}
		select {
		case chegou <- v:
		default: // a página foi recarregada
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(paginaDaVolta))
	})}
	go func() { _ = s.Serve(ouvinte) }()
	defer func() {
		// Deixa a resposta chegar ao navegador.
		ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelar()
		_ = s.Shutdown(ctx)
		_ = s.Close()
	}()

	desafio := sha256.Sum256([]byte(verificador))
	q := url.Values{
		"porta":   {strconv.Itoa(ouvinte.Addr().(*net.TCPAddr).Port)},
		"estado":  {estado},
		"desafio": {base64.RawURLEncoding.EncodeToString(desafio[:])},
		"nome":    {computador},
	}
	if err := abrir(servidor + "/conectar-computador?" + q.Encode()); err != nil {
		return "", "", fmt.Errorf("não consegui abrir o navegador: %w", err)
	}
	var v volta
	select {
	case <-ctx.Done():
		return "", "", ctx.Err()
	case <-time.After(prazoDoNavegador):
		return "", "", errors.New("o login no navegador não terminou. Tente de novo")
	case v = <-chegou:
	}
	if v.cancelado {
		return "", "", context.Canceled
	}
	var criada struct {
		Usuario string `json:"usuario"`
		Senha   string `json:"senha"`
	}
	corpo := map[string]string{"codigo": v.codigo, "verificador": verificador}
	if err := c.json(ctx, "POST", "/auth/computador/trocar", corpo, &criada); err != nil {
		return "", "", err
	}
	if criada.Usuario == "" || criada.Senha == "" {
		return "", "", fmt.Errorf("%w: resposta inesperada", ErrSemConexao)
	}
	return criada.Usuario, criada.Senha, nil
}

const paginaDaVolta = `<!doctype html>
<html lang="pt-BR">
<meta name="viewport" content="width=device-width">
<title>Conceito Cloud</title>
<style>
:root { color-scheme: light dark }
body { max-width: 24rem; margin: 20vh auto; padding: 0 1.5rem; font: 16px/1.5 system-ui, sans-serif }
h1 { font-size: 1.5rem }
</style>
<h1>Volte ao programa</h1>
<p>A janela da Conceito Cloud continua daqui. Você já pode fechar esta aba.</p>
</html>
`
