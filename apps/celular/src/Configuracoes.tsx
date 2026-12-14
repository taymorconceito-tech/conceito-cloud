import { useState } from 'react';
import { Conexao } from './Conexao';
import { EscolherPasta } from './EscolherPasta';
import { Limpeza } from './Limpeza';
import { Permissoes } from './Permissoes';
import { ponte, type EstadoDoApp, type Quando } from './ponte';
import { Tela } from './Tela';

const QUANDO: Record<Quando, string> = {
  parado: 'Com o celular parado (tela apagada há 5 minutos)',
  carregando: 'Só carregando',
  sempre: 'A qualquer momento',
};

/** Tudo o que se configura no app. */
export function Configuracoes({
  estado,
  conta,
  fazer,
  erro,
  aoFechar,
}: {
  estado: EstadoDoApp;
  conta: NonNullable<EstadoDoApp['conta']>;
  fazer: (p: Promise<unknown>) => Promise<void>;
  erro: string;
  aoFechar: () => void;
}) {
  const [tela, setTela] = useState<'pasta' | 'conexao'>();
  const { regras } = estado;
  const voltar = () => {
    setTela(undefined);
    void fazer(Promise.resolve()); // mostra já o que mudou
  };

  if (tela === 'pasta') return <EscolherPasta aoFechar={voltar} />;
  if (tela === 'conexao') return <Conexao conta={conta} aoFechar={voltar} />;

  return (
    <Tela titulo="Configurações" aoVoltar={aoFechar}>
      <Permissoes permissoes={estado.permissoes} fazer={fazer} />

      <section className="cartao" aria-label="Pastas">
        <h3 className="font-semibold">Pastas enviadas</h3>
        {estado.pastas.length === 0 && <p className="text-suave">Nenhuma ainda.</p>}
        {estado.pastas.map((p) => (
          <div key={p.id} className="flex items-center justify-between gap-3">
            <div className="min-w-0">
              <p className="break-words">{p.caminho}</p>
              <p className="text-suave text-sm break-words">para {p.destino}</p>
            </div>
            <button
              className="botao-leve"
              aria-label={`Parar de enviar ${p.caminho}`}
              onClick={() => void fazer(ponte.esquecerPasta({ id: p.id }))}
            >
              Parar
            </button>
          </div>
        ))}
        <button
          className="botao-leve"
          disabled={!estado.permissoes.arquivos}
          onClick={() => setTela('pasta')}
        >
          Incluir pasta
        </button>
      </section>

      <section className="cartao" aria-label="Quando enviar">
        <h3 className="font-semibold">Quando enviar</h3>
        <label>
          Momento
          <select
            className="campo"
            value={regras.quando}
            onChange={(e) =>
              void fazer(ponte.definirRegras({ ...regras, quando: e.target.value as Quando }))
            }
          >
            {Object.entries(QUANDO).map(([valor, texto]) => (
              <option key={valor} value={valor}>
                {texto}
              </option>
            ))}
          </select>
        </label>
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            checked={regras.soWifi}
            onChange={(e) =>
              void fazer(ponte.definirRegras({ ...regras, soWifi: e.target.checked }))
            }
          />
          Só no Wi-Fi
        </label>
      </section>

      <Limpeza estado={estado} fazer={fazer} />

      <section className="cartao" aria-label="Conexão">
        <h3 className="font-semibold">Conexão com a nuvem</h3>
        <p className="break-all">
          {conta.modo === 'ssh' ? 'Por SSH' : 'Por https'}
          <span className="text-suave block text-sm">{conta.servidor}</span>
        </p>
        <button className="botao-leve" onClick={() => setTela('conexao')}>
          Mudar a conexão
        </button>
      </section>

      <section className="cartao" aria-label="Conta">
        <h3 className="font-semibold">Conta</h3>
        <p className="break-all">{conta.email}</p>
        <button className="botao-leve" onClick={() => void fazer(ponte.sair())}>
          Sair da conta
        </button>
      </section>
      {/* A página é comprida: o erro fica à vista onde a pessoa estiver. */}
      {erro && (
        <p
          role="alert"
          className="border-perigo bg-painel text-perigo sticky bottom-12 rounded-lg border p-3"
        >
          {erro}
        </p>
      )}
    </Tela>
  );
}
