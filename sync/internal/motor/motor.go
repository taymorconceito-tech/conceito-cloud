// Package motor mantém a pasta e a nuvem iguais enquanto o programa roda: percebe as mudanças dos
// dois lados, roda os ciclos, espera quando falta conexão e pausa quando há exclusões demais (ADR
// 0006).
package motor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"conceito-cloud/sync/internal/decisao"
	"conceito-cloud/sync/internal/espelho"
	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/execucao"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/nuvem"
	"conceito-cloud/sync/internal/varredura"
)

type Opcoes struct {
	// Raiz é o caminho absoluto da pasta sincronizada.
	Raiz string
	// Servidor e Usuario são os da configuração. Identificam de quem é a pasta.
	Servidor, Usuario string
	Nuvem             *nuvem.Cliente
	// Estado já aberto. Quem o abriu fecha, depois que Rodar voltar.
	Estado *estado.Estado
	// Anotar, se houver, recebe uma linha por acontecimento, para o registro em arquivo.
	Anotar func(string)
}

// tempos do ADR 0006. Nos testes são mais curtos.
type tempos struct {
	consulta time.Duration // entre perguntas à nuvem
	varrer   time.Duration // varredura de segurança, com a observação funcionando
	semOlhos time.Duration // varredura sem a observação
	calma    time.Duration // silêncio esperado depois de uma mudança na pasta
	calmaMax time.Duration // mas não mais do que isto
	repetir  time.Duration // primeira nova tentativa; dobra a cada falha seguida
	recusado time.Duration // depois de a nuvem recusar a senha
}

var padrao = tempos{30 * time.Second, time.Hour, 2 * time.Minute, 2 * time.Second, 15 * time.Second, 3 * time.Second, 5 * time.Minute}

// insistencia é quantos ciclos seguidos algo pode falhar por motivo passageiro antes de virar aviso.
const insistencia = 5

// Motor implementa modelo.Motor. Crie com Novo e chame Rodar uma vez.
type Motor struct {
	op Opcoes
	t  tempos

	trava       sync.Mutex
	status      modelo.Status
	observam    map[int]chan modelo.Status
	proximoObs  int
	pausado     bool
	interromper context.CancelFunc // o ciclo em andamento
	sujo        bool               // a pasta pode ter mudado desde a última varredura
	olhando     bool               // a observação da pasta está funcionando
	perguntadas map[string]bool    // IDs dos arquivos a excluir que a pessoa está vendo
	resposta    *bool
	respondidas map[string]bool // as perguntadas na hora da resposta

	acordar chan struct{} // algo pedido pela interface
	mexeu   chan struct{} // algo mudou na pasta

	// Só da goroutine de Rodar.
	nome      string
	varrido   time.Time
	espacos   []estado.Espaco
	avisos    []modelo.Aviso
	aprovadas map[string]bool
	// sumiu: a pasta de um espaço desapareceu há pouco. Se voltar vazia, qualquer exclusão é suspeita.
	sumiu    bool
	teimosos map[string]int // ciclos seguidos em que cada caminho ficou para depois
	falhas   int
}

var _ modelo.Motor = (*Motor)(nil)

// Novo confere que o estado é desta conta e desta pasta.
func Novo(op Opcoes) (*Motor, error) {
	if err := op.Estado.Vincular(estado.Conta{Servidor: op.Servidor, Usuario: op.Usuario, Pasta: op.Raiz}); err != nil {
		return nil, err
	}
	return &Motor{op: op, t: padrao, status: modelo.Status{Estado: modelo.Sincronizando}, observam: map[int]chan modelo.Status{},
		sujo: true, teimosos: map[string]int{}, acordar: make(chan struct{}, 1), mexeu: make(chan struct{}, 1)}, nil
}

// identidade não leva o endereço: se a nuvem mudar de nome, a pasta continua sendo desta conta.
func (m *Motor) identidade() string { return Identidade(m.op.Usuario) }

// Identidade é o que marca a pasta como sendo desta conta.
func Identidade(usuario string) string { return strings.ToLower(usuario) }

func (m *Motor) anotar(s string) {
	if m.op.Anotar != nil {
		m.op.Anotar(s)
	}
}

// ---------- modelo.Motor ----------

