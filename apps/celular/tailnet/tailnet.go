// Package tailnet põe o app na rede do Tailscale sem outro app e sem VPN: só o que passa por uma Porta
// vai pela rede dele (ADR 0013). Vira tailnet.aar com o gomobile.
package tailnet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/logtail"
	"tailscale.com/net/netmon"
	"tailscale.com/tsnet"
)

// Mensagens que o Kotlin reconhece.
const (
	PrecisaEntrar = "precisa_entrar"
	Cancelado     = "cancelado"
)

// Celular é o que só o Android sabe ou faz.
type Celular interface {
	// Interfaces de rede, no formato de lerInterfaces: o Android não deixa o Go consultá-las.
	Interfaces() string
	// AbrirLogin leva a pessoa à página do Tailscale que autoriza este celular.
	AbrirLogin(url string)
	Desistiu() bool
}

const (
	esperaRede  = 45 * time.Second
	esperaLogin = 10 * time.Minute
)

var (
	controle   string        // outro servidor de controle, nos testes
	folga      = time.Minute // telas e envios abrem várias ligações seguidas
	prepararUm sync.Once

	mu    sync.Mutex
	no    *tsnet.Server
	usos  int
	fecho *time.Timer
)

func preparar(dir string, c Celular) {
	prepararUm.Do(func() {
		os.Setenv("HOME", dir)
		// Sem isto, os registros deste celular iriam para o Tailscale.
		envknob.SetNoLogsNoSupport()
		logtail.Disable()
		netmon.RegisterInterfaceGetter(func() ([]netmon.Interface, error) { return lerInterfaces(c.Interfaces()) })
	})
}

func pegar(dir, nome string, c Celular) (*tsnet.Server, error) {
	mu.Lock()
	defer mu.Unlock()
	preparar(dir, c)
	if fecho != nil {
		fecho.Stop()
		fecho = nil
	}
	if no == nil {
		s := &tsnet.Server{Dir: dir, Hostname: nome, ControlURL: controle, UserLogf: func(string, ...any) {}}
		if err := s.Start(); err != nil {
			s.Close()
			return nil, fmt.Errorf("o Tailscale não iniciou: %w", err)
		}
		no = s
	}
	usos++
	return no, nil
}

func soltar() {
	mu.Lock()
	defer mu.Unlock()
	if usos--; usos > 0 {
		return
	}
	fecho = time.AfterFunc(folga, func() {
		mu.Lock()
		defer mu.Unlock()
		if usos == 0 && no != nil {
			no.Close()
			no = nil
		}
	})
}

// Porta é um endereço neste celular que leva a uma máquina da rede do Tailscale. Aceita uma conexão só.
type Porta struct {
	escuta net.Listener
	la     net.Conn
	fechar sync.Once
}

// Numero da porta em 127.0.0.1.
func (p *Porta) Numero() int { return p.escuta.Addr().(*net.TCPAddr).Port }

func (p *Porta) Fechar() {
	p.fechar.Do(func() {
		p.escuta.Close()
		p.la.Close()
		soltar()
	})
}

// Abrir liga o Tailscale, se preciso, e chega a destino (maquina:porta). Com interativo, pode pedir o
// login e espera a pessoa; sem, devolve PrecisaEntrar.
func Abrir(dir, nome, destino string, interativo bool, c Celular) (*Porta, error) {
	s, err := pegar(dir, nome, c)
	if err != nil {
		return nil, err
	}
	p, err := chegar(s, destino, interativo, c)
	if err != nil {
		soltar()
		return nil, err
	}
	go p.levar()
	return p, nil
}

func chegar(s *tsnet.Server, destino string, interativo bool, c Celular) (*Porta, error) {
	if err := entrar(s, interativo, c); err != nil {
		return nil, err
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()
	la, err := s.Dial(ctx, "tcp", destino)
	if err != nil {
		return nil, fmt.Errorf("o Tailscale está ligado, mas não chegou a %s: %w", destino, err)
	}
	escuta, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		la.Close()
		return nil, err
	}
	return &Porta{escuta: escuta, la: la}, nil
}

func entrar(s *tsnet.Server, interativo bool, c Celular) error {
	lc, err := s.LocalClient()
	if err != nil {
		return err
	}
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	fim := time.Now().Add(esperaRede)
	aberta := ""
	for {
		st, err := lc.StatusWithoutPeers(ctx)
		if err != nil {
			return err
		}
		switch {
		case st.BackendState == ipn.Running.String():
			// O app só sai: ninguém da rede do Tailscale abre conexão com este celular.
			_, err := lc.EditPrefs(ctx, &ipn.MaskedPrefs{Prefs: ipn.Prefs{ShieldsUp: true}, ShieldsUpSet: true})
			return err
		case st.BackendState == ipn.NeedsMachineAuth.String():
			return errors.New("falta aprovar este celular na página do Tailscale. Aprove e tente de novo")
		// Antes de falar com o Tailscale o estado também é NeedsLogin; com o endereço, é preciso mesmo.
		case st.AuthURL != "" && !interativo:
			return errors.New(PrecisaEntrar)
		case st.AuthURL != "" && st.AuthURL != aberta:
			if aberta == "" {
				fim = time.Now().Add(esperaLogin)
			}
			aberta = st.AuthURL
			c.AbrirLogin(aberta)
		}
		if c.Desistiu() {
			return errors.New(Cancelado)
		}
		if time.Now().After(fim) {
			if aberta != "" {
				return errors.New("o login no Tailscale não terminou. Tente de novo")
			}
			return errors.New("não consegui falar com o Tailscale. Confira a internet")
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func (p *Porta) levar() {
	p.escuta.(*net.TCPListener).SetDeadline(time.Now().Add(30 * time.Second))
	aqui, err := p.escuta.Accept()
	p.escuta.Close()
	if err != nil {
		p.la.Close()
		return
	}
	go func() {
		io.Copy(p.la, aqui)
		p.la.Close()
		aqui.Close()
	}()
	io.Copy(aqui, p.la)
	p.la.Close()
	aqui.Close()
}

// MudouRede avisa que o celular trocou de rede (Wi-Fi, dados móveis). Vazio: ficou sem rede.
func MudouRede(nomeDaInterface string) {
	guardarInterface(nomeDaInterface)
	mu.Lock()
	defer mu.Unlock()
	if no != nil {
		no.Sys().NetMon.Get().InjectEvent()
	}
}
