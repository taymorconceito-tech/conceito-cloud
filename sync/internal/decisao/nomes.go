package decisao

import (
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	"conceito-cloud/sync/internal/modelo"
)

const tamanhoMaximo = 255

// nomeDeConflito é "Nome (conflito de <usuário> AAAA-MM-DD HHMM).ext", livre nos dois lados.
func (d *decisor) nomeDeConflito(l lugar, pasta bool) string {
	return d.nomeLivre(l, pasta, "conflito de "+usuarioNoNome(d.op.Usuario)+d.op.Agora.Format(" 2006-01-02 1504"))
}

// nomeLivre acrescenta "(motivo)" ao nome, e um número se ainda assim já existir. O nome fica
// reservado.
func (d *decisor) nomeLivre(l lugar, pasta bool, motivo string) string {
	ext := path.Ext(l.nome)
	// ".oculto" não tem extensão, e uma "extensão" enorme é só um nome com ponto.
	if pasta || ext == l.nome || len(ext) > 32 {
		ext = ""
	}
	inicio := strings.TrimSuffix(l.nome, ext)
	for n := 1; ; {
		fim := " (" + motivo + ")" + ext
		if n > 1 {
			fim = fmt.Sprintf(" (%s %d)%s", motivo, n, ext)
		}
		nome := cortar(inicio, tamanhoMaximo-len(fim))
		// Muitos nomes longos ficam iguais depois do corte: continua de onde o anterior parou. O corte
		// depende do tamanho de fim, e por isso a conta é separada para cada um.
		k := vaga{l.pai, fmt.Sprintf("%s/%d/%s/%s", modelo.Chave(nome), len(fim), motivo, ext)}
		if m := d.proximo[k]; m > n {
			n = m
			continue
		}
		n++
		d.proximo[k] = n
		nome += fim
		v := lugar{l.pai, nome}.vaga()
		if !d.ocupado[v] {
			d.ocupado[v] = true
			return nome
		}
	}
}

// usuarioNoNome tira do usuário o que um nome de arquivo não aceita.
func usuarioNoNome(u string) string {
	u = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, u)
	if u = strings.TrimSpace(cortar(strings.TrimSpace(u), 80)); u == "" {
		return "este computador"
	}
	return u
}

// cortar limita o tamanho em bytes sem partir um caractere.
func cortar(s string, limite int) string {
	if len(s) <= limite {
		return s
	}
	for limite > 0 && !utf8.RuneStart(s[limite]) {
		limite--
	}
	return s[:limite]
}

// caminho monta o caminho atual de um item num lado.
func (d *decisor) caminho(i *item, lado int) modelo.Caminho {
	if i.raiz {
		return i.nome
	}
	return d.caminho(i.onde[lado].pai, lado) + "/" + i.onde[lado].nome
}
