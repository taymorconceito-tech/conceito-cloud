// Package estado guarda em SQLite o que o programa sabe entre execuções: a base da comparação de
// três pontas, a árvore conhecida da nuvem, a posição no registro de mudanças e os envios pela
// metade (ADR 0006). Nada aqui toca nos arquivos da pessoa nem na rede.
package estado

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"modernc.org/sqlite"
)

var (
	// ErrCorrompido: o arquivo não é legível como a nossa base. Nada é apagado. Quem chama pode
	// guardá-lo com outro nome e começar do zero: com a base vazia nada parece excluído, e os dois
	// lados são só conferidos de novo.
	ErrCorrompido = errors.New("o estado local está corrompido")
	// ErrVersaoNova: a base é de um programa mais novo que este.
	ErrVersaoNova = errors.New("o estado local foi criado por uma versão mais nova do programa")
	// ErrOutraConta: a base é de outra conta ou pasta. Usá-la faria tudo parecer excluído.
	ErrOutraConta = errors.New("o estado local é de outra conta ou de outra pasta")
	// ErrCaminhoOcupado: outro ID já está neste caminho da base. Nada foi gravado.
	ErrCaminhoOcupado = errors.New("o caminho já é de outro item na base")
	// ErrNaoEncontrado: o ID não está na base.
	ErrNaoEncontrado = errors.New("o item não está na base")
	// ErrArvoreRemota: a árvore guardada da nuvem não fecha (órfão, ciclo, nome repetido, espaço
	// desconhecido) ou tem partes ainda não listadas. Quem chama deve listar o que PorListar disser
	// e, se não bastar, refazer a listagem completa. Nunca agir com o que tem.
	ErrArvoreRemota = errors.New("a árvore guardada da nuvem está inconsistente")
)

// migracoes[i] leva o esquema da versão i para a i+1. Só acrescente; nunca mude as antigas.
var migracoes = []string{`
CREATE TABLE geral (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	servidor TEXT, usuario TEXT, pasta TEXT,
	posicao INTEGER
) STRICT;
INSERT INTO geral (id) VALUES (1);

CREATE TABLE base (
	id TEXT PRIMARY KEY,
	chave TEXT NOT NULL UNIQUE,
	caminho TEXT NOT NULL,
	pasta INTEGER NOT NULL,
	etag TEXT NOT NULL,
	tamanho INTEGER NOT NULL,
	mtime INTEGER
) STRICT;

CREATE TABLE espacos (
	id TEXT PRIMARY KEY,
	nome TEXT NOT NULL,
	tipo TEXT NOT NULL,
	listado INTEGER NOT NULL DEFAULT 0
) STRICT;

-- pai não é chave estrangeira: um órfão precisa ser percebido na leitura, não recusado na escrita,
-- porque a ordem de chegada das mudanças não garante o pai antes do filho.
-- listado: falso só na pasta de que ainda não se sabe o conteúdo.
CREATE TABLE remotos (
	id TEXT PRIMARY KEY,
	espaco TEXT NOT NULL REFERENCES espacos (id) ON DELETE CASCADE,
	pai TEXT NOT NULL,
	nome TEXT NOT NULL,
	pasta INTEGER NOT NULL,
	tamanho INTEGER NOT NULL,
	etag TEXT NOT NULL,
	mtime INTEGER,
	listado INTEGER NOT NULL
) STRICT;
CREATE INDEX remotos_pai ON remotos (pai);
CREATE INDEX remotos_espaco ON remotos (espaco);

CREATE TABLE envios (
	chave TEXT PRIMARY KEY,
	caminho TEXT NOT NULL,
	endereco TEXT NOT NULL,
	hash TEXT NOT NULL,
	esperada TEXT NOT NULL,
	tamanho INTEGER NOT NULL,
	mtime INTEGER
) STRICT;
`, `
ALTER TABLE geral ADD COLUMN geracao TEXT NOT NULL DEFAULT '';
`}

// Estado pode ser usado por várias goroutines. Cada método é atômico; para juntar vários, use
// Transacao.
type Estado struct {
	operacoes
	db *sql.DB
}

// Tx tem os mesmos métodos de Estado, todos dentro de uma transação só.
type Tx struct{ operacoes }

