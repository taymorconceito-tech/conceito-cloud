// Package execucao aplica um plano (pacote decisao) no disco e na nuvem. Antes de cada ação confere
// de novo, dos dois lados, se tudo ainda está como o plano supôs. Se não estiver, pula a ação: o
// próximo ciclo decide outra vez. Nada é sobrescrito nem excluído sem essa conferência.
package execucao

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"conceito-cloud/sync/internal/espelho"
	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/nuvem"
	"conceito-cloud/sync/internal/varredura"
)

var (
	// ErrMudou: um dos lados já não está como o plano supôs. Não é falha.
	ErrMudou = errors.New("o item mudou desde a decisão")
	// errEstado marca falha do banco local: sem ele não dá para seguir.
	errEstado = errors.New("falha no estado local")
)

// envioLongo: só vale a pena guardar como continuar um envio a partir deste tamanho.
const envioLongo = 10 << 20

type Executor struct {
	// Raiz é o caminho absoluto da pasta sincronizada.
	Raiz   string
	Nuvem  *nuvem.Cliente
	Estado *estado.Estado
	// Paralelo é quantas transferências andam ao mesmo tempo; zero vale 4.
	Paralelo int
	// Progresso, se houver, recebe quantas ações faltam. Pode vir de várias goroutines.
	Progresso func(faltam int)

	antes func(modelo.Acao) // só nos testes: logo antes de cada ação
}

type Pulada struct {
	Acao modelo.Acao
	Err  error
}

// Passageira diz se tentar de novo deve bastar. As outras a pessoa precisa saber.
func (p Pulada) Passageira() bool {
	return errors.Is(p.Err, ErrMudou) || varredura.Passageiro(p.Err) || emUso(p.Err) || errors.Is(p.Err, estado.ErrCaminhoOcupado) ||
		errors.Is(p.Err, nuvem.ErrMudou) || nuvem.TemStatus(p.Err, 404, 409, 412, 423)
}

type Resultado struct {
	Feitas  int
	Puladas []Pulada
}

// Executar segue a ordem do plano; só transferências seguidas andam juntas. v é a varredura que
// deu origem ao plano. Só devolve erro quando não adianta seguir: cancelado, sem conexão, senha
// recusada ou estado local com defeito. O que já foi feito está registrado na base.
func (x *Executor) Executar(ctx context.Context, plano modelo.Plano, v modelo.Varredura) (Resultado, error) {
	nuvemAgora, err := espelho.Carregar(x.Estado)
	if err != nil {
		return Resultado{}, err
	}
	r := &rodada{Executor: x, nuvem: nuvemAgora, vistos: make(map[string]modelo.Local, len(v.Itens)), faltam: len(plano.Acoes)}
	for _, i := range v.Itens {
		r.vistos[modelo.Chave(i.Caminho)] = i
	}
	paralelo := x.Paralelo
	if paralelo <= 0 {
		paralelo = 4
	}
	for acoes := plano.Acoes; len(acoes) > 0; {
		n := juntas(acoes)
		if err := r.lote(ctx, acoes[:n], paralelo); err != nil {
			return r.Resultado, err
		}
		acoes = acoes[n:]
	}
	return r.Resultado, nil
}

// juntas conta as transferências iguais no começo, que não dependem uma da outra.
func juntas(acoes []modelo.Acao) int {
	tipo := acoes[0].Tipo
	if tipo != modelo.Baixar && tipo != modelo.Enviar {
		return 1
	}
	caminhos := map[string]bool{}
	for n, a := range acoes {
		if a.Tipo != tipo || caminhos[modelo.Chave(a.Caminho)] {
			return n
		}
		caminhos[modelo.Chave(a.Caminho)] = true
	}
	return len(acoes)
}

type rodada struct {
	*Executor
	nuvem *espelho.Arvore

	trava sync.Mutex
	// vistos é o que se sabe do disco: a varredura, mais o que esta rodada fez. Vale enquanto
	// tamanho e data forem os mesmos.
	vistos map[string]modelo.Local
	faltam int
	Resultado
}

