package tailnet

import (
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tailscale.com/net/netns"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

type celular struct {
	login    func(string)
	desistiu atomic.Bool
}

func (c *celular) AbrirLogin(url string) { c.login(url) }
func (c *celular) Desistiu() bool        { return c.desistiu.Load() }
func (c *celular) Interfaces() string {
	var b strings.Builder
	todas, _ := net.Interfaces()
	for _, i := range todas {
		tem := func(f net.Flags) bool { return i.Flags&f != 0 }
		fmt.Fprintf(&b, "%s %d %d %t %t %t %t %t|", i.Name, i.Index, i.MTU, tem(net.FlagUp), tem(net.FlagBroadcast), tem(net.FlagLoopback), tem(net.FlagPointToPoint), tem(net.FlagMulticast))
		ips, _ := i.Addrs()
		for _, ip := range ips {
			b.WriteString(ip.String() + " ")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func desligar() {
	mu.Lock()
	defer mu.Unlock()
	if fecho != nil {
		fecho.Stop()
		fecho = nil
	}
	if no != nil {
		no.Close()
		no = nil
	}
}

func conferir(t *testing.T, p *Porta) {
	t.Helper()
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.Numero()))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	enviado := strings.Repeat("conceito", 128<<10) // 1 MB, ida e volta
	go io.WriteString(c, enviado)
	volta := make([]byte, len(enviado))
	if _, err := io.ReadFull(c, volta); err != nil || string(volta) != enviado {
		t.Fatalf("o que voltou é diferente: %v", err)
	}
}

func TestDoLoginAoServidor(t *testing.T) {
	netns.SetEnabled(false)
	t.Cleanup(func() { netns.SetEnabled(true) })
	ct := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, t.Logf, "127.0.0.1"), MagicDNSDomain: "teste.ts.net", Logf: t.Logf}
	ct.HTTPTestServer = httptest.NewUnstartedServer(ct)
	ct.HTTPTestServer.Start()
	t.Cleanup(ct.HTTPTestServer.Close)
	controle = ct.HTTPTestServer.URL
	t.Cleanup(desligar)

	// O servidor de casa, que devolve o que recebe.
	casa := &tsnet.Server{Dir: t.TempDir(), Hostname: "casa", ControlURL: controle, Ephemeral: true}
	t.Cleanup(func() { casa.Close() })
	st, err := casa.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := casa.Listen("tcp", ":22")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()

	ct.RequireAuth = true
	dir := t.TempDir()
	destino := st.TailscaleIPs[0].String() + ":22"
	logins := 0
	c := &celular{login: func(url string) {
		logins++
		if !ct.CompleteAuth(url) {
			t.Errorf("login recusado: %s", url)
		}
	}}

	if _, err := Abrir(dir, "celular", destino, false, c); err == nil || err.Error() != PrecisaEntrar {
		t.Fatalf("sem login e sem ninguém olhando: %v", err)
	}
	desistente := &celular{login: func(string) {}}
	desistente.desistiu.Store(true)
	if _, err := Abrir(dir, "celular", destino, true, desistente); err == nil || err.Error() != Cancelado {
		t.Fatalf("desistência: %v", err)
	}

	p, err := Abrir(dir, "celular", destino, true, c)
	if err != nil {
		t.Fatal(err)
	}
	conferir(t, p)
	if _, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p.Numero()), time.Second); err == nil {
		t.Error("a porta aceitou uma segunda conexão")
	}
	if logins != 1 {
		t.Errorf("abriu o login %d vezes", logins)
	}
	p.Fechar()
	p.Fechar()
	if usos != 0 {
		t.Errorf("sobraram %d usos", usos)
	}

	// Depois de o app reiniciar, entra sozinho e também pelo nome.
	desligar()
	for _, d := range []string{destino, "casa:22"} {
		if p, err = Abrir(dir, "celular", d, false, c); err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		MudouRede("eth0")
		conferir(t, p)
		p.Fechar()
	}

	if _, err := Abrir(dir, "celular", "100.64.99.99:22", false, c); err == nil || !strings.Contains(err.Error(), "não chegou a") {
		t.Errorf("máquina que não existe: %v", err)
	}

	// Parado, desliga sozinho.
	folga = 10 * time.Millisecond
	p, err = Abrir(dir, "celular", destino, false, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Fechar()
	for range 100 {
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		desligou := no == nil
		mu.Unlock()
		if desligou {
			return
		}
	}
	t.Error("o Tailscale continuou ligado sem uso")
}

func TestInterfaces(t *testing.T) {
	l, err := lerInterfaces("wlan0 20 1500 true true false false true|192.0.2.7/24 fe80::1/64\nrmnet0 3 1400 false false false true false|\n")
	if err != nil || len(l) != 2 {
		t.Fatal(l, err)
	}
	ips, _ := l[0].Addrs()
	if l[0].Name != "wlan0" || !l[0].IsUp() || l[0].IsLoopback() || len(ips) != 2 || ips[0].String() != "192.0.2.7/24" {
		t.Errorf("%+v %v", l[0].Interface, ips)
	}
	if l[1].IsUp() || l[1].Flags&net.FlagPointToPoint == 0 {
		t.Errorf("%+v", l[1].Interface)
	}
	if _, err := lerInterfaces("wlan0 x"); err == nil {
		t.Error("aceitou uma linha inválida")
	}
}
