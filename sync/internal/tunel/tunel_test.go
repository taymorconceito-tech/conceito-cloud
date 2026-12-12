package tunel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/servidorteste"
)

func TestLerDestino(t *testing.T) {
	for bruto, quer := range map[string]string{
		"203.0.113.10":                   "203.0.113.10",
		" ssh ubuntu@Nuvem.Exemplo.com ": "nuvem.exemplo.com",
		"ssh://nuvem.exemplo.com:2222/":  "nuvem.exemplo.com:2222",
		"root@203.0.113.10:22":           "203.0.113.10",
		"servidor":                       "servidor",
		"2001:db8::1":                    "2001:db8::1",
		"[2001:db8::1]:2222":             "[2001:db8::1]:2222",
	} {
		d, err := LerDestino(bruto)
		if err != nil || d.String() != quer {
			t.Errorf("%q: %q, %v", bruto, d, err)
		}
		if de, err := LerDestino(d.String()); err != nil || de != d {
			t.Errorf("%q não volta igual: %+v, %v", d, de, err)
		}
	}
	for _, ruim := range []string{"", "  ", "a b", "x\nProxyCommand calc", "-oProxyCommand=x", "servidor:0", "servidor:99999", "servidor:x", "a/b", "%h", "\"x\"", "nuvem.exemplo.com -p 22"} {
		if d, err := LerDestino(ruim); err == nil {
			t.Errorf("aceitou %q como %+v", ruim, d)
		}
	}
}

func TestNomeNoServidor(t *testing.T) {
	aceito := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`) // igual ao de scripts/acesso-ssh.sh
	for _, n := range []string{"LAPTOP-JUI55G15", "PC da Ana", "", "Não é", "--x", "$(rm -rf)", strings.Repeat("a", 59) + "-" + strings.Repeat("b", 20)} {
		if s := nomeNoServidor(n); !aceito.MatchString(s) {
			t.Errorf("%q virou %q", n, s)
		}
	}
}

func TestMotivo(t *testing.T) {
	for saida, quer := range map[string]error{
		"Warning: Permanently added 'x' (ED25519)\r\nconceito-nuvem@x: Permission denied (publickey).\r\n": ErrNaoAutorizado,
		"@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @\nHost key verification failed.":              ErrServidorMudou,
		"bind [127.0.0.1]:18080: Address already in use\nCould not request local forwarding.":              ErrPortaOcupada,
		"ssh: Could not resolve hostname x: Name or service not known":                                     ErrSemServidor,
		"ssh: connect to host x port 22: Connection timed out":                                             ErrSemServidor,
		"": ErrSemServidor,
	} {
		if err := motivo(saida); !errors.Is(err, quer) {
			t.Errorf("%q: %v", saida, err)
		}
	}
}

// Com o ssh do sistema e um servidor SSH de verdade. No Linux, sobe um em Docker com o nosso script;
// no Windows do GitHub, o fluxo prepara o servidor e diz onde ele está.
func TestTunel(t *testing.T) {
	if testing.Short() && os.Getenv("CONCEITO_SSH_DESTINO") == "" {
		t.Skip("precisa de um servidor SSH")
	}
	dir := Pasta(filepath.Join(t.TempDir(), "José da Silva"))
	d, autorizar, revogar := servidorSSH(t)

	// Sem autorização.
	a := Novo(dir, d)
	a.Ligar(nil)
	err := a.Esperar(prazo(t))
	a.Fechar()
	if !errors.Is(err, ErrNaoAutorizado) {
		t.Fatalf("antes de autorizar: %v", err)
	}
	comando, err := Comando(dir, d, "PC do José")
	if err != nil || !strings.Contains(comando, " SHA256:") {
		t.Fatalf("comando: %q, %v", comando, err)
	}
	autorizar(comando)

	// A porta de outro programa não passa pela nossa.
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", porta))
	if err != nil {
		t.Fatal(err)
	}
	b := Novo(dir, d)
	b.Ligar(nil)
	err = b.Esperar(prazo(t))
	b.Fechar()
	l.Close()
	if !errors.Is(err, ErrPortaOcupada) {
		t.Fatalf("porta ocupada: %v", err)
	}

	ligou := make(chan struct{}, 10)
	c := Novo(dir, d)
	c.Ligar(func() { ligou <- struct{}{} })
	defer c.Fechar()
	if err := c.Esperar(prazo(t)); err != nil || c.Erro() != nil {
		t.Fatalf("autorizado: %v", err)
	}
	<-ligou
	if s := ler(t); !strings.Contains(s, "NUVEM") {
		t.Fatalf("pelo túnel veio %q", s)
	}

	if revogar == nil {
		return
	}
	// Cai, e diz por quê.
	revogar()
	for limite := time.Now().Add(20 * time.Second); !errors.Is(c.Erro(), ErrNaoAutorizado); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatalf("depois de revogar: %v", c.Erro())
		}
	}

	// Outro servidor no mesmo endereço não é aceito calado.
	outra := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIALEP4zT7YxQ1CPS8FDvR7mQgI1tGusLlO7H9ojcw5ZU"
	if err := os.WriteFile(filepath.Join(dir, arqConhecidos), []byte(fmt.Sprintf("[%s]:%d %s\n", d.Maquina, d.Porta, outra)), 0o600); err != nil {
		t.Fatal(err)
	}
	e := Novo(dir, d)
	e.Ligar(nil)
	err = e.Esperar(prazo(t))
	e.Fechar()
	if !errors.Is(err, ErrServidorMudou) {
		t.Fatalf("servidor trocado: %v", err)
	}
}

func prazo(t *testing.T) context.Context {
	ctx, cancelar := context.WithTimeout(t.Context(), 45*time.Second)
	t.Cleanup(cancelar)
	return ctx
}

func ler(t *testing.T) string {
	r, err := http.Get(Endereco + "/health/")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

func servidorSSH(t *testing.T) (d Destino, autorizar func(comando string), revogar func()) {
	if s := os.Getenv("CONCEITO_SSH_DESTINO"); s != "" {
		d, err := LerDestino(s)
		if err != nil {
			t.Fatal(err)
		}
		l, err := net.Listen("tcp", nuvemNoServidor)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "NUVEM") }))
		}()
		return d, func(comando string) {
			chave := strings.Split(comando, `"`)[1]
			if err := os.WriteFile(os.Getenv("CONCEITO_SSH_CHAVES"), []byte(chave+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, nil
	}
	s := servidorteste.IniciarSSH(t, "")
	d, err := LerDestino(s.Destino)
	if err != nil {
		t.Fatal(err)
	}
	return d, func(comando string) { s.Rodar(comando) },
		func() { s.Rodar("bash /scripts/acesso-ssh.sh revogar PC-do-Jos") }
}
