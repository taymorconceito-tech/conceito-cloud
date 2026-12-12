package estado

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

const colunasBase = "id, caminho, pasta, etag, tamanho, mtime"

func lerBase(scan func(...any) error) (modelo.Base, error) {
	var b modelo.Base
	var mtime sql.NullInt64
	err := scan(&b.ID, &b.Caminho, &b.Pasta, &b.Etag, &b.Tamanho, &mtime)
	b.Mtime = lerMtime(mtime)
	return b, err
}

// Base devolve todos os itens, em ordem de caminho.
func (o operacoes) Base() ([]modelo.Base, error) {
	return consultar(o, lerBase, "SELECT "+colunasBase+" FROM base ORDER BY chave")
}

// ItemDaBase procura pelo ID.
func (o operacoes) ItemDaBase(id string) (b modelo.Base, achou bool, err error) {
	itens, err := consultar(o, lerBase, "SELECT "+colunasBase+" FROM base WHERE id = ?", id)
	if err != nil || len(itens) == 0 {
		return b, false, err
	}
	return itens[0], true, nil
}

// GravarBase cria ou atualiza o item de b.ID. Se outro ID ocupa o caminho, devolve
// ErrCaminhoOcupado sem mudar nada: quem chama decide se esquece o outro antes. Se uma pasta
// conhecida chega com outro caminho, o que está dentro vai junto, como em MoverBase.
func (o operacoes) GravarBase(b modelo.Base) error {
	if b.ID == "" {
		return errors.New("item sem ID")
	}
	if err := conferirCaminho(b.Caminho); err != nil {
		return err
	}
	if b.Pasta {
		antes, achou, err := o.ItemDaBase(b.ID)
		if err != nil {
			return err
		}
		if achou && antes.Caminho != b.Caminho {
			return o.atomico(func(o operacoes) error {
				if err := o.MoverBase(b.ID, b.Caminho); err != nil {
					return err
				}
				return o.gravarBase(b)
			})
		}
	}
	return o.gravarBase(b)
}

func (o operacoes) gravarBase(b modelo.Base) error {
	_, err := o.exec(`INSERT INTO base (id, chave, caminho, pasta, etag, tamanho, mtime) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET chave = excluded.chave, caminho = excluded.caminho, pasta = excluded.pasta,
			etag = excluded.etag, tamanho = excluded.tamanho, mtime = excluded.mtime`,
		b.ID, modelo.Chave(b.Caminho), b.Caminho, b.Pasta, b.Etag, b.Tamanho, gravarMtime(b.Mtime))
	if err != nil {
		return fmt.Errorf("%s: %w", b.Caminho, err)
	}
	return nil
}

// EsquecerBase tira só este item; o que estiver dentro de uma pasta fica. Repetir não é erro.
func (o operacoes) EsquecerBase(id string) error {
	_, err := o.exec("DELETE FROM base WHERE id = ?", id)
	return err
}

// MoverBase leva o item e, se for pasta, tudo o que está dentro. Se qualquer caminho novo já for
// de outro ID, devolve ErrCaminhoOcupado e nada muda.
func (o operacoes) MoverBase(id string, destino modelo.Caminho) error {
	if err := conferirCaminho(destino); err != nil {
		return err
	}
	return o.atomico(func(o operacoes) error {
		b, achou, err := o.ItemDaBase(id)
		if err != nil {
			return err
		}
		if !achou {
			return fmt.Errorf("%w: %s", ErrNaoEncontrado, id)
		}
		if b.Pasta && modelo.Dentro(destino, b.Caminho) {
			return fmt.Errorf("%s não cabe dentro de si mesma (%s)", b.Caminho, destino)
		}
		origem, nova := modelo.Chave(b.Caminho), modelo.Chave(destino)
		if _, err := o.exec("UPDATE base SET chave = ?, caminho = ? WHERE id = ?", nova, destino, id); err != nil {
			return fmt.Errorf("%s: %w", destino, err)
		}
		if !b.Pasta {
			return nil
		}
		// "0" vem logo depois de "/": o intervalo é tudo o que começa com "origem/", sem os
		// curingas de LIKE e sem confundir "a" com "ab". substr conta caracteres, e Chave não muda
		// quantos são.
		_, err = o.exec(`UPDATE base SET chave = ?1 || substr(chave, length(?2) + 1), caminho = ?3 || substr(caminho, length(?2) + 1)
			WHERE chave >= ?2 || '/' AND chave < ?2 || '0'`, nova, origem, destino)
		if err != nil {
			return fmt.Errorf("%s: %w", destino, err)
		}
		return nil
	})
}

// conferirCaminho barra o que não é item: vazio ou a pasta de um espaço.
func conferirCaminho(c modelo.Caminho) error {
	if i := strings.Index(c, "/"); i <= 0 || strings.HasSuffix(c, "/") {
		return fmt.Errorf("caminho inválido na base: %q", c)
	}
	return nil
}

// Envio é um envio pela metade, para continuar depois de reiniciar.
type Envio struct {
	Caminho modelo.Caminho
	// Endereco é o do envio no servidor (nuvem.Envio.Endereco).
	Endereco string
	// Hash, Tamanho e Mtime são os do arquivo local quando o envio começou. Só continue se ainda
	// forem os mesmos: senão o servidor juntaria pedaços de dois conteúdos.
	Hash    string
	Tamanho int64
	Mtime   time.Time
	// Esperada é a ETag combinada com o servidor na criação do envio.
	Esperada string
}

// GravarEnvio substitui o que houver no mesmo caminho.
func (o operacoes) GravarEnvio(e Envio) error {
	_, err := o.exec(`INSERT OR REPLACE INTO envios (chave, caminho, endereco, hash, esperada, tamanho, mtime) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		modelo.Chave(e.Caminho), e.Caminho, e.Endereco, e.Hash, e.Esperada, e.Tamanho, gravarMtime(e.Mtime))
	return err
}

// Envio devolve falso se não houver envio pela metade neste caminho.
func (o operacoes) Envio(c modelo.Caminho) (Envio, bool, error) {
	envios, err := consultar(o, func(scan func(...any) error) (Envio, error) {
		var e Envio
		var mtime sql.NullInt64
		err := scan(&e.Caminho, &e.Endereco, &e.Hash, &e.Esperada, &e.Tamanho, &mtime)
		e.Mtime = lerMtime(mtime)
		return e, err
	}, "SELECT caminho, endereco, hash, esperada, tamanho, mtime FROM envios WHERE chave = ?", modelo.Chave(c))
	if err != nil || len(envios) == 0 {
		return Envio{}, false, err
	}
	return envios[0], true, nil
}

func (o operacoes) ApagarEnvio(c modelo.Caminho) error {
	_, err := o.exec("DELETE FROM envios WHERE chave = ?", modelo.Chave(c))
	return err
}
