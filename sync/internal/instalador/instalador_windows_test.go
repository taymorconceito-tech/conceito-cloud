package instalador

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Instala e desinstala de verdade. Só na máquina descartável dos testes: numa pessoa, desfaria a
// instalação dela.
func TestInstalarEDesinstalar(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("só na máquina de testes")
	}
	t.Setenv("LOCALAPPDATA", filepath.Join(t.TempDir(), "José & Cia"))
	dir, err := Diretorio()
	if err != nil {
		t.Fatal(err)
	}
	atalho, err := caminhoDoAtalho()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1", "2"} {
		if err := Instalar(v); err != nil {
			t.Fatal(err)
		}
		if VersaoInstalada() != v {
			t.Fatalf("versão %q, queria %q", VersaoInstalada(), v)
		}
	}
	programa := filepath.Join(dir, nomeDoPrograma)
	c := exec.Command("powershell", "-NoProfile", "-Command",
		"[Console]::OutputEncoding = [Text.Encoding]::UTF8; (New-Object -ComObject WScript.Shell).CreateShortcut($env:ATALHO).TargetPath")
	c.Env = append(os.Environ(), "ATALHO="+atalho)
	b, err := c.CombinedOutput()
	if alvo := strings.TrimSpace(string(b)); err != nil || !mesmoArquivo(alvo, programa) {
		t.Fatalf("o atalho aponta para %q, queria %q (%v)", alvo, programa, err)
	}
	if err := Desinstalar(dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{programa, atalho, dir} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("ficou %s (%v)", p, err)
		}
	}
	if VersaoInstalada() != "" {
		t.Error("ficou a entrada em Aplicativos instalados")
	}
}