func (m *Motor) Status() modelo.Status {
	m.trava.Lock()
	defer m.trava.Unlock()
	return m.status
}

func (m *Motor) Observar() (<-chan modelo.Status, func()) {
	m.trava.Lock()
	defer m.trava.Unlock()
	c := make(chan modelo.Status, 1)
	c <- m.status
	id := m.proximoObs
	m.proximoObs++
	m.observam[id] = c
	return c, func() {
		m.trava.Lock()
		defer m.trava.Unlock()
		if _, ok := m.observam[id]; ok {
			delete(m.observam, id)
			close(c)
		}
	}
}

// mostrar exige a trava.
func (m *Motor) mostrar(s modelo.Status) {
	m.status = s
	for _, c := range m.observam {
		select {
		case <-c: // ninguém leu o anterior: vale o novo
		default:
		}
		c <- s
	}
}

func (m *Motor) publicar(muda func(*modelo.Status)) {
	m.trava.Lock()
	defer m.trava.Unlock()
	s := m.status
	muda(&s)
	if m.pausado { // o que ainda chega de um ciclo interrompido não desfaz o "pausado"
		s.Estado, s.Detalhe, s.Pendentes = modelo.Pausado, "", 0
	}
	m.mostrar(s)
}

func cutucar(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (m *Motor) Pausar() {
	m.trava.Lock()
	defer m.trava.Unlock()
	if m.pausado {
		return
	}
	m.pausado = true
	m.esquecerPergunta()
	if m.interromper != nil {
		m.interromper()
	}
	s := m.status
	s.Estado, s.Detalhe, s.Pendentes, s.Exclusoes = modelo.Pausado, "", 0, 0
	m.mostrar(s)
	cutucar(m.acordar)
}

func (m *Motor) Retomar() {
	m.trava.Lock()
	defer m.trava.Unlock()
	if !m.pausado {
		return
	}
	m.pausado, m.sujo = false, true
	s := m.status
	s.Estado = modelo.Sincronizando
	m.mostrar(s)
	cutucar(m.acordar)
}

func (m *Motor) SincronizarAgora() {
	m.trava.Lock()
	defer m.trava.Unlock()
	m.sujo = true
	cutucar(m.acordar)
}

// ResolverExclusoes só vale enquanto a pergunta está de pé, e para as exclusões que a pessoa viu:
// se depois surgirem outras em excesso, há uma pergunta nova.
func (m *Motor) ResolverExclusoes(excluir bool) {
	m.trava.Lock()
	defer m.trava.Unlock()
	if m.status.Estado != modelo.AguardandoConfirmacao || m.resposta != nil {
		return
	}
	m.resposta, m.respondidas, m.sujo = &excluir, m.perguntadas, true
	s := m.status
	s.Estado, s.Exclusoes = modelo.Sincronizando, 0
	m.mostrar(s)
	cutucar(m.acordar)
}

// esquecerPergunta exige a trava.
func (m *Motor) esquecerPergunta() { m.perguntadas, m.resposta, m.respondidas = nil, nil, nil }

// ---------- laço ----------

// Rodar sincroniza até ctx acabar, e então devolve nil. Interromper a qualquer momento é seguro.
func (m *Motor) Rodar(ctx context.Context) error {
	if err := execucao.Limpar(m.op.Raiz, time.Now()); err != nil {
		m.anotar("limpeza: " + err.Error())
	}
	var olhos sync.WaitGroup
	defer olhos.Wait()
	ctx, parar := context.WithCancel(ctx)
	defer parar()
	olhos.Go(func() { m.olhar(ctx) })

	for ctx.Err() == nil {
		espera := m.umCiclo(ctx)
		m.esperar(ctx, espera)
	}
	return nil
}

// olhar mantém a observação da pasta de pé. Enquanto ela falha, a varredura fica mais frequente.
func (m *Motor) olhar(ctx context.Context) {
	for ctx.Err() == nil {
		err := observar(ctx, m.op.Raiz, func() {
			// O que mudou antes de a observação começar também conta.
			m.trava.Lock()
			m.olhando, m.sujo = true, true
			m.trava.Unlock()
			cutucar(m.mexeu)
		}, func() {
			m.trava.Lock()
			m.sujo = true
			m.trava.Unlock()
			cutucar(m.mexeu)
		})
		m.trava.Lock()
		m.olhando = false
		m.trava.Unlock()
		if ctx.Err() != nil {
			return
		}
		m.anotar("a observação da pasta parou: " + err.Error())
		select {
		case <-ctx.Done():
		case <-time.After(m.t.consulta):
		}
	}
}

// esperar volta quando o prazo acaba, a interface pede algo ou a pasta muda e sossega.
func (m *Motor) esperar(ctx context.Context, prazo time.Duration) {
	fim := time.NewTimer(prazo)
	defer fim.Stop()
	select {
	case <-ctx.Done():
		return
	case <-fim.C:
		return
	case <-m.acordar:
		return
	case <-m.mexeu:
	}
	limite := time.After(m.t.calmaMax)
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.acordar:
			return
		case <-limite:
			return
		case <-time.After(m.t.calma):
			return
		case <-m.mexeu:
		}
	}
}

