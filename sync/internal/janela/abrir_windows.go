package janela

import (
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// abrirNavegador usa o Edge, que vem com o Windows, no modo de aplicativo: uma janela só com a
// página. Na falta dele, o Chrome; na falta dos dois, uma aba do navegador padrão.
func abrirNavegador(endereco, perfil string) error {
	for _, nome := range []string{"msedge.exe", "chrome.exe"} {
		programa := caminhoDoPrograma(nome)
		if programa == "" {
			continue
		}
		// Perfil próprio: sem as extensões da pessoa, que poderiam ler a senha de app, e com o
		// tamanho de janela respeitado. Não guarda nada que valha, por isso fica nos temporários.
		c := exec.Command(programa, "--app="+endereco, "--window-size=480,740",
			"--user-data-dir="+filepath.Join(os.TempDir(), "ConceitoCloud-janela-"+perfil),
			"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync", "--disable-features=Translate,msEdgeTranslate")
		if c.Start() == nil {
			_ = c.Process.Release()
			return nil
		}
	}
	p, err := windows.UTF16PtrFromString(endereco)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, p, nil, nil, windows.SW_SHOWNORMAL)
}

// caminhoDoPrograma lê onde o instalador do navegador disse que ele está. Vazio se não houver.
func caminhoDoPrograma(nome string) string {
	for _, raiz := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(raiz, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+nome, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		caminho, _, err := k.GetStringValue("")
		k.Close()
		if i, e := os.Stat(caminho); err == nil && e == nil && !i.IsDir() && filepath.IsAbs(caminho) {
			return caminho
		}
	}
	return ""
}
