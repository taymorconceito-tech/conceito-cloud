// Package config guarda o que o programa precisa lembrar entre execuções. A senha nunca fica aqui:
// ela vai para o cofre do sistema (pacote cofre).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNaoConfigurado indica que ainda não houve um `conceito-sync entrar`.
var ErrNaoConfigurado = errors.New("ainda não configurado: rode conceito-sync entrar")

type Config struct {
	// Servidor é a origem da nuvem, sem barra no fim (https://nome.tailnet.ts.net).
	Servidor string `json:"servidor"`
	Usuario  string `json:"usuario"`
	// Pasta é o caminho absoluto da pasta sincronizada.
	Pasta string `json:"pasta"`
	// SSH é o servidor do túnel, quando a nuvem é acessada por ele. Servidor é então a nossa ponta.
	SSH string `json:"ssh,omitempty"`
}

// Nuvem identifica a nuvem. Pelo túnel o Servidor é sempre o mesmo, e duas nuvens pareceriam uma só.
func (c Config) Nuvem() string {
	if c.SSH != "" {
		return "ssh://" + c.SSH
	}
	return c.Servidor
}

// Diretorio é onde ficam a configuração e o estado local (no Windows, %LocalAppData%\ConceitoCloud). Não
// em %AppData%: com perfil móvel ele vai de um computador a outro, e cada um precisa do seu estado.
// CONCEITO_SYNC_DIR permite outro lugar, para testes e para manter duas contas separadas.
func Diretorio() (string, error) {
	if d := os.Getenv("CONCEITO_SYNC_DIR"); d != "" {
		return filepath.Abs(d)
	}
	lugar := os.UserConfigDir
	if runtime.GOOS == "windows" {
		lugar = os.UserCacheDir
	}
	base, err := lugar()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ConceitoCloud"), nil
}

// PastaPadrao é sugerida no primeiro uso.
func PastaPadrao() (string, error) {
	casa, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(casa, "Conceito Cloud"), nil
}

// NormalizarServidor aceita o endereço como a pessoa digita e devolve só a origem. Exige HTTPS,
// porque a senha vai em toda requisição; a exceção é a própria máquina.
func NormalizarServidor(bruto string) (string, error) {
	s := strings.TrimSpace(bruto)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("endereço inválido: %q", bruto)
	}
	if u.User != nil {
		return "", errors.New("não coloque usuário nem senha no endereço")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		ip := net.ParseIP(u.Hostname())
		if u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("o endereço precisa começar com https://")
		}
	default:
		return "", errors.New("o endereço precisa começar com https://")
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), nil
}

// PrepararPasta devolve o caminho absoluto, criando a pasta se preciso.
func PrepararPasta(bruto string) (string, error) {
	if strings.TrimSpace(bruto) == "" {
		return "", errors.New("informe a pasta")
	}
	p, err := filepath.Abs(strings.TrimSpace(bruto))
	if err != nil {
		return "", err
	}
	if filepath.Dir(p) == p {
		return "", errors.New("escolha uma pasta, não o disco inteiro")
	}
	if casa, err := os.UserHomeDir(); err == nil && filepath.Clean(casa) == p {
		return "", errors.New("escolha uma pasta só para a nuvem, não a sua pasta de usuário")
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", fmt.Errorf("não consegui criar a pasta: %w", err)
	}
	return p, nil
}

func Ler(dir string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return c, ErrNaoConfigurado
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("config.json ilegível: %w", err)
	}
	if c.Servidor == "" || c.Usuario == "" || c.Pasta == "" {
		return c, ErrNaoConfigurado
	}
	return c, nil
}

// Gravar troca o arquivo de uma vez: uma queda de energia não deixa metade.
func (c Config) Gravar(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "config.json"))
}

// Apagar esquece a configuração. Os arquivos da pasta sincronizada ficam.
func Apagar(dir string) error {
	err := os.Remove(filepath.Join(dir, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
