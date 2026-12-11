package modelo

import (
	"strings"
	"testing"
)

func TestNomes(t *testing.T) {
	for _, n := range []string{"a.txt", "ação ç.pdf", ".oculto", "com10", "console", "com", "a b", strings.Repeat("a", 255)} {
		if p := ProblemaNoNome(n); p != "" {
			t.Errorf("%q: %s", n, p)
		}
	}
	for _, n := range []string{"", ".", "..", "a:b", "a/b", `a\b`, "a\nb", "fim.", "fim ", "CON", "nul.txt", "Com1.log", "lpt¹", "aux .x", "\xff", strings.Repeat("ç", 128)} {
		if ProblemaNoNome(n) == "" {
			t.Errorf("aceitou %q", n)
		}
	}
	for c, quer := range map[string]bool{
		"Empresa/~$doc.docx": true, "Empresa/Desktop.ini": true, "Empresa/x.TMP": true, "Empresa/.conceito-sync-1": true,
		"Empresa/a.tmp/b.txt": true, "Empresa/tmp": false, "Empresa/a~$": false,
	} {
		if CaminhoIgnorado(c) != quer {
			t.Errorf("CaminhoIgnorado(%q) != %v", c, quer)
		}
	}
	if !Dentro("empresa/A/b", "Empresa/a") || Dentro("Empresa/ab", "Empresa/a") || Dentro("Empresa/a", "Empresa/a") {
		t.Error("Dentro")
	}
}
