package servidorteste

import (
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// SSH é um servidor SSH de verdade, num contêiner, com o scripts/acesso-ssh.sh.
type SSH struct {
	// Destino é máquina:porta.
	Destino string
	id      string
	t       testing.TB
}

// IniciarSSH deixa atrás do túnel o alvo, uma porta deste computador, ou uma página que diz NUVEM. O
// túnel usa sempre a mesma porta local, então só um teste por vez passa daqui.
func IniciarSSH(t testing.TB, alvo string) SSH {
	t.Helper()
	if testing.Short() {
		t.Skip("precisa do Docker")
	}
	for limite := time.Now().Add(3 * time.Minute); ; time.Sleep(200 * time.Millisecond) {
		if l, err := net.Listen("tcp", "127.0.0.1:18079"); err == nil {
			t.Cleanup(func() { l.Close() })
			break
		}
		if time.Now().After(limite) {
			t.Fatal("outro teste do túnel não terminou")
		}
	}
	s := SSH{t: t}
	_, aqui, _, _ := runtime.Caller(0)
	raiz := filepath.Join(filepath.Dir(aqui), "../../..")
	s.docker("build", "-q", "-t", "conceito-ssh-teste", "-f", raiz+"/deploy/ssh/Dockerfile.teste", raiz+"/deploy/ssh")
	args := []string{"run", "-d", "--rm", "--init", "-p", "127.0.0.1::22", "-v", raiz + "/scripts:/scripts:ro"}
	if alvo != "" {
		args = append(args, "--add-host", "computador:host-gateway", "-e", "ALVO=computador:"+alvo)
	}
	s.id = s.docker(append(args, "conceito-ssh-teste")...)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", s.id).Run() })
	s.Destino = s.docker("port", s.id, "22")
	for range 100 {
		if respondeSSH(s.Destino) {
			return s
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("o servidor SSH de teste não subiu")
	return s
}

// respondeSSH espera a saudação: o Docker aceita a conexão antes de o sshd existir.
func respondeSSH(destino string) bool {
	c, err := net.DialTimeout("tcp", destino, time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	b := make([]byte, 4)
	_, err = io.ReadFull(c, b)
	return err == nil && string(b) == "SSH-"
}

// Rodar executa o comando como a pessoa o rodaria no servidor.
func (s SSH) Rodar(comando string) string {
	s.t.Helper()
	b := s.docker("exec", s.id, "bash", "-c", strings.ReplaceAll(comando, "sudo ", ""))
	time.Sleep(time.Second) // o sshd recarrega as regras
	return b
}

func (s SSH) docker(args ...string) string {
	s.t.Helper()
	b, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		s.t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, b)
	}
	return strings.TrimSpace(string(b))
}
