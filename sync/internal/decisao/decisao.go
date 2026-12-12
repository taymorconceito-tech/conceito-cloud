// Package decisao compara as três árvores ("como estava", "como está aqui" e "como está lá") e
// decide o que fazer (ADR 0006). É puro: sem disco, rede, relógio ou sorteio. A mesma entrada, em
// qualquer ordem, dá o mesmo plano.
//
// O caminho até o plano:
//  1. juntar (arvores.go, pares.go): cada item vira um só, com seus lugares na base, aqui e na nuvem;
//  2. decidir (alvo.go): onde e se cada item deve existir, sem ainda pensar em ordem;
//  3. ordenar (ordem.go): levar os dois lados até lá, passo a passo, sempre por estados válidos.
//
// Regras que o ADR deixa em aberto:
//   - só mover não é editar: se um lado moveu e o outro excluiu, a exclusão vale (com lixeira);
//   - os dois moveram para lugares diferentes: vale o da nuvem;
//   - dois itens diferentes querem o mesmo nome: fica o da nuvem, e o daqui ganha nome de conflito;
//   - trocar dois arquivos de nome aqui (a<->b) vira edição dos dois, pois só o conteúdo os
//     identifica. Na nuvem há o ID, e a troca vira movimento;
//   - enquanto houver dúvida sobre um item, ele, o que está abaixo dele e quem precisaria do lugar
//     dele ficam parados ("congelados").
//
// O que se espera de quem executa, além das condições de cada ação (o simulador dos testes faz assim):
//   - antes de agir, recusar a ação cujo caminho na base já seja de outro ID. Acontece quando uma
//     ação anterior foi pulada, e agir sem poder registrar deixaria a base mentindo;
//   - comparar com maiúsculas e minúsculas: antes de Baixar sobre um arquivo ou de Enviar sobre um
//     item, recusar se o nome dele, aqui ou na nuvem, não for exatamente o último nome de Caminho.
//     Acontece quando o movimento que só mudava maiúsculas foi pulado, e gravar na base um nome que
//     um dos lados ainda não tem faria o próximo ciclo desfazer a mudança da pessoa;
//   - nas exclusões, tirar o item da base antes de excluir, e devolvê-lo se a exclusão falhar. Se o
//     programa morrer no meio, o pior caso é o item voltar;
//   - excluir pasta só se, na hora, ela estiver vazia do que é sincronizado.
package decisao

import (
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// Opcoes é o que entra no nome das cópias de conflito.
type Opcoes struct {
	Usuario string
	// Agora aparece no fuso que trouxer.
	Agora time.Time
}

// Decidir compara as três árvores. Os avisos do plano são só os daqui: os da varredura continuam
// com quem a chamou.
func Decidir(base []modelo.Base, local modelo.Varredura, remoto []modelo.Remoto, op Opcoes) modelo.Plano {
	return decidir(base, local, remoto, op).plano
}

func decidir(base []modelo.Base, local modelo.Varredura, remoto []modelo.Remoto, op Opcoes) *decisor {
	d := &decisor{op: op, raizes: map[string]*item{}, orfao: &item{raiz: true}, ocupado: map[vaga]bool{}, proximo: map[vaga]int{},
		linhas: map[string]*item{}, linhasEm: map[string][]*item{}, buracos: map[string][]string{}, buraco: map[string]bool{}}
	d.juntar(base, local, remoto)
	d.decidir()
	d.ordenar()
	return d
}

// Os três lados. Servem de índice.
const (
	aqui = iota
	nuvem
	antes
)

// lugar é relativo à pasta, e não um caminho: mover uma pasta não muda o lugar do que está nela.
type lugar struct {
	pai  *item
	nome string
}

// vaga é um lugar sem diferenciar maiúsculas: só cabe um item em cada.
type vaga struct {
	pai   *item
	chave string
}

func (l lugar) vaga() vaga { return vaga{l.pai, modelo.Chave(l.nome)} }

// item é um arquivo ou pasta, com tudo o que se sabe dele nos três lados.
type item struct {
	// id é o da nuvem, ou o da base se a nuvem não tem mais o item. Vazio se só existe aqui.
	id    string
	pasta bool
	// raiz é a pasta de um espaço: sempre existe e nunca é tocada.
	raiz bool
	nome string // só da raiz

	// onde está em cada lado; pai nulo se não está. Na ordenação, os dois primeiros acompanham as
	// ações; a base passa a valer por caminhoBase.
	onde   [3]lugar
	filhos [3][]*item

	no *noLocal // o item como a varredura o viu; não acompanha as ações

	noLugar *noLocal // o que há hoje aqui no caminho da base, seja ou não este item

	hash, etag, etagBase string
	tamLocal, tamRemoto  int64
	tamBase              int64
	idBase               string         // o ID na base recebida; não acompanha as ações
	caminhoBase          modelo.Caminho // na ordenação, acompanha as ações
	comBase              bool           // há uma linha na base com este ID

	temTrancado bool // há um Incerto nele ou em algum lugar dentro dele
	congelado   bool // nenhuma ação
	preso       bool // não deveria mais existir, mas guarda algo congelado: fica como está
	vivo        bool // deve existir nos dois lados, em alvo
	alvo        lugar
	filhosAlvo  []*item
	perdedor    *item // o item daqui que cedeu o nome a este
	velho       *item // o mesmo lugar com o ID antigo, se a nuvem recriou o item
	novo        *item // o inverso de velho

	fase int
}

func (i *item) esta(lado int) bool { return i.onde[lado].pai != nil }

type decisor struct {
	op     Opcoes
	plano  modelo.Plano
	raizes map[string]*item
	// orfao faz de pai de quem está numa pasta desconhecida. Não é nenhum lugar de verdade.
	orfao *item
	itens []*item
	// tudoIncerto: nem a pasta sincronizada pôde ser lida.
	tudoIncerto bool
	// soltos são IDs da base em que não dá para confiar: os itens são comparados como se nunca
	// tivessem sido sincronizados, o que no pior caso duplica e nunca exclui.
	soltos []string
	// ocupado reúne todo nome em uso, ou prestes a ser, em qualquer lado.
	ocupado map[vaga]bool
	// proximo é onde nomeLivre continua a numeração de cada nome.
	proximo map[vaga]int
	porAlvo map[vaga]*item

	// O estado simulado da ordenação: quem ocupa cada vaga dos dois lados e, da base, as linhas por
	// caminho e por pasta (tudo por modelo.Chave).
	ocupa    [2]map[vaga]*item
	linhas   map[string]*item
	linhasEm map[string][]*item
	// buracos são, por pasta, as pastas dentro dela que não têm linha, mas têm linhas abaixo.
	buracos map[string][]string
	buraco  map[string]bool
}

func (d *decisor) avisar(c modelo.Caminho, motivo string) {
	d.plano.Avisos = append(d.plano.Avisos, modelo.Aviso{Caminho: c, Motivo: motivo})
}
