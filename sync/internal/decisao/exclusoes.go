package decisao

import "conceito-cloud/sync/internal/modelo"

const (
	// LimiteDeExclusoes e LimitePercentual vêm do ADR 0006: acima de qualquer um deles, pausa.
	LimiteDeExclusoes = 50
	LimitePercentual  = 20
	// MinimoDeExclusoes evita perguntar por pouco: numa pasta de 3 arquivos, apagar 1 já seria 33%.
	// Menos que isto num ciclo nunca pausa, e tudo continua nas lixeiras.
	MinimoDeExclusoes = 5
)

// Exclusoes conta os arquivos que o plano exclui, dos dois lados, e diz se são demais para seguir
// sem confirmação. Uma pasta conta pelos arquivos que tem; pasta vazia não conta.
func Exclusoes(p modelo.Plano, totalDeArquivosNaBase int) (arquivos int, demais bool) {
	vistos := map[string]bool{}
	for _, a := range p.Acoes {
		if exclui(a) && !a.Pasta && !vistos[a.ID] {
			vistos[a.ID] = true
			arquivos++
		}
	}
	demais = arquivos > LimiteDeExclusoes ||
		arquivos >= MinimoDeExclusoes && arquivos*100 > totalDeArquivosNaBase*LimitePercentual
	return arquivos, demais
}

// TrazerDeVolta diz que IDs esquecer da base para que o próximo Decidir restaure em vez de excluir.
// Sem base, o que ainda existe de um lado só parece novo, e é levado para o outro.
//
// Recebe as mesmas entradas de Decidir, e não só o plano, porque uma rodada pode não bastar: o que
// voltou a ser "novo" às vezes é tomado por outro item, de mesmo conteúdo, que também sumiu. Esse
// outro então seria excluído, ou levaria o arquivo embora com uma edição dele. Por isso decide de
// novo até não sobrar nem exclusão nem engano, esquecendo também o outro; cada rodada tira ao menos
// um item da base.
//
// Esqueça tudo numa transação só e chame Decidir outra vez: o plano anterior não vale mais.
func TrazerDeVolta(base []modelo.Base, local modelo.Varredura, remoto []modelo.Remoto, op Opcoes) []string {
	var ids []string
	// O que volta: os arquivos daqui, pela chave do caminho, e os itens da nuvem, pelo ID.
	daqui, deLa := map[string]bool{}, map[string]bool{}
	for {
		d := decidir(base, local, remoto, op)
		sair := map[string]bool{}
		for _, i := range d.itens {
			if i.pasta || !(i.no != nil && daqui[i.no.chave] || deLa[i.id]) {
				continue
			}
			if i.idBase != "" {
				sair[i.idBase] = true
			}
			if i.velho != nil {
				sair[i.velho.idBase] = true
			}
		}
		porID := make(map[string]*item, len(d.itens))
		for _, i := range d.itens {
			if i.idBase != "" {
				porID[i.idBase] = i
			}
		}
		for _, a := range d.plano.Acoes {
			if !exclui(a) {
				continue
			}
			sair[a.ID] = true
			if i := porID[a.ID]; a.Tipo == modelo.ExcluirRemoto {
				deLa[a.ID] = true
			} else if i != nil && i.no != nil {
				daqui[i.no.chave] = true
			}
		}
		if len(sair) == 0 {
			return ids
		}
		var resto []modelo.Base
		for _, b := range base {
			if sair[b.ID] {
				ids = append(ids, b.ID)
			} else {
				resto = append(resto, b)
			}
		}
		base = resto
	}
}

func exclui(a modelo.Acao) bool {
	return a.Tipo == modelo.ExcluirLocal || a.Tipo == modelo.ExcluirRemoto
}