var (
	errConfirmar = errors.New("exclusões esperando confirmação")
	errDepois    = errors.New("algo ficou para depois")
)

// umCiclo roda um ciclo, mostra o resultado e diz quanto esperar até o próximo.
func (m *Motor) umCiclo(ctx context.Context) time.Duration {
	m.trava.Lock()
	if m.pausado {
		m.trava.Unlock()
		return 24 * time.Hour
	}
	ctx, cancelar := context.WithCancel(ctx)
	defer cancelar()
	m.interromper = cancelar
	agora := time.Now()
	cada := m.t.varrer
	if !m.olhando {
		cada = m.t.semOlhos
	}
	varrer := m.sujo || agora.Sub(m.varrido) >= cada
	m.sujo = false
	m.trava.Unlock()

	err := m.ciclo(ctx, varrer)

	m.trava.Lock()
	m.interromper = nil
	if err != nil {
		m.sujo = true // nada garante que este ciclo tenha feito tudo
	}
	m.trava.Unlock()
	if ctx.Err() != nil {
		return 0 // pausado ou encerrando
	}

	espera := m.t.consulta
	var s modelo.Status
	switch {
	case err == nil:
		m.falhas = 0
		s = modelo.Status{Estado: modelo.Sincronizado, Ultima: time.Now()}
	case errors.Is(err, errConfirmar):
		return espera // o ciclo já mostrou a pergunta
	case errors.Is(err, errDepois), errors.Is(err, espelho.ErrInstavel):
		// A maior parte está em dia: só mostra "sincronizando" se for coisa de instantes.
		m.falhas++
		espera = min(m.t.repetir<<min(m.falhas-1, 10), 5*time.Minute)
		s = modelo.Status{Estado: modelo.Sincronizando, Ultima: m.Status().Ultima}
		if m.falhas > insistencia {
			s.Estado, s.Ultima = modelo.Sincronizado, time.Now()
		}
	case errors.Is(err, nuvem.ErrSemConexao):
		s = modelo.Status{Estado: modelo.SemConexao, Ultima: m.Status().Ultima}
		if b := (*nuvem.Bloqueio)(nil); errors.As(err, &b) {
			s.Detalhe = maiuscula(b.Error())
		}
	default:
		s = modelo.Status{Estado: modelo.ComErro, Detalhe: explicar(err), Ultima: m.Status().Ultima}
		if nuvem.TemStatus(err, 401, 429) {
			espera = m.t.recusado // insistir bloquearia a conta por excesso de tentativas
		}
	}
	if err != nil && !errors.Is(err, errDepois) {
		m.anotar("ciclo: " + err.Error())
	}
	m.publicar(func(x *modelo.Status) { *x = s; x.Avisos = m.avisos })
	return espera
}

