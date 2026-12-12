// Package servidorteste dá aos testes uma nuvem de verdade: a nossa api, com banco e pasta
// descartáveis. Precisa do Node, da api compilada e do banco de testes; `npm run test:sync`
// prepara tudo. Com `go test -short`, estes testes são pulados.
package servidorteste

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

type Servidor struct {
	URL string `json:"url"`
	// Dados é a DATA_DIR do servidor.
	Dados string `json:"dados"`
	// Banco é o nome do banco dele, no PostgreSQL de testes.
	Banco  string `json:"banco"`
	Contas []struct {
		Usuario string `json:"usuario"`
		Senha   string `json:"senha"`
		// Cookie é a sessão desta conta no navegador.
		Cookie string `json:"cookie"`
	} `json:"contas"`
}

func Iniciar(t testing.TB) Servidor {
	t.Helper()
	if testing.Short() {
		t.Skip("precisa do servidor de teste")
	}
	_, aqui, _, _ := runtime.Caller(0)
	cmd := exec.Command("node", filepath.Join(filepath.Dir(aqui), "servidor.mjs"))
	cmd.Stderr = os.Stderr
	entrada, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	saida, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		entrada.Close()
		_ = cmd.Wait()
	})
	linha, err := bufio.NewReader(saida).ReadBytes('\n')
	if err != nil {
		t.Fatalf("o servidor de teste não subiu: %v", err)
	}
	var s Servidor
	if err := json.Unmarshal(linha, &s); err != nil {
		t.Fatal(err)
	}
	return s
}