func (r *rodada) lote(ctx context.Context, acoes []modelo.Acao, paralelo int) error {
	ctx, parar := context.WithCancelCause(ctx)
	defer parar(nil)
	fila := make(chan modelo.Acao)
	var grupo sync.WaitGroup
	for range min(paralelo, len(acoes)) {
		grupo.Go(func() {
			for a := range fila {
				if ctx.Err() != nil {
					continue
				}
				if r.antes != nil {
					r.antes(a)
				}
				err := r.executar(ctx, a)
				if ctx.Err() != nil && err != nil {
					continue
				}
				if fatal(err) {
					parar(err)
					continue
				}
				r.anotar(a, err)
			}
		})
	}
	for _, a := range acoes {
		fila <- a
	}
	close(fila)
	grupo.Wait()
	return context.Cause(ctx)
}

func fatal(err error) bool {
	return errors.Is(err, nuvem.ErrSemConexao) || errors.Is(err, errEstado) || nuvem.TemStatus(err, 401, 429)
}

func (r *rodada) anotar(a modelo.Acao, err error) {
	r.trava.Lock()
	r.faltam--
	faltam := r.faltam
	if err == nil {
		r.Feitas++
	} else {
		r.Puladas = append(r.Puladas, Pulada{a, err})
	}
	r.trava.Unlock()
	if r.Progresso != nil {
		r.Progresso(faltam)
	}
}

func mudou(f string, args ...any) error {
	return fmt.Errorf("%w: "+f, append([]any{ErrMudou}, args...)...)
}

func (r *rodada) executar(ctx context.Context, a modelo.Acao) error {
	switch a.Tipo {
	case modelo.CriarPastaLocal:
		return r.criarPastaLocal(a)
	case modelo.CriarPastaRemota:
		return r.criarPastaRemota(ctx, a)
	case modelo.Baixar:
		return r.baixar(ctx, a)
	case modelo.Enviar:
		return r.enviar(ctx, a)
	case modelo.MoverLocal, modelo.SepararConflito:
		return r.moverLocal(ctx, a)
	case modelo.MoverRemoto:
		return r.moverRemoto(ctx, a)
	case modelo.ExcluirLocal:
		return r.excluirLocal(ctx, a)
	case modelo.ExcluirRemoto:
		return r.excluirRemoto(ctx, a)
	case modelo.Registrar:
		return r.registrar(ctx, a)
	case modelo.Esquecer:
		return r.gravar(func(tx estado.Tx) error { return tx.EsquecerBase(a.ID) })
	}
	return fmt.Errorf("ação desconhecida: %q", a.Tipo)
}

// ---------- estado local ----------

// gravar faz tudo ou nada. Só ErrCaminhoOcupado é motivo para pular; o resto para a rodada.
func (r *rodada) gravar(f func(estado.Tx) error) error {
	err := r.Estado.Transacao(f)
	if err != nil && !errors.Is(err, estado.ErrCaminhoOcupado) {
		return fmt.Errorf("%w: %w", errEstado, err)
	}
	return err
}

var errEnsaio = errors.New("ensaio")

// ensaiar recusa antes de agir o que a base recusaria depois. Acontece quando uma ação anterior foi
// pulada: agir sem poder registrar deixaria a base mentindo.
func (r *rodada) ensaiar(f func(estado.Tx) error) error {
	err := r.gravar(func(tx estado.Tx) error {
		if err := f(tx); err != nil {
			return err
		}
		return errEnsaio
	})
	if errors.Is(err, errEnsaio) {
		return nil
	}
	return err
}

func (r *rodada) ensaiarEm(id string, c modelo.Caminho) error {
	if id == "" {
		id = "ensaio"
	}
	return r.ensaiar(func(tx estado.Tx) error { return tx.GravarBase(modelo.Base{ID: id, Caminho: c}) })
}

// moverBase ignora o item que a base não conhece.
func moverBase(tx estado.Tx, id string, destino modelo.Caminho) error {
	if err := tx.MoverBase(id, destino); !errors.Is(err, estado.ErrNaoEncontrado) {
		return err
	}
	return nil
}

func (r *rodada) itemDaBase(id string) (b modelo.Base, achou bool, err error) {
	err = r.gravar(func(tx estado.Tx) error {
		b, achou, err = tx.ItemDaBase(id)
		return err
	})
	return b, achou, err
}

func (r *rodada) visto(c modelo.Caminho) (modelo.Local, bool) {
	r.trava.Lock()
	defer r.trava.Unlock()
	l, ok := r.vistos[modelo.Chave(c)]
	return l, ok
}

