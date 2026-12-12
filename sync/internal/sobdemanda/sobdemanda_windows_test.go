package sobdemanda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func somar(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// hashDeFora lê o arquivo por outro programa, como faria o Word.
func hashDeFora(t *testing.T, caminho string) (string, error) {
	t.Helper()
	ctx, cancelar := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancelar()
	c := exec.CommandContext(ctx, "certutil", "-hashfile", caminho, "SHA256")
	b, err := c.CombinedOutput()
	if err != nil {
		return string(b), err
	}
	return strings.TrimSpace(strings.Split(string(b), "\n")[1]), nil
}

// hashDaqui lê com o arquivo já aberto para gravação por Liberar.
func hashDaqui(caminho string) func() (string, error) {
	return func() (string, error) {
		c, _ := windows.UTF16PtrFromString(caminho)
		h, err := windows.CreateFile(c, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
			windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			return "", err
		}
		f := os.NewFile(uintptr(h), caminho)
		defer f.Close()
		b, err := io.ReadAll(f)
		return somar(b), err
	}
}

func fora(t *testing.T, caminho string) bool {
	t.Helper()
	i, err := os.Lstat(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if !i.Mode().IsRegular() {
		t.Errorf("o Go vê o marcador como %v", i.Mode())
	}
	return i.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS != 0
}

func TestSobDemanda(t *testing.T) {
	depurar = t.Logf
	t.Cleanup(func() { depurar = func(string, ...any) {} })
	raiz := filepath.Join(t.TempDir(), "Nuvem é")
	if err := os.MkdirAll(filepath.Join(raiz, "Empresa"), 0o755); err != nil {
		t.Fatal(err)
	}
	conteudos := map[string][]byte{"pequeno": []byte("oi"), "grande": bytes.Repeat([]byte("0123456789abcde\n"), 200_001), "ruim": []byte("certo")}
	pedidos := 0
	p, err := Abrir(raiz, "ana@exemplo.com", func(_ context.Context, id, etag string, de int64) (io.ReadCloser, error) {
		pedidos++
		c, ok := conteudos[id]
		if !ok {
			return nil, errors.New("sem conexão")
		}
		if id == "ruim" {
			c = []byte("erado")
		}
		return io.NopCloser(bytes.NewReader(c[de:])), nil
	}, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Desfazer(raiz) })
	if !Registrada(raiz) {
		t.Error("devia estar registrada")
	}
	quando := time.Date(2025, 3, 4, 5, 6, 7, 1234500, time.UTC)
	criar := func(nome, id string, c []byte) string {
		t.Helper()
		// Nasce com nome temporário na raiz e é movido, como faz a execução.
		tmp, caminho := filepath.Join(raiz, ".conceito-sync-"+id+".tmp"), filepath.Join(raiz, "Empresa", nome)
		if err := p.Criar(tmp, Arquivo{ID: id, Etag: somar(c), Tamanho: int64(len(c)), Mtime: quando}); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, caminho); err != nil {
			t.Fatal(err)
		}
		return caminho
	}
	for _, id := range []string{"pequeno", "grande"} {
		c := conteudos[id]
		caminho := criar(id+" ação.bin", id, c)
		i, err := os.Lstat(caminho)
		if err != nil || i.Size() != int64(len(c)) || !i.ModTime().Equal(quando) {
			t.Fatalf("%s: %v, %v", id, i, err)
		}
		if !fora(t, caminho) {
			t.Errorf("%s: já nasceu baixado", id)
		}
		if e, ok := Etag(caminho); !ok || e != somar(c) {
			t.Errorf("%s: Etag deu %q, %v", id, e, ok)
		}
		if pedidos != 0 {
			t.Fatalf("%s: baixou sem ninguém abrir", id)
		}
		if h, err := hashDeFora(t, caminho); err != nil || h != somar(c) {
			t.Fatalf("%s: abriu %q, %v", id, h, err)
		}
		if i, _ := os.Lstat(caminho); !i.ModTime().Equal(quando) || fora(t, caminho) {
			t.Errorf("%s: depois de aberto, data %v", id, i.ModTime())
		}
		if pedidos != 1 {
			t.Errorf("%s: %d pedidos", id, pedidos)
		}
		// Libera, e baixa de novo ao abrir.
		if err := p.Liberar(caminho, Arquivo{ID: id, Etag: somar(c)}, hashDaqui(caminho)); err != nil {
			t.Fatal(err)
		}
		if i, _ := os.Lstat(caminho); !fora(t, caminho) || !i.ModTime().Equal(quando) {
			t.Errorf("%s: não liberou (%v)", id, i.ModTime())
		}
		if h, err := hashDeFora(t, caminho); err != nil || h != somar(c) || pedidos != 2 {
			t.Fatalf("%s: depois de liberar, %q, %v, %d", id, h, err, pedidos)
		}
		pedidos = 0
	}

	ruim := criar("ruim.bin", "ruim", conteudos["ruim"])
	if h, err := hashDeFora(t, ruim); err == nil {
		t.Errorf("entregou conteúdo errado: %q", h)
	}
	semRede := criar("sem rede.bin", "nenhum", []byte("x"))
	if _, err := hashDeFora(t, semRede); err == nil {
		t.Error("abriu sem conexão")
	}
	if !fora(t, semRede) {
		t.Error("a falha fez o marcador parecer baixado")
	}

	// Arquivo comum, criado pela pessoa: liberar, e mudar depois de baixado.
	comum := filepath.Join(raiz, "Empresa", "comum.txt")
	conteudos["comum"] = []byte("feito aqui")
	if err := os.WriteFile(comum, conteudos["comum"], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.Liberar(comum, Arquivo{ID: "comum", Etag: somar([]byte("outro"))}, func() (string, error) { return somar(conteudos["comum"]), nil }); err == nil || fora(t, comum) {
		t.Error("liberou um arquivo diferente do da nuvem")
	}
	if err := p.Liberar(comum, Arquivo{ID: "comum", Etag: somar(conteudos["comum"])}, hashDaqui(comum)); err != nil || !fora(t, comum) {
		t.Fatalf("liberar o comum: %v", err)
	}
	if b, err := exec.Command("cmd", "/c", "echo mais>>"+comum).CombinedOutput(); err != nil {
		t.Fatalf("acrescentar: %s %v", b, err)
	}
	if b, err := os.ReadFile(comum); err != nil || string(b) != "feito aquimais\r\n" {
		t.Errorf("depois de acrescentar: %q, %v", b, err)
	}
	if e, ok := Etag(comum); ok {
		t.Errorf("mudado, ainda responde pela nuvem: %s", e)
	}
	if err := os.Remove(semRede); err != nil {
		t.Errorf("excluir um marcador: %v", err)
	}

	p.Fechar()
	if _, err := hashDeFora(t, ruim); err == nil {
		t.Error("abriu com o programa fechado")
	}
	if err := Desfazer(raiz); err != nil {
		t.Fatal(err)
	}
	if Registrada(raiz) {
		t.Error("continua registrada")
	}
	itens, _ := os.ReadDir(filepath.Join(raiz, "Empresa"))
	for _, i := range itens {
		t.Log("ficou depois de desfazer:", i.Name())
	}
	if b, err := os.ReadFile(comum); err != nil || !strings.HasPrefix(string(b), "feito aqui") {
		t.Errorf("desfazer perdeu um arquivo baixado: %q, %v", b, err)
	}
}
