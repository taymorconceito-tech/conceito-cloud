import { useEffect, useRef, useState } from 'react';
import { Dialogo } from '../../web/src/comum/Dialogo';
import { Conexao } from './Conexao';
import { EscolherPasta } from './EscolherPasta';
import { Mais, Pasta, Pessoa, Sair, Servidor, Wifi } from './Icones';
import { Limpeza } from './Limpeza';
import { Grupo, Linha, LinhaBotao, LinhaChave } from './Lista';
import { Permissoes } from './Permissoes';
import { ponte, type EstadoDoApp, type PastaEnviada, type Quando } from './ponte';
import { Tela } from './Tela';

const QUANDO: Record<Quando, { nome: string; detalhe: string }> = {
  parado: { nome: 'Com o celular parado', detalhe: 'Tela apagada há 5 minutos' },
  carregando: { nome: 'Só carregando', detalhe: 'Enquanto estiver na tomada' },
  sempre: { nome: 'A qualquer momento', detalhe: 'Mesmo com você usando o celular' },
};
const nomeDaPasta = (p: PastaEnviada) => p.caminho.split('/').pop()!;

const CONEXAO = {
  tailscale: 'Pelo Tailscale',
  ssh: 'Por SSH',
  https: 'Por endereço https',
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
  const [parar, setParar] = useState<PastaEnviada>();
  const [sair, setSair] = useState(false);
  const rolagem = useRef(0);
  const { regras, permissoes } = estado;

  const abrir = (nova: 'pasta' | 'conexao') => {
    rolagem.current = window.scrollY;
    setTela(nova);
  };
  const voltar = () => {
    setTela(undefined);
    void fazer(Promise.resolve()); // mostra já o que mudou
  };
  // Depois de a Tela rolar para o alto: quem volta reencontra a página onde a deixou.
  useEffect(() => {
    if (!tela) window.scrollTo(0, rolagem.current);
  }, [tela]);

  if (tela === 'pasta') return <EscolherPasta aoFechar={voltar} />;
  if (tela === 'conexao') return <Conexao conta={conta} aoFechar={voltar} />;

  return (
    <Tela titulo="Configurações" aoVoltar={aoFechar}>
      <Permissoes permissoes={permissoes} fazer={fazer} />

      <Grupo titulo="Pastas enviadas">
        {estado.pastas.map((p) => (
          <Linha
            key={p.id}
            icone={<Pasta />}
            titulo={nomeDaPasta(p)}
            detalhe={`Vai para ${p.destino}`}
          >
            <button
              className="botao-leve shrink-0"
              aria-label={`Parar de enviar ${p.caminho}`}
              onClick={() => setParar(p)}
            >
              Parar
            </button>
          </Linha>
        ))}
        <LinhaBotao
          icone={<Mais />}
          titulo="Incluir pasta"
          detalhe={
            !permissoes.arquivos
              ? 'Antes, permita o acesso aos arquivos'
              : estado.pastas.length === 0
                ? 'Nenhuma pasta é enviada ainda'
                : undefined
          }
          disabled={!permissoes.arquivos}
          aoTocar={() => abrir('pasta')}
          abre
        />
      </Grupo>

      <Grupo titulo="Quando enviar">
        {(Object.keys(QUANDO) as Quando[]).map((q) => (
          <label key={q} className="linha linha-toque">
            <input
              type="radio"
              name="quando"
              className="accent-marca m-0.5 size-5 shrink-0"
              aria-label={QUANDO[q].nome}
              aria-describedby={`quando-${q}`}
              checked={regras.quando === q}
              onChange={() => void fazer(ponte.definirRegras({ ...regras, quando: q }))}
            />
            <span>
              <span className="block">{QUANDO[q].nome}</span>
              <span id={`quando-${q}`} className="text-suave block text-sm">
                {QUANDO[q].detalhe}
              </span>
            </span>
          </label>
        ))}
        <LinhaChave
          icone={<Wifi />}
          titulo="Só no Wi-Fi"
          detalhe={
            regras.soWifi ? 'Não gasta os dados do celular' : 'Pode gastar os dados do celular'
          }
          ligada={regras.soWifi}
          aoMudar={(soWifi) => void fazer(ponte.definirRegras({ ...regras, soWifi }))}
        />
      </Grupo>

      <Limpeza estado={estado} fazer={fazer} />

      <Grupo titulo="Conexão com a nuvem">
        <LinhaBotao
          icone={<Servidor />}
          titulo={CONEXAO[conta.modo]}
          detalhe={conta.servidor}
          aoTocar={() => abrir('conexao')}
          abre
        />
      </Grupo>

      <Grupo titulo="Conta">
        <Linha icone={<Pessoa />} titulo={conta.email} />
        <LinhaBotao icone={<Sair />} titulo="Sair da conta" aoTocar={() => setSair(true)} perigo />
      </Grupo>

      {/* A página é comprida: o erro fica à vista onde a pessoa estiver. */}
      {erro && (
        <p
          role="alert"
          className="border-perigo bg-painel text-perigo sticky bottom-12 rounded-lg border p-3"
        >
          {erro}
        </p>
      )}

      {parar && (
        <Dialogo titulo="Parar de enviar?" aoFechar={() => setParar(undefined)}>
          <div className="flex flex-col gap-3">
            <p className="break-words">
              O que aparecer em <strong>{nomeDaPasta(parar)}</strong> não irá mais para a nuvem. O
              que já foi enviado continua lá, e nada é apagado do celular.
            </p>
            <p className="text-suave text-sm break-words">Pasta no celular: {parar.caminho}</p>
            <button
              className="botao-leve text-perigo"
              onClick={() => {
                setParar(undefined);
                void fazer(ponte.esquecerPasta({ id: parar.id }));
              }}
            >
              Parar de enviar
            </button>
          </div>
        </Dialogo>
      )}

      {sair && (
        <Dialogo titulo="Sair da conta?" aoFechar={() => setSair(false)}>
          <div className="flex flex-col gap-3">
            <p>
              O envio para até você entrar de novo. Com esta mesma conta, as pastas continuam aqui.
              Se entrar com outra, será preciso escolhê-las de novo.
            </p>
            <button className="botao-leve text-perigo" onClick={() => void fazer(ponte.sair())}>
              Sair
            </button>
          </div>
        </Dialogo>
      )}
    </Tela>
  );
}