func maiuscula(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func explicar(err error) string {
	switch {
	case nuvem.TemStatus(err, 401):
		return "O acesso deste computador foi cancelado. Use Trocar conta ou pasta e entre de novo"
	case nuvem.TemStatus(err, 429):
		return "Muitas tentativas com a senha errada. Nova tentativa em alguns minutos"
	case errors.Is(err, varredura.ErrRaizAlheia):
		return "Esta pasta já foi ligada a outra conta. Use Trocar conta ou pasta e escolha outra"
	case errors.Is(err, varredura.ErrRaizSumiu):
		return "A pasta sincronizada não está no lugar. Se ela está em outro disco, conecte-o"
	case errors.Is(err, varredura.ErrEspacoSumiu):
		return "Falta a pasta de um dos espaços. Crie-a de novo, vazia, para escolher entre excluir e trazer de volta"
	case errors.Is(err, estado.ErrCorrompido):
		return "O registro local está com defeito. Feche e abra o programa"
	}
	return err.Error()
}

// ciclo alcança a nuvem, varre a pasta, decide e executa. Sem novidade de nenhum lado, só pergunta
// à nuvem.
func (m *Motor) ciclo(ctx context.Context, varrer bool) error {
	e := m.op.Estado
	if m.nome == "" {
		u, err := m.op.Nuvem.Quem(ctx)
		if err != nil {
			return err
		}
		if m.nome = u.Nome; m.nome == "" {
			m.nome = m.op.Usuario
		}
	}
	antes, _, err := e.Posicao()
	if err != nil {
		return err
	}
	remotos, err := espelho.Atualizar(ctx, m.op.Nuvem, e)
	if err != nil {
		return err
	}
	depois, _, err := e.Posicao()
	if err != nil {
		return err
	}
	espacos, err := e.Espacos()
	if err != nil {
		return err
	}
	if !varrer && antes == depois && slices.Equal(espacos, m.espacos) {
		return nil
	}
	base, err := e.Base()
	if err != nil {
		return err
	}
	nomes, err := m.preparar(espacos, base)
	if err != nil {
		m.sumiu = m.sumiu || errors.Is(err, varredura.ErrEspacoSumiu)
		return err
	}
	quando := time.Now()
	v, err := varredura.Varrer(ctx, m.op.Raiz, m.identidade(), nomes, base)
	if err != nil {
		return err
	}
	op := decisao.Opcoes{Usuario: m.nome, Agora: time.Now()}
	plano := decisao.Decidir(base, v, remotos, op)

	if pare, err := m.conferirExclusoes(&plano, base, v, remotos, op); err != nil || pare {
		if err == nil {
			err = errConfirmar
		}
		return err
	}

	if len(plano.Acoes) > 0 {
		m.publicar(func(s *modelo.Status) {
			s.Estado, s.Detalhe, s.Pendentes, s.Exclusoes = modelo.Sincronizando, "", len(plano.Acoes), 0
		})
	}
	x := execucao.Executor{Raiz: m.op.Raiz, Nuvem: m.op.Nuvem, Estado: e, Progresso: func(int) {
		m.publicar(func(s *modelo.Status) { s.Pendentes = max(0, s.Pendentes-1) })
	}}
	r, err := x.Executar(ctx, plano, v)
	for _, p := range r.Puladas {
		m.anotar("ficou para depois: " + string(p.Acao.Tipo) + " " + p.Acao.Caminho + ": " + p.Err.Error())
	}
	if err != nil {
		return err
	}
	m.aprovadas, m.sumiu = nil, false
	m.varrido, m.espacos = quando, espacos
	return m.contarAvisos(v, plano, r, nomes, base)
}

// preparar cria o que falta na pasta, mas só onde a base não tem nada: recriar vazio um lugar que
// sumiu faria tudo o que havia nele parecer excluído.
func (m *Motor) preparar(espacos []estado.Espaco, base []modelo.Base) ([]string, error) {
	usados := map[string]bool{}
	for _, b := range base {
		nome, _, _ := strings.Cut(b.Caminho, "/")
		usados[modelo.Chave(nome)] = true
	}
	var nomes, comItens, vazios []string
	for _, e := range espacos {
		nomes = append(nomes, e.Nome)
		if usados[modelo.Chave(e.Nome)] {
			comItens = append(comItens, e.Nome)
		} else {
			vazios = append(vazios, e.Nome)
		}
	}
	if len(base) > 0 {
		if err := varredura.ConferirRaiz(m.op.Raiz, m.identidade(), comItens); err != nil {
			return nil, err
		}
	}
	if len(vazios) == 0 {
		return nomes, nil
	}
	return nomes, varredura.PrepararRaiz(m.op.Raiz, m.identidade(), vazios)
}

// conferirExclusoes aplica a proteção contra exclusão em massa. pare diz que o plano não pode andar
// sem a pessoa decidir. Se ela já escolheu trazer de volta, o plano é refeito.
func (m *Motor) conferirExclusoes(plano *modelo.Plano, base []modelo.Base, v modelo.Varredura, remotos []modelo.Remoto, op decisao.Opcoes) (pare bool, err error) {
	m.trava.Lock()
	resposta, respondidas := m.resposta, m.respondidas
	m.resposta, m.respondidas = nil, nil
	m.trava.Unlock()

	if resposta != nil && *resposta {
		m.aprovadas = respondidas
	}
	if resposta != nil && !*resposta {
		ids := decisao.TrazerDeVolta(base, v, remotos, op)
		err := m.op.Estado.Transacao(func(tx estado.Tx) error {
			for _, id := range ids {
				if err := tx.EsquecerBase(id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
		fora := map[string]bool{}
		for _, id := range ids {
			fora[id] = true
		}
		base = slices.DeleteFunc(slices.Clone(base), func(b modelo.Base) bool { return fora[b.ID] })
		*plano = decisao.Decidir(base, v, remotos, op)
	}

	arquivos := 0
	for _, b := range base {
		if !b.Pasta {
			arquivos++
		}
	}
	n, demais := decisao.Exclusoes(*plano, arquivos)
	if !demais && !(m.sumiu && n > 0) {
		return false, nil
	}
	ids, novas := map[string]bool{}, false
	for _, a := range plano.Acoes {
		// Só arquivos, como na conta: a exclusão da pasta vazia costuma chegar depois da dos arquivos, e
		// perguntar de novo por ela não protegeria nada.
		if !a.Pasta && (a.Tipo == modelo.ExcluirLocal || a.Tipo == modelo.ExcluirRemoto) {
			ids[a.ID] = true
			novas = novas || !m.aprovadas[a.ID]
		}
	}
	if !novas {
		return false, nil
	}
	m.anotar("exclusões demais num ciclo; esperando a pessoa decidir")
	m.trava.Lock()
	defer m.trava.Unlock()
	if m.pausado {
		return true, nil
	}
	m.perguntadas = ids
	if s := m.status; s.Estado != modelo.AguardandoConfirmacao || s.Exclusoes != n {
		m.mostrar(modelo.Status{Estado: modelo.AguardandoConfirmacao, Exclusoes: n, Avisos: m.avisos, Ultima: s.Ultima})
	}
	return true, nil
}

// contarAvisos junta o que a pessoa precisa saber. errDepois pede outro ciclo em breve.
func (m *Motor) contarAvisos(v modelo.Varredura, plano modelo.Plano, r execucao.Resultado, nomes []string, base []modelo.Base) error {
	var avisos []modelo.Aviso
	avisado := map[string]bool{}
	avisar := func(c modelo.Caminho, motivo string) {
		if !avisado[modelo.Chave(c)] {
			avisado[modelo.Chave(c)] = true
			avisos = append(avisos, modelo.Aviso{Caminho: c, Motivo: motivo})
		}
	}
	for _, a := range append(slices.Clone(v.Avisos), plano.Avisos...) {
		avisar(a.Caminho, a.Motivo)
	}
	tem := map[string]bool{}
	for _, n := range nomes {
		tem[modelo.Chave(n)] = true
	}
	for _, b := range base {
		nome, _, _ := strings.Cut(b.Caminho, "/")
		if !tem[modelo.Chave(nome)] {
			avisar(nome, "esta conta não tem mais acesso a este espaço; os arquivos daqui ficaram como estavam")
		}
	}

	depois := false
	teimosos := map[string]int{}
	insistir := func(c modelo.Caminho, motivo string) {
		depois = true
		k := modelo.Chave(c)
		if teimosos[k] = m.teimosos[k] + 1; teimosos[k] > insistencia {
			avisar(c, motivo)
		}
	}
	for _, c := range v.Incertos {
		if !avisado[modelo.Chave(c)] {
			insistir(c, "está em uso ou mudando sem parar; continuo tentando")
		}
	}
	for _, p := range r.Puladas {
		if p.Passageira() {
			insistir(p.Acao.Caminho, "ainda não consegui sincronizar; continuo tentando ("+p.Err.Error()+")")
		} else {
			depois = true
			avisar(p.Acao.Caminho, p.Err.Error())
		}
	}
	m.teimosos, m.avisos = teimosos, avisos
	if depois {
		return errDepois
	}
	return nil
}