func (r *rodada) ver(l modelo.Local) {
	r.trava.Lock()
	defer r.trava.Unlock()
	r.vistos[modelo.Chave(l.Caminho)] = l
}

func (r *rodada) esquecer(c modelo.Caminho) {
	r.trava.Lock()
	defer r.trava.Unlock()
	delete(r.vistos, modelo.Chave(c))
}

// semData faz a próxima varredura ler o arquivo: há programas que o mudam sem mudar tamanho nem data.
func (r *rodada) semData(id string) error {
	return r.gravar(func(tx estado.Tx) error {
		b, tem, err := tx.ItemDaBase(id)
		if err != nil || !tem {
			return err
		}
		b.Mtime = time.Time{}
		return tx.GravarBase(b)
	})
}

// ---------- conferências ----------

// naNuvem devolve o item se ele ainda está no caminho da ação, com o conteúdo esperado.
func (r *rodada) naNuvem(a modelo.Acao) (estado.ItemRemoto, error) {
	i, ok := r.nuvem.Item(a.ID)
	switch {
	case !ok:
		return i, mudou("a nuvem não tem mais o item")
	case modelo.Chave(r.nuvem.Caminho(a.ID)) != modelo.Chave(a.Caminho):
		return i, mudou("na nuvem, o item está em %q", r.nuvem.Caminho(a.ID))
	case i.Pasta != a.Pasta || i.Etag != a.Etag:
		return i, mudou("a nuvem tem outro conteúdo")
	}
	return i, nil
}

// arquivo confere o conteúdo de um arquivo daqui.
func (r *rodada) arquivo(ctx context.Context, c modelo.Caminho, hash string) (achado, modelo.Local, error) {
	l := modelo.Local{Caminho: c}
	p, existe, err := r.achar(c)
	switch {
	case err != nil:
		return p, l, err
	case !existe || !p.info.Mode().IsRegular():
		return p, l, mudou("o arquivo não está aqui")
	}
	if v, ok := r.visto(c); ok && !v.Pasta && v.Hash != "" && v.Tamanho == p.info.Size() && v.Mtime.Equal(p.info.ModTime()) {
		l.Hash = v.Hash
	} else if l.Hash, p.info, err = varredura.Conferir(ctx, p.abs); err != nil {
		return p, l, err
	}
	l.Tamanho, l.Mtime = p.info.Size(), p.info.ModTime()
	if l.Hash != hash {
		return p, l, mudou("o arquivo daqui tem outro conteúdo")
	}
	return p, l, nil
}

// pasta confere que há uma pasta comum aqui.
func (r *rodada) pasta(c modelo.Caminho) (achado, error) {
	p, existe, err := r.achar(c)
	if err == nil && (!existe || !varredura.EhPasta(p.info)) {
		err = mudou("a pasta não está aqui")
	}
	return p, err
}

// livre confere que não há nada neste lugar.
func (r *rodada) livre(c modelo.Caminho) (achado, error) {
	p, existe, err := r.achar(c)
	if err == nil && existe {
		err = mudou("já existe algo aqui com este nome")
	}
	return p, err
}

func baseDe(id string, l modelo.Local) modelo.Base {
	return modelo.Base{ID: id, Caminho: l.Caminho, Pasta: l.Pasta, Etag: l.Hash, Tamanho: l.Tamanho, Mtime: l.Mtime}
}

// ---------- ações ----------

func (r *rodada) criarPastaLocal(a modelo.Acao) error {
	if _, err := r.naNuvem(a); err != nil {
		return err
	}
	p, err := r.livre(a.Caminho)
	if err != nil {
		return err
	}
	if err := r.ensaiarEm(a.ID, a.Caminho); err != nil {
		return err
	}
	if err := os.Mkdir(p.abs, 0o755); err != nil {
		return err
	}
	l := modelo.Local{Caminho: a.Caminho, Pasta: true}
	r.ver(l)
	return r.gravar(func(tx estado.Tx) error { return tx.GravarBase(baseDe(a.ID, l)) })
}

