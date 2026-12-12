// Package tunel leva o programa até a nuvem por SSH, sem o Tailscale (ADR 0011). Usa o ssh que já vem
// com o Windows, com uma chave só deste computador, que no servidor não dá acesso a mais nada.
package tunel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// usuarioNoServidor é criado por scripts/acesso-ssh.sh.
	usuarioNoServidor = "conceito-nuvem"
	// nuvemNoServidor é onde o docker-compose deixa a nuvem, só para o próprio servidor.
	nuvemNoServidor = "127.0.0.1:18080"
	// porta é fixa: o navegador guarda a sessão e o aplicativo instalado por endereço.
	porta = 18080
)

// Endereco é a nuvem vista deste computador, com o túnel ligado. É "localhost", e não o número,
// porque é o que o Firebase e o navegador aceitam sem HTTPS.
const Endereco = "http://localhost:18080"

// Destino é o servidor SSH.
type Destino struct {
	Maquina string
	Porta   int
}

var nomeDeMaquina = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,251}[A-Za-z0-9])?$`)

// LerDestino aceita máquina, máquina:porta e o que a pessoa copiar de um comando ssh (usuario@máquina).
// O usuário é ignorado: o túnel tem o dele. O resultado vai para um arquivo de configuração do ssh,
// então nada fora do formato passa.
func LerDestino(bruto string) (Destino, error) {
	s := strings.TrimSpace(bruto)
	s = strings.TrimSpace(strings.TrimPrefix(s, "ssh "))
	s = strings.TrimSuffix(strings.TrimPrefix(s, "ssh://"), "/")
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	d := Destino{Maquina: s, Porta: 22}
	if ip := net.ParseIP(strings.Trim(s, "[]")); ip != nil {
		d.Maquina = ip.String()
		return d, nil
	}
	if m, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Destino{}, fmt.Errorf("porta inválida no endereço do servidor: %q", p)
		}
		d = Destino{m, n}
	}
	if ip := net.ParseIP(d.Maquina); ip != nil {
		d.Maquina = ip.String()
	} else if !nomeDeMaquina.MatchString(d.Maquina) {
		return Destino{}, fmt.Errorf("endereço do servidor inválido: %q. Use o IP ou o nome, como em 203.0.113.10", strings.TrimSpace(bruto))
	}
	d.Maquina = strings.ToLower(d.Maquina)
	return d, nil
}

func (d Destino) String() string {
	if d.Porta == 22 {
		return d.Maquina
	}
	return net.JoinHostPort(d.Maquina, strconv.Itoa(d.Porta))
}

var (
	// ErrNaoAutorizado: o servidor respondeu, mas ainda não conhece a chave deste computador.
	ErrNaoAutorizado = errors.New("o servidor ainda não autorizou este computador")
	// ErrServidorMudou: a identidade do servidor não é a da primeira vez. Pode ser alguém no meio.
	ErrServidorMudou = errors.New("o servidor não é o mesmo da primeira vez")
	// ErrPortaOcupada: outro programa, ou outra cópia deste, usa a nossa porta.
	ErrPortaOcupada = errors.New("outro programa deste computador está usando a porta " + strconv.Itoa(porta))
	// ErrSemServidor: não houve resposta.
	ErrSemServidor = errors.New("não consegui falar com o servidor por SSH")
	// ErrSemSSH: falta o ssh no Windows.
	ErrSemSSH = errors.New("falta o Cliente OpenSSH neste computador. No Windows, abra Configurações, procure por Recursos opcionais e adicione o Cliente OpenSSH")

	errLigando = errors.New("ligando ao servidor")
)

// Os nomes na pasta do túnel. O ssh roda dentro dela e os usa sem caminho: um nome de usuário do
// Windows com espaço ou acento não atrapalha.
const (
	arqChave      = "chave"
	arqPublica    = "chave.pub"
	arqConhecidos = "servidores"
	arqConfig     = "config"
)

// Arquivos é tudo o que o túnel pode deixar na pasta, para a desinstalação.
var Arquivos = []string{arqChave, arqPublica, arqConhecidos, arqConhecidos + ".old", arqConfig}

// Pasta é onde ficam a chave e a identidade do servidor, dentro da pasta de configuração.
func Pasta(dirConfig string) string { return filepath.Join(dirConfig, "ssh") }

const (
	prazoParaLigar  = 40 * time.Second
	prazoDaConexao  = "15"
	esperaMaxima    = 30 * time.Second
	esperaDaRecusa  = 5 * time.Minute // insistir faria o servidor bloquear este endereço
	estavelDepoisDe = time.Minute
)

// Tunel mantém a ligação de pé até Fechar, refazendo-a quando cai.
type Tunel struct {
	dir     string
	destino Destino
	parar   context.CancelFunc
	ctx     context.Context
	fim     chan struct{}

	trava sync.Mutex
	erro  error // nil com o túnel ligado
	mudou chan struct{}
}

// Novo prepara o túnel, sem ligá-lo. dir vem de Pasta.
func Novo(dir string, d Destino) *Tunel {
	ctx, parar := context.WithCancel(context.Background())
	return &Tunel{dir: dir, destino: d, ctx: ctx, parar: parar, fim: make(chan struct{}), erro: errLigando, mudou: make(chan struct{})}
}

// Ligar começa a manter o túnel, sem esperar. aoLigar é chamada a cada vez que ele fica de pé.
func (t *Tunel) Ligar(aoLigar func()) {
	go func() {
		defer close(t.fim)
		espera := time.Second
		for {
			inicio := time.Now()
			err := t.umaVez(aoLigar)
			if t.ctx.Err() != nil {
				return
			}
			t.anotar(err)
			if time.Since(inicio) > estavelDepoisDe {
				espera = time.Second
			}
			pausa := espera
			if errors.Is(err, ErrNaoAutorizado) || errors.Is(err, ErrServidorMudou) {
				pausa = esperaDaRecusa
			}
			select {
			case <-t.ctx.Done():
				return
			case <-time.After(pausa):
			}
			espera = min(espera*2, esperaMaxima)
		}
	}()
}

// Fechar desliga o túnel e espera o ssh terminar. Só depois de Ligar.
func (t *Tunel) Fechar() {
	t.parar()
	<-t.fim
}

// Erro diz por que o túnel não está de pé; nil se está. Nada deve ir a Endereco enquanto houver erro:
// sem o nosso túnel ali, quem atende a porta pode ser qualquer programa.
func (t *Tunel) Erro() error {
	t.trava.Lock()
	defer t.trava.Unlock()
	return t.erro
}

func (t *Tunel) anotar(err error) {
	t.trava.Lock()
	defer t.trava.Unlock()
	t.erro = err
	close(t.mudou)
	t.mudou = make(chan struct{})
}

// Esperar devolve nil quando o túnel ficar de pé, ou o motivo da primeira falha.
func (t *Tunel) Esperar(ctx context.Context) error {
	for {
		t.trava.Lock()
		err, mudou := t.erro, t.mudou
		t.trava.Unlock()
		if !errors.Is(err, errLigando) {
			return err
		}
		select {
		case <-mudou:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// umaVez liga e fica até cair. O erro nunca é nil.
func (t *Tunel) umaVez(aoLigar func()) error {
	ssh, err := achar("ssh")
	if err != nil {
		return err
	}
	if _, err := Chave(t.dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(t.dir, arqConfig), []byte(configuracao(t.destino)), 0o600); err != nil {
		return err
	}
	// Antes do ssh: depois dele, não daria para saber quem está atendendo a porta.
	local := net.JoinHostPort("127.0.0.1", strconv.Itoa(porta))
	l, err := net.Listen("tcp", local)
	if err != nil {
		return ErrPortaOcupada
	}
	l.Close()

	cmd := exec.Command(ssh, "-F", arqConfig, "-N", "-T", "nuvem")
	cmd.Dir = t.dir
	saida := &ultimas{}
	cmd.Stderr = saida
	soltar, err := iniciarPreso(cmd)
	if err != nil {
		return fmt.Errorf("não consegui abrir o ssh: %w", err)
	}
	defer soltar()
	saiu := make(chan struct{})
	go func() { defer close(saiu); _ = cmd.Wait() }()
	defer func() {
		_ = cmd.Process.Kill()
		<-saiu
	}()

	prazo := time.NewTimer(prazoParaLigar)
	defer prazo.Stop()
	ritmo := time.NewTicker(100 * time.Millisecond)
	defer ritmo.Stop()
	// O ssh só passa a atender a porta depois de o servidor aceitar a chave.
	for ligado := false; !ligado; {
		select {
		case <-t.ctx.Done():
			return t.ctx.Err()
		case <-saiu:
			return motivo(saida.String())
		case <-prazo.C:
			return fmt.Errorf("%w: ele não respondeu a tempo", ErrSemServidor)
		case <-ritmo.C:
			if c, err := net.DialTimeout("tcp", local, time.Second); err == nil {
				c.Close()
				ligado = true
			}
		}
	}
	select {
	case <-saiu: // o que atendeu não foi o nosso ssh
		return motivo(saida.String())
	default:
	}
	t.anotar(nil)
	if aoLigar != nil {
		aoLigar()
	}
	select {
	case <-t.ctx.Done():
		return t.ctx.Err()
	case <-saiu:
		return motivo(saida.String())
	}
}

func configuracao(d Destino) string {
	linhas := []string{
		"Host nuvem",
		"HostName " + d.Maquina,
		"Port " + strconv.Itoa(d.Porta),
		"User " + usuarioNoServidor,
		"IdentityFile " + arqChave,
		"IdentitiesOnly yes",
		"IdentityAgent none",
		"PreferredAuthentications publickey",
		// Nunca pergunta nada: não há terminal para responder.
		"BatchMode yes",
		"UserKnownHostsFile " + arqConhecidos,
		"HashKnownHosts no",
		// A primeira vez é conferida no servidor, pela identidade que vai em Comando; depois, se mudar, recusa.
		"StrictHostKeyChecking accept-new",
		"UpdateHostKeys no",
		"LocalForward 127.0.0.1:" + strconv.Itoa(porta) + " " + nuvemNoServidor,
		"ExitOnForwardFailure yes",
		"ConnectTimeout " + prazoDaConexao,
		"ServerAliveInterval 15",
		"ServerAliveCountMax 3",
		"ForwardAgent no",
	}
	return strings.Join(linhas, "\n") + "\n"
}

// motivo traduz o que o ssh escreveu. Ele não tem outro jeito de dizer por que saiu.
func motivo(saida string) error {
	tem := func(partes ...string) bool {
		for _, p := range partes {
			if strings.Contains(saida, p) {
				return true
			}
		}
		return false
	}
	switch {
	case tem("IDENTIFICATION HAS CHANGED", "Host key verification failed"):
		return ErrServidorMudou
	case tem("UNPROTECTED PRIVATE KEY", "bad permissions"):
		return errors.New("o ssh recusou a chave deste computador, porque outras pessoas podem lê-la. Use Trocar conta ou pasta")
	case tem("Permission denied", "Too many authentication failures"):
		return ErrNaoAutorizado
	case tem("cannot listen to port", "Could not request local forwarding", "Address already in use"):
		return ErrPortaOcupada
	case tem("Could not resolve hostname"):
		return fmt.Errorf("%w: o endereço não existe, ou este computador está sem internet", ErrSemServidor)
	case tem("Connection refused"):
		return fmt.Errorf("%w: ele recusou a conexão. Confira o endereço e a porta", ErrSemServidor)
	case tem("timed out", "No route to host", "unreachable"):
		return fmt.Errorf("%w: ele não respondeu", ErrSemServidor)
	}
	ultima := ""
	for _, l := range strings.Split(saida, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			ultima = l
		}
	}
	if ultima == "" {
		ultima = "a ligação caiu"
	}
	return fmt.Errorf("%w: %s", ErrSemServidor, ultima)
}

// Chave devolve a chave pública deste computador, criando o par na primeira vez.
func Chave(dir string) (string, error) {
	privada, publica := filepath.Join(dir, arqChave), filepath.Join(dir, arqPublica)
	if b, err := os.ReadFile(publica); err == nil {
		if campos := strings.Fields(string(b)); len(campos) >= 2 && existe(privada) {
			return campos[0] + " " + campos[1], nil
		}
	}
	gerar, err := achar("ssh-keygen")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, f := range []string{privada, publica} { // um par pela metade
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	cmd := exec.Command(gerar, "-q", "-t", "ed25519", "-N", "", "-C", "conceito-cloud", "-f", arqChave)
	cmd.Dir = dir
	esconder(cmd)
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("não consegui criar a chave deste computador: %w: %s", err, bytes.TrimSpace(b))
	}
	if err := soDoDono(privada); err != nil {
		return "", err
	}
	b, err := os.ReadFile(publica)
	campos := strings.Fields(string(b))
	if err != nil || len(campos) < 2 {
		return "", fmt.Errorf("não consegui ler a chave deste computador: %w", err)
	}
	return campos[0] + " " + campos[1], nil
}

func existe(caminho string) bool {
	i, err := os.Stat(caminho)
	return err == nil && i.Mode().IsRegular()
}

// Comando é o que se roda no servidor para autorizar este computador. Leva a identidade do servidor
// que respondeu aqui: se não for a do servidor em que o comando rodar, há alguém no meio, e ele recusa.
func Comando(dir string, d Destino, computador string) (string, error) {
	chave, err := Chave(dir)
	if err != nil {
		return "", err
	}
	c := fmt.Sprintf(`sudo bash scripts/acesso-ssh.sh autorizar %s "%s"`, nomeNoServidor(computador), chave)
	if id := identidade(dir, d); id != "" {
		c += " " + id
	}
	return c, nil
}

// nomeNoServidor só usa o que o script aceita.
func nomeNoServidor(computador string) string {
	n := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(computador, "-")
	n = strings.Trim(n, "._-")
	if len(n) > 60 {
		n = strings.TrimRight(n[:60], "._-")
	}
	if n == "" {
		return "computador"
	}
	return n
}

// identidade é a marca da chave do servidor, como o ssh-keygen mostra. Vazia se ainda não houve contato.
func identidade(dir string, d Destino) string {
	f, err := os.Open(filepath.Join(dir, arqConhecidos))
	if err != nil {
		return ""
	}
	defer f.Close()
	nome := d.Maquina
	if d.Porta != 22 {
		nome = fmt.Sprintf("[%s]:%d", d.Maquina, d.Porta)
	}
	for l := bufio.NewScanner(f); l.Scan(); {
		campos := strings.Fields(l.Text())
		if len(campos) < 3 || campos[0] != nome {
			continue
		}
		if chave, err := base64.StdEncoding.DecodeString(campos[2]); err == nil {
			soma := sha256.Sum256(chave)
			return "SHA256:" + base64.RawStdEncoding.EncodeToString(soma[:])
		}
	}
	return ""
}

// ultimas guarda só o fim do que o ssh escreve: ele pode ficar semanas aberto.
type ultimas struct {
	trava sync.Mutex
	b     []byte
}

func (u *ultimas) Write(p []byte) (int, error) {
	u.trava.Lock()
	defer u.trava.Unlock()
	u.b = append(u.b, p...)
	if len(u.b) > 8<<10 {
		u.b = append([]byte(nil), u.b[len(u.b)-4<<10:]...)
	}
	return len(p), nil
}

func (u *ultimas) String() string {
	u.trava.Lock()
	defer u.trava.Unlock()
	return string(u.b)
}
