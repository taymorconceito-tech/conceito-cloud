package bandeja

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"conceito-cloud/sync/internal/modelo"
)

// item é uma posição fixa do menu, na ordem em que aparece. Cada um tem sempre a mesma função, e só
// some ou volta: assim um clique dado enquanto o status muda nunca vira outro pedido.
type item int

const (
	itemEstado item = iota
	itemDetalhe
	// A opção que não apaga nada vem primeiro, mais perto do ponteiro.
	itemTrazer
	itemExcluir
	itemPainel
	itemPasta
	itemWeb
	itemSincronizar
	itemPausar
	itemRetomar
	itemAvisos
	itemAviso // o primeiro de maxAvisos
)

const (
	maxAvisos      = 10
	itemMaisAvisos = itemAviso + maxAvisos
	itemInicio     = itemMaisAvisos + 1
	itemVersao     = itemInicio + 1
	itemSair       = itemVersao + 1
	totalItens     = itemSair + 1
)

const (
	limiteDica       = 127 // o Windows guarda 128 unidades UTF-16, contando o zero final
	limiteLinha      = 80
	limiteCaminho    = 50
	tituloDoPrograma = "Conceito Cloud"
	formatoHora      = "15:04"
	formatoDiaHora   = "02/01 às 15:04"

	textoMudou    = "A lista de exclusões mudou nesse meio-tempo, então nada foi feito. Abra o menu e confira de novo."
	textoSemPasta = "Não encontrei a pasta da nuvem neste computador. Ela foi movida ou apagada?"
)

type linha struct {
	visivel bool
	ativo   bool
	marcado bool
	texto   string
}

// visao é tudo o que a bandeja mostra num momento. É comparável: só vai para a tela o que mudou.
type visao struct {
	figura figura
	titulo string
	dica   string
	itens  [totalItens]linha
}

// montar decide o que mostrar. Início com o Windows e versão não dependem do status e ficam com
// quem chama.
func montar(s modelo.Status, agora time.Time) visao {
	v := visao{figura: figuraSincronizando, titulo: "Preparando a sincronização"}
	sincronizar, pausar, retomar := false, true, false
	textoSincronizar := "Sincronizar agora"

	switch s.Estado {
	case modelo.Sincronizado:
		v.figura, v.titulo, sincronizar = figuraOk, "Tudo sincronizado", true
		if n := len(s.Avisos); n > 0 {
			v.titulo += ", menos " + contar(n, "item", "itens")
		}
	case modelo.Sincronizando:
		v.titulo = "Procurando mudanças"
		if s.Pendentes == 1 {
			v.titulo = "Enviando e baixando: falta 1"
		} else if s.Pendentes > 1 {
			v.titulo = fmt.Sprintf("Enviando e baixando: faltam %d", s.Pendentes)
		}
	case modelo.Pausado:
		v.figura, v.titulo = figuraPausado, "Pausado"
		pausar, retomar = false, true
	case modelo.SemConexao:
		v.figura, v.titulo, sincronizar = figuraSemConexao, "Sem conexão. O Tailscale está ligado?", true
		textoSincronizar = "Tentar agora"
	case modelo.AguardandoConfirmacao:
		// Nada anda até a decisão: pausar ou sincronizar só confundiria.
		pausar = false
		v.figura = figuraAtencao
		v.titulo = contar(s.Exclusoes, "exclusão espera", "exclusões esperam") + " sua confirmação"
		trazer := fmt.Sprintf("Trazer os %d itens de volta", s.Exclusoes)
		if s.Exclusoes == 1 {
			trazer = "Trazer o item de volta"
		}
		v.itens[itemTrazer] = linha{visivel: s.Exclusoes > 0, ativo: true, texto: trazer}
		v.itens[itemExcluir] = linha{visivel: s.Exclusoes > 0, ativo: true, texto: "Excluir " + contar(s.Exclusoes, "item", "itens") + " nos dois lados…"}
	case modelo.ComErro:
		v.figura, v.titulo, sincronizar = figuraAtencao, "Não consegui sincronizar", true
		textoSincronizar = "Tentar agora"
	}

	detalhe := limpar(s.Detalhe)
	v.itens[itemEstado] = linha{visivel: true, texto: v.titulo}
	v.itens[itemDetalhe] = linha{visivel: detalhe != "", texto: cortar(detalhe, limiteLinha)}
	v.itens[itemPasta] = linha{visivel: true, ativo: true, texto: "Abrir a pasta"}
	v.itens[itemWeb] = linha{visivel: true, ativo: true, texto: "Abrir na web"}
	v.itens[itemSincronizar] = linha{visivel: true, ativo: sincronizar, texto: textoSincronizar}
	v.itens[itemPausar] = linha{visivel: !retomar, ativo: pausar, texto: "Pausar"}
	v.itens[itemRetomar] = linha{visivel: retomar, ativo: true, texto: "Retomar"}
	v.itens[itemSair] = linha{visivel: true, ativo: true, texto: "Sair"}

	if n := len(s.Avisos); n > 0 {
		titulo := fmt.Sprintf("%d itens ficaram de fora", n)
		if n == 1 {
			titulo = "1 item ficou de fora"
		}
		v.itens[itemAvisos] = linha{visivel: true, ativo: true, texto: titulo}
		for i, a := range s.Avisos[:min(n, maxAvisos)] {
			v.itens[itemAviso+item(i)] = linha{visivel: true, texto: textoDoAviso(a)}
		}
		if n > maxAvisos {
			v.itens[itemMaisAvisos] = linha{visivel: true, texto: fmt.Sprintf("e mais %d", n-maxAvisos)}
		}
	}

	dica := tituloDoPrograma + "\n" + v.titulo
	if detalhe != "" {
		dica += "\n" + detalhe
	} else if !s.Ultima.IsZero() && s.Estado != modelo.Sincronizando {
		dica += "\nÚltima sincronização: " + quando(s.Ultima, agora)
	}
	v.dica = cortar(dica, limiteDica)
	return v
}

