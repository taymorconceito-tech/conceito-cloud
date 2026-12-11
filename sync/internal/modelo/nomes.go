package modelo

import (
	"path"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Chave identifica um caminho sem diferenciar maiúsculas, como o Windows e a nuvem fazem (ver
// chaveDoNome na api). Use para comparar; para mostrar e gravar, use o caminho original.
func Chave(c Caminho) string { return strings.ToLower(c) }

// Pai devolve a pasta de um caminho. O pai de "Empresa/a" é "Empresa".
func Pai(c Caminho) Caminho { return path.Dir(c) }

// Nome devolve o último componente.
func Nome(c Caminho) string { return path.Base(c) }

// Dentro diz se c está abaixo de pasta, em qualquer profundidade. Não vale para a própria pasta.
func Dentro(c, pasta Caminho) bool {
	return strings.HasPrefix(Chave(c), Chave(pasta)+"/")
}

// PrefixoInterno marca os arquivos do próprio programa dentro da pasta sincronizada: a marca da
// raiz e os downloads pela metade.
const PrefixoInterno = ".conceito-sync"

// Ignorado diz se um nome (um componente só) fica fora da sincronização, dos dois lados e sem
// aviso. Ignorar uma pasta ignora tudo dentro dela.
func Ignorado(nome string) bool {
	n := strings.ToLower(nome)
	switch n {
	case "desktop.ini", "thumbs.db", ".ds_store":
		return true
	}
	return strings.HasPrefix(n, "~$") || strings.HasSuffix(n, ".tmp") || strings.HasPrefix(n, PrefixoInterno)
}

// CaminhoIgnorado aplica Ignorado a cada componente.
func CaminhoIgnorado(c Caminho) bool {
	for p := range strings.SplitSeq(c, "/") {
		if Ignorado(p) {
			return true
		}
	}
	return false
}

// ProblemaNoNome explica por que um nome não pode existir no Windows ou na nuvem, ou devolve
// vazio. São as mesmas regras de nomes.ts, na api.
func ProblemaNoNome(nome string) string {
	switch {
	case nome == "":
		return "o nome está vazio"
	case nome == "." || nome == "..":
		return "este nome é reservado"
	case !utf8.ValidString(nome):
		return "o nome tem caracteres inválidos"
	case strings.ContainsAny(nome, `<>:"/\|?*`) || strings.ContainsFunc(nome, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return `o nome não pode ter < > : " / \ | ? * nem quebras de linha`
	case strings.HasSuffix(nome, ".") || strings.HasSuffix(nome, " "):
		return "o nome não pode terminar com ponto ou espaço"
	case len(nome) > 255 || len(utf16.Encode([]rune(nome))) > 255:
		return "o nome é longo demais"
	}
	base, _, _ := strings.Cut(strings.ToLower(nome), ".")
	base = strings.TrimRight(base, " ")
	switch base {
	case "con", "prn", "aux", "nul":
		return "este nome é reservado pelo Windows"
	}
	if r := []rune(base); len(r) == 4 && strings.ContainsRune("123456789¹²³", r[3]) {
		if p := string(r[:3]); p == "com" || p == "lpt" {
			return "este nome é reservado pelo Windows"
		}
	}
	return ""
}
