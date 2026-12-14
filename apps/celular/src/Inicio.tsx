import { useState } from 'react';
import { EscolherPasta } from './EscolherPasta';
import { Historico } from './Historico';
import { Limpeza } from './Limpeza';
import { comoErro, ponte, type EstadoDoApp, type Permissao, type Quando } from './ponte';

const PERMISSOES: Record<Permissao, { nome: string; motivo: string }> = {
  arquivos: {
    nome: 'Acesso aos arquivos',
    motivo: 'Para ler as pastas que você escolher. Só apaga algo nelas se você ligar a limpeza.',
  },
  localizacao: {
    nome: 'Localização nas fotos',
    motivo: 'Sem isto, o Android tira da cópia o lugar em que a foto foi feita.',
  },
  bateria: {
    nome: 'Funcionar com a tela apagada',
    motivo: 'Sem isto, a economia de bateria interrompe o envio.',
  },
  avisos: { nome: 'Avisos', motivo: 'Para avisar se o envio parar.' },
};

const QUANDO: Record<Quando, string> = {
  parado: 'Com o celular parado (tela apagada há 5 minutos)',
  carregando: 'Só carregando',
  sempre: 'A qualquer momento',
};

export function Inicio({
  estado,
  atualizar,
}: {
  estado: EstadoDoApp;
  atualizar: () => Promise<void>;
}) {
  const [tela, setTela] = useState<'inicio' | 'pasta' | 'historico'>('inicio');
  const [erro, setErro] = useState('');
  const [perguntar, setPerguntar] = useState(false);
  const { regras, permissoes, andamento } = estado;
  const faltam = (Object.keys(PERMISSOES) as Permissao[]).filter((p) => !permissoes[p]);

  const fazer = (p: Promise<unknown>) =>
    p.then(
      () => {
        setErro('');
        return atualizar();
      },
      (e) => setErro(comoErro(e).message),
    );
  const voltar = () => {
    setTela('inicio');
    void atualizar();
  };
  const enviar = (dadosMoveis: boolean) => {
    setPerguntar(false);
    void fazer(ponte.enviarAgora({ dadosMoveis }));
  };

  if (tela === 'pasta') return <EscolherPasta aoFechar={voltar} />;
  if (tela === 'historico') return <Historico aoFechar={voltar} />;

  return (
    <>
      {erro && (
        <p role="alert" className="text-perigo">
          {erro}
        </p>
      )}

      {faltam.length > 0 && (
        <section className="cartao" aria-label="Permissões">
          <h2 className="font-semibold">Falta permitir</h2>
          {faltam.map((p) => (
            <div key={p} className="flex items-center justify-between gap-3">
              <div>
                <p>{PERMISSOES[p].nome}</p>
                <p className="text-suave text-sm">{PERMISSOES[p].motivo}</p>
              </div>
              <button
                className="botao-leve"
                aria-label={`Permitir: ${PERMISSOES[p].nome}`}
                onClick={() => void fazer(ponte.pedirPermissao({ qual: p }))}
              >
                Permitir
              </button>
            </div>
          ))}
        </section>
      )}

      <section className="cartao" aria-label="Envio">
        <p>
          <strong>{estado.enviados + estado.liberados}</strong> na nuvem,{' '}
          <strong>{estado.pendentes}</strong> na fila
          {estado.erros > 0 && (
            <>
              , <strong className="text-perigo">{estado.erros}</strong> com erro
            </>
          )}
        </p>
        {andamento ? (
          <div>
            <p className="text-sm break-all">
              {andamento.nome} (faltam {andamento.faltam})
            </p>
            <progress
              className="w-full"
              aria-label="Envio do arquivo"
              max={Math.max(andamento.total, 1)}
              value={andamento.feito}
            />
          </div>
        ) : (
          estado.situacao && (
            <p className="text-suave text-sm">
              {estado.situacao}
              {estado.situacaoEm && ` (${new Date(estado.situacaoEm).toLocaleString('pt-BR')})`}
            </p>
          )
        )}
        {perguntar ? (
          <div className="flex flex-col gap-2">
            <p>Você está sem Wi-Fi. Enviar usando os dados do celular?</p>
            <button className="botao" onClick={() => enviar(true)}>
              Usar dados do celular
            </button>
            <button className="botao-leve" onClick={() => setPerguntar(false)}>
              Esperar o Wi-Fi
            </button>
          </div>
        ) : (
          <button
            className="botao"
            disabled={estado.pastas.length === 0 || !permissoes.arquivos}
            onClick={() => (estado.wifi ? enviar(false) : setPerguntar(true))}
          >
            Enviar agora
          </button>
        )}
        <button className="botao-leve" onClick={() => setTela('historico')}>
          Ver enviados e erros
        </button>
      </section>

      <section className="cartao" aria-label="Pastas">
        <h2 className="font-semibold">Pastas enviadas</h2>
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
          disabled={!permissoes.arquivos}
          onClick={() => setTela('pasta')}
        >
          Incluir pasta
        </button>
      </section>

      <section className="cartao" aria-label="Regras">
        <label>
          Quando enviar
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

      <section className="cartao" aria-label="Conta">
        <p className="break-all">
          {estado.conta?.email}
          <span className="text-suave block text-sm">{estado.conta?.servidor}</span>
        </p>
        <button className="botao-leve" onClick={() => void fazer(ponte.sair())}>
          Sair
        </button>
      </section>
    </>
  );
}