// textoDaConfirmacao é a pergunta antes de excluir. "OK" e "Cancelar" são os botões da janela.
func textoDaConfirmacao(n int) string {
	return "Excluir " + contar(n, "item", "itens") + " neste computador e na nuvem?\n\n" +
		"OK: exclui. O que sobrou de um dos lados vai para a lixeira.\n" +
		"Cancelar: nada muda agora, e você ainda pode trazer tudo de volta pelo menu."
}

func textoDoAviso(a modelo.Aviso) string {
	c, motivo := limpar(a.Caminho), limpar(a.Motivo)
	// O fim do caminho é o que identifica o arquivo.
	if tamanho(c) > limiteCaminho {
		i := len(c)
		for n := 1; i > 0; { // 1 é o "…"
			r, bytes := utf8.DecodeLastRuneInString(c[:i])
			if n += utf16.RuneLen(r); n > limiteCaminho {
				break
			}
			i -= bytes
		}
		c = "…" + c[i:]
	}
	if c != "" && motivo != "" {
		c += ": "
	}
	return cortar(c+motivo, limiteCaminho+limiteLinha)
}

func contar(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return fmt.Sprintf("%d %s", n, varios)
}

func quando(t, agora time.Time) string {
	t = t.In(agora.Location())
	if t.Year() == agora.Year() && t.YearDay() == agora.YearDay() {
		return "hoje às " + t.Format(formatoHora)
	}
	return t.Format(formatoDiaHora)
}

// limpar deixa numa linha só um texto vindo de fora. Nomes de arquivo podem ter quebras, zeros (que
// cortariam o texto no Windows) e marcas invisíveis que invertem a leitura.
func limpar(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.IsSpace(r):
			return ' '
		case unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
	return strings.Join(strings.Fields(s), " ")
}

// tamanho conta como o Windows: em unidades UTF-16.
func tamanho(s string) int { return len(utf16.Encode([]rune(s))) }

// cortar limita s a max unidades UTF-16, sem partir um caractere, com "…" no lugar do que saiu.
func cortar(s string, max int) string {
	if tamanho(s) <= max {
		return s
	}
	n := 0
	for i, r := range s {
		if n += utf16.RuneLen(r); n > max-1 { // s já passou por limpar: não há runa inválida
			return strings.TrimRight(s[:i], " \n") + "…"
		}
	}
	return s
}