func (r *rodada) criarPastaRemota(ctx context.Context, a modelo.Acao) error {
	if _, err := r.pasta(a.Caminho); err != nil {
		return err
	}
	onde, err := r.lugarNovo(a.Caminho)
	if err != nil {
		return err
	}
	if err := r.ensaiarEm("", a.Caminho); err != nil {
		return err
	}
	i, err := r.Nuvem.CriarPasta(ctx, onde, modelo.Nome(a.Caminho))
	if err != nil {
		return err
	}
	novo := espelho.Converter(i, onde.EspacoID)
	r.nuvem.Por(novo)
	return r.gravar(func(tx estado.Tx) error {
		return errors.Join(tx.GravarRemoto(novo), tx.SubstituirConteudo(novo.ID, nil),
			tx.GravarBase(modelo.Base{ID: novo.ID, Caminho: a.Caminho, Pasta: true}))
	})
}

// lugarNovo acha a pasta da nuvem onde c vai ser criado.
func (r *rodada) lugarNovo(c modelo.Caminho) (nuvem.Local, error) {
	onde, ok := r.nuvem.Pasta(modelo.Pai(c))
	if !ok {
		return onde, mudou("a pasta de destino não está na nuvem")
	}
	if r.nuvem.Filho(onde, modelo.Nome(c)) != "" {
		return onde, mudou("já existe algo na nuvem com este nome")
	}
	return onde, nil
}