// Abrir cria o arquivo se não existir. Chame Vincular antes de usar o resto.
func Abrir(caminho string) (*Estado, error) {
	abs, err := filepath.Abs(caminho)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, err
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/x vira file:///C:/x
	}
	// Os pragmas vão no endereço porque valem por conexão, e o database/sql abre várias.
	// immediate: quem vai escrever espera a vez no começo, em vez de falhar no meio.
	endereco := url.URL{Scheme: "file", Path: p, RawQuery: url.Values{
		"_pragma": {"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}.Encode()}
	db, err := sql.Open("sqlite", endereco.String())
	if err != nil {
		return nil, err
	}
	e := &Estado{operacoes{q: db, db: db}, db}
	if err := e.preparar(); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", abs, err)
	}
	return e, nil
}

// Fechar junta o WAL ao arquivo principal.
func (e *Estado) Fechar() error { return e.db.Close() }

func (e *Estado) preparar() error {
	var laudo string
	if err := e.db.QueryRow("PRAGMA integrity_check(1)").Scan(&laudo); err != nil {
		return traduzir(err)
	}
	if laudo != "ok" {
		return fmt.Errorf("%w: %s", ErrCorrompido, laudo)
	}
	return e.atomico(func(o operacoes) error {
		var versao, tabelas int
		err := o.q.QueryRow("SELECT (SELECT user_version FROM pragma_user_version), (SELECT count(*) FROM sqlite_schema)").Scan(&versao, &tabelas)
		switch {
		case err != nil:
			return traduzir(err)
		case versao > len(migracoes):
			return fmt.Errorf("%w (versão %d; esta conhece até a %d)", ErrVersaoNova, versao, len(migracoes))
		case versao < 0 || versao == 0 && tabelas > 0:
			return fmt.Errorf("%w: o arquivo é de outro programa", ErrCorrompido)
		}
		for ; versao < len(migracoes); versao++ {
			if _, err := o.exec(migracoes[versao] + fmt.Sprintf("; PRAGMA user_version = %d", versao+1)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Transacao grava tudo o que f fizer, ou nada. É assim que um lote de mudanças da nuvem e a nova
// posição andam juntos. Dentro de f, use só tx: gravar por Estado esperaria a própria transação.
// Se um método de tx falhar por disco ou banco, f deve devolver o erro.
func (e *Estado) Transacao(f func(tx Tx) error) error {
	return e.atomico(func(o operacoes) error { return f(Tx{o}) })
}

// Conta diz de quem é a base.
type Conta struct {
	Servidor, Usuario string
	// Pasta é o caminho absoluto da pasta sincronizada.
	Pasta string
}

func (c Conta) igual(d Conta) bool {
	a, b := filepath.Clean(c.Pasta), filepath.Clean(d.Pasta)
	if runtime.GOOS == "windows" {
		a, b = strings.ToLower(a), strings.ToLower(b)
	}
	return a == b && strings.EqualFold(c.Servidor, d.Servidor) && strings.EqualFold(c.Usuario, d.Usuario)
}

// Vincular anota a conta numa base nova e confere nas seguintes: se for outra, ErrOutraConta.
func (e *Estado) Vincular(c Conta) error {
	if c.Servidor == "" || c.Usuario == "" || c.Pasta == "" {
		return errors.New("conta incompleta")
	}
	return e.atomico(func(o operacoes) error {
		var servidor, usuario, pasta sql.NullString
		if err := o.q.QueryRow("SELECT servidor, usuario, pasta FROM geral").Scan(&servidor, &usuario, &pasta); err != nil {
			return traduzir(err)
		}
		if !servidor.Valid {
			_, err := o.exec("UPDATE geral SET servidor = ?, usuario = ?, pasta = ?", c.Servidor, c.Usuario, c.Pasta)
			return err
		}
		if dona := (Conta{servidor.String, usuario.String, pasta.String}); !dona.igual(c) {
			return fmt.Errorf("%w: %s em %s, pasta %s", ErrOutraConta, dona.Usuario, dona.Servidor, dona.Pasta)
		}
		return nil
	})
}

// operacoes são os métodos comuns a Estado e Tx.
type operacoes struct {
	q interface {
		Exec(string, ...any) (sql.Result, error)
		Query(string, ...any) (*sql.Rows, error)
		QueryRow(string, ...any) *sql.Row
	}
	// db é nulo dentro de uma transação.
	db *sql.DB
}

// atomico abre uma transação ou, já dentro de uma, um ponto de retorno: se a operação falhar e
// quem chamou seguir em frente, não fica metade dela.
func (o operacoes) atomico(f func(operacoes) error) error {
	if o.db == nil {
		if _, err := o.exec("SAVEPOINT op"); err != nil {
			return err
		}
		if err := f(o); err != nil {
			_, e := o.exec("ROLLBACK TO op; RELEASE op")
			return errors.Join(err, e)
		}
		_, err := o.exec("RELEASE op")
		return err
	}
	tx, err := o.db.Begin()
	if err != nil {
		return traduzir(err)
	}
	defer tx.Rollback()
	if err := f(operacoes{q: tx}); err != nil {
		return err
	}
	return traduzir(tx.Commit())
}

func (o operacoes) exec(comando string, args ...any) (int64, error) {
	r, err := o.q.Exec(comando, args...)
	if err != nil {
		return 0, traduzir(err)
	}
	return r.RowsAffected()
}

// consultar lê todas as linhas; ler recebe o Scan de cada uma.
func consultar[T any](o operacoes, ler func(scan func(...any) error) (T, error), consulta string, args ...any) ([]T, error) {
	linhas, err := o.q.Query(consulta, args...)
	if err != nil {
		return nil, traduzir(err)
	}
	defer linhas.Close()
	var todas []T
	for linhas.Next() {
		t, err := ler(linhas.Scan)
		if err != nil {
			return nil, traduzir(err)
		}
		todas = append(todas, t)
	}
	// Sem isto, uma leitura interrompida pareceria uma lista menor: itens "excluídos".
	if err := linhas.Err(); err != nil {
		return nil, traduzir(err)
	}
	return todas, nil
}

// traduzir dá nome aos erros do SQLite que exigem uma reação própria.
func traduzir(err error) error {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case e.Code()&0xff == 11, e.Code()&0xff == 26: // SQLITE_CORRUPT, SQLITE_NOTADB
		return fmt.Errorf("%w: %w", ErrCorrompido, err)
	case e.Code() == 2067: // SQLITE_CONSTRAINT_UNIQUE: só base.chave
		return fmt.Errorf("%w: %w", ErrCaminhoOcupado, err)
	case e.Code() == 787: // SQLITE_CONSTRAINT_FOREIGNKEY: só remotos.espaco
		return fmt.Errorf("%w: espaço desconhecido: %w", ErrArvoreRemota, err)
	}
	return err
}

// gravarMtime usa nulo para "sem data" (pastas): time.Time{} não cabe em nanossegundos.
func gravarMtime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixNano()
}

func lerMtime(n sql.NullInt64) time.Time {
	if !n.Valid {
		return time.Time{}
	}
	return time.Unix(0, n.Int64)
}