func (r *rodada) baixar(ctx context.Context, a modelo.Acao) error {
	i, err := r.naNuvem(a)
	if err != nil {
		return err
	}
	// Conferido antes, para não baixar à toa, e de novo logo antes da troca.
	conferir := func() (achado, error) {
		if a.Hash == "" {
			return r.livre(a.Caminho)
		}
		p, _, err := r.arquivo(ctx, a.Caminho, a.Hash)
		if err == nil && (p.nome != modelo.Nome(a.Caminho) || i.Nome != modelo.Nome(a.Caminho)) {
			err = mudou("o nome ainda difere em maiúsculas")
		}
		return p, err
	}
	if _, err := conferir(); err != nil {
		return err
	}
	if err := r.ensaiarEm(a.ID, a.Caminho); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(r.Raiz, modelo.PrefixoInterno+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	b, err := r.Nuvem.Baixar(ctx, a.ID, tmp)
	if err != nil {
		return err
	}
	if b.Etag != a.Etag {
		return mudou("a nuvem tem outro conteúdo")
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if i.Mtime.IsZero() {
		i.Mtime = time.Now()
	}
	if err := os.Chtimes(tmp.Name(), i.Mtime, i.Mtime); err != nil {
		return err
	}
	// Lida do arquivo: cada disco arredonda a data à sua maneira.
	info, err := os.Lstat(tmp.Name())
	if err != nil {
		return err
	}
	if a.Hash != "" {
		r.esquecer(a.Caminho) // o que vai ser substituído é lido de novo, e não só pela data
	}
	p, err := conferir()
	if err != nil {
		if a.Hash != "" && errors.Is(err, ErrMudou) {
			err = errors.Join(err, r.semData(a.ID))
		}
		return err
	}
	if a.Hash == "" {
		err = moverSemTrocar(tmp.Name(), p.abs)
	} else {
		err = trocar(tmp.Name(), p.abs)
	}
	if err != nil {
		return err
	}
	l := modelo.Local{Caminho: a.Caminho, Hash: b.Etag, Tamanho: info.Size(), Mtime: info.ModTime()}
	r.ver(l)
	return r.gravar(func(tx estado.Tx) error { return tx.GravarBase(baseDe(a.ID, l)) })
}

func (r *rodada) enviar(ctx context.Context, a modelo.Acao) error {
	p, l, err := r.arquivo(ctx, a.Caminho, a.Hash)
	if err != nil {
		return err
	}
	e := nuvem.Envio{Nome: modelo.Nome(a.Caminho), Tamanho: l.Tamanho, Mtime: l.Mtime, Esperada: a.Etag}
	if a.Etag == "" {
		if e.Destino, err = r.lugarNovo(a.Caminho); err != nil {
			return err
		}
	} else {
		i, err := r.naNuvem(a)
		if err != nil {
			return err
		}
		if p.nome != e.Nome || i.Nome != e.Nome {
			return mudou("o nome ainda difere em maiúsculas")
		}
		e.Destino = nuvem.Local{EspacoID: i.EspacoID, PastaID: i.PaiID}
	}
	if err := r.ensaiarEm(a.ID, a.Caminho); err != nil {
		return err
	}

	f, err := varredura.Abrir(p.abs)
	if err != nil {
		return err
	}
	defer f.Close()
	if aberto, err := f.Stat(); err != nil || !aberto.ModTime().Equal(l.Mtime) || aberto.Size() != l.Tamanho {
		return errors.Join(err, mudou("o arquivo está sendo alterado"))
	}
	longo := l.Tamanho >= envioLongo
	if longo {
		var metade estado.Envio
		var tem bool
		err := r.gravar(func(tx estado.Tx) (err error) {
			metade, tem, err = tx.Envio(a.Caminho)
			return err
		})
		if err != nil {
			return err
		}
		if tem && metade.Hash == a.Hash && metade.Tamanho == l.Tamanho && metade.Mtime.Equal(l.Mtime) && metade.Esperada == a.Etag {
			e.Endereco = metade.Endereco
		}
		e.AoCriar = func(endereco string) {
			// Se falhar, o envio segue; só não dá para continuá-lo depois de reiniciar.
			_ = r.Estado.GravarEnvio(estado.Envio{Caminho: a.Caminho, Endereco: endereco, Hash: a.Hash, Tamanho: l.Tamanho, Mtime: l.Mtime, Esperada: a.Etag})
		}
	}
	feito, err := r.Nuvem.Enviar(ctx, f, e)
	if longo && !errors.Is(err, nuvem.ErrSemConexao) && ctx.Err() == nil {
		if err := r.gravar(func(tx estado.Tx) error { return tx.ApagarEnvio(a.Caminho) }); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	novo := estado.ItemRemoto{ID: feito.ItemID, EspacoID: e.Destino.EspacoID, PaiID: e.Destino.PastaID, Nome: e.Nome,
		Tamanho: l.Tamanho, Etag: feito.Etag, Mtime: l.Mtime}
	r.nuvem.Por(novo)
	base := baseDe(feito.ItemID, l)
	if feito.Etag != l.Hash {
		// O arquivo mudou durante a leitura, e o que subiu é nosso, mas de um conteúdo que talvez nem
		// tenha existido. A base fica com ele e sem data: a próxima varredura lê o arquivo de novo e o
		// envia por cima, em vez de ver um conflito.
		base.Etag, base.Mtime = feito.Etag, time.Time{}
	} else {
		r.ver(l)
	}
	return r.gravar(func(tx estado.Tx) error {
		if a.ID != "" && a.ID != feito.ItemID { // o item foi recriado na nuvem com a mesma ETag
			if err := errors.Join(tx.EsquecerBase(a.ID), tx.RemoverRemoto(a.ID)); err != nil {
				return err
			}
		}
		return errors.Join(tx.GravarRemoto(novo), tx.GravarBase(base))
	})
}

func (r *rodada) moverLocal(ctx context.Context, a modelo.Acao) error {
	var p achado
	var l modelo.Local
	var err error
	if a.Pasta {
		p, err = r.pasta(a.Caminho)
		l.Pasta = true
	} else {
		p, l, err = r.arquivo(ctx, a.Caminho, a.Hash)
	}
	if err != nil {
		return err
	}
	destino, existe, err := r.achar(a.Destino)
	if err != nil {
		return err
	}
	// Só mudar maiúsculas encontra o próprio item, se o disco não as diferencia.
	mesmo := existe && os.SameFile(p.info, destino.info) && modelo.Chave(a.Caminho) == modelo.Chave(a.Destino)
	if existe && !mesmo {
		return mudou("já existe algo aqui com este nome")
	}
	if mesmo {
		destino.abs = filepath.Join(filepath.Dir(destino.abs), modelo.Nome(a.Destino)) // achar deu o nome antigo
	}
	registrar := func(tx estado.Tx) error { return moverBase(tx, a.ID, a.Destino) }
	if a.Tipo == modelo.SepararConflito {
		registrar = func(estado.Tx) error { return nil }
	}
	if err := r.ensaiar(registrar); err != nil {
		return err
	}
	if err := moverSemTrocar(p.abs, destino.abs); err != nil {
		return err
	}
	l.Caminho = a.Destino
	r.ver(l)
	return r.gravar(registrar)
}

func (r *rodada) moverRemoto(ctx context.Context, a modelo.Acao) error {
	i, err := r.naNuvem(a)
	if err != nil {
		return err
	}
	onde, ok := r.nuvem.Pasta(modelo.Pai(a.Destino))
	if !ok {
		return mudou("a pasta de destino não está na nuvem")
	}
	nome := modelo.Nome(a.Destino)
	if o := r.nuvem.Filho(onde, nome); o != "" && o != a.ID {
		return mudou("já existe algo na nuvem com este nome")
	}
	if err := r.ensaiar(func(tx estado.Tx) error { return moverBase(tx, a.ID, a.Destino) }); err != nil {
		return err
	}
	// A API não tem condição para mover: pergunta antes se alguém já levou o item a outro lugar.
	agora, err := r.Nuvem.Item(ctx, a.ID)
	if err != nil {
		return err
	}
	if c := espelho.Converter(agora, i.EspacoID); c.PaiID != i.PaiID || c.Nome != i.Nome || c.Etag != i.Etag {
		return mudou("o item acabou de mudar na nuvem")
	}
	movido, err := r.Nuvem.Mover(ctx, a.ID, onde, nome)
	if err != nil {
		return err
	}
	novo := espelho.Converter(movido, onde.EspacoID)
	r.nuvem.Por(novo)
	return r.gravar(func(tx estado.Tx) error {
		return errors.Join(tx.GravarRemoto(novo), moverBase(tx, a.ID, a.Destino))
	})
}

// semBase tira o item da base, age e, se a ação falhar, o devolve. Se o programa morrer no meio, o
// pior caso é o item voltar: com a base intacta, ele pareceria excluído do outro lado também.
func (r *rodada) semBase(id string, agir func() error) error {
	b, tinha, err := r.itemDaBase(id)
	if err != nil {
		return err
	}
	if !tinha {
		return mudou("o item não está mais na base")
	}
	if err := r.gravar(func(tx estado.Tx) error { return tx.EsquecerBase(id) }); err != nil {
		return err
	}
	if err := agir(); err != nil {
		return errors.Join(err, r.gravar(func(tx estado.Tx) error { return tx.GravarBase(b) }))
	}
	return nil
}

func (r *rodada) excluirLocal(ctx context.Context, a modelo.Acao) error {
	var p achado
	var err error
	if a.Pasta {
		if p, err = r.pasta(a.Caminho); err == nil {
			err = soIgnorados(p.abs)
		}
	} else {
		p, _, err = r.arquivo(ctx, a.Caminho, a.Hash)
	}
	if err != nil {
		return err
	}
	return r.semBase(a.ID, func() error { return descartar(r.Raiz, p.abs) })
}

func (r *rodada) excluirRemoto(ctx context.Context, a modelo.Acao) error {
	if _, err := r.naNuvem(a); err != nil {
		return err
	}
	b, tinha, err := r.itemDaBase(a.ID)
	if err != nil {
		return err
	}
	if tinha {
		// O que voltou depois da varredura não foi excluído. O que ela viu ali é outro item.
		_, existe, err := r.achar(b.Caminho)
		if _, visto := r.visto(b.Caminho); existe && !visto || err != nil && !errors.Is(err, ErrMudou) {
			return errors.Join(err, mudou("o item voltou a existir aqui"))
		}
	}
	if a.Pasta {
		i, _ := r.nuvem.Item(a.ID)
		dentro, err := r.Nuvem.Listar(ctx, nuvem.Local{EspacoID: i.EspacoID, PastaID: a.ID})
		if err != nil && !nuvem.TemStatus(err, 404) {
			return err
		}
		for _, f := range dentro {
			if !modelo.Ignorado(f.Nome) {
				return mudou("a pasta da nuvem não está vazia")
			}
		}
	}
	err = r.semBase(a.ID, func() error {
		err := r.Nuvem.Excluir(ctx, a.ID, a.Etag)
		if nuvem.TemStatus(err, 404) {
			return nil // já foi
		}
		return err
	})
	if err != nil {
		return err
	}
	r.nuvem.Tirar(a.ID)
	return r.gravar(func(tx estado.Tx) error { return tx.RemoverRemoto(a.ID) })
}

func (r *rodada) registrar(ctx context.Context, a modelo.Acao) error {
	if _, err := r.naNuvem(a); err != nil {
		return err
	}
	l := modelo.Local{Caminho: a.Caminho, Pasta: true}
	var err error
	if a.Pasta {
		_, err = r.pasta(a.Caminho)
	} else {
		_, l, err = r.arquivo(ctx, a.Caminho, a.Etag)
	}
	if err != nil {
		return err
	}
	return r.gravar(func(tx estado.Tx) error { return tx.GravarBase(baseDe(a.ID, l)) })
}
