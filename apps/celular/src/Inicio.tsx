import { useState } from 'react';
import { Barra, BotaoDaBarra, Conteudo } from './Barra';
import { Configuracoes } from './Configuracoes';
import { Historico } from './Historico';
import { Engrenagem } from './Icones';
import { Permissoes } from './Permissoes';
import { comoErro, ponte, type EstadoDoApp } from './ponte';

export function Inicio({
  estado,
  atualizar,
  aviso,
}: {
  estado: EstadoDoApp;
  atualizar: () => Promise<void>;
  /** O app não conseguiu ler a própria situação. */
  aviso: string;
}) {
  const [tela, setTela] = useState<'inicio' | 'configuracoes' | 'historico'>('inicio');
  const [erro, setErro] = useState('');
  const [perguntar, setPerguntar] = useState(false);
  const { permissoes, andamento } = estado;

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
    setErro('');
    void atualizar();
  };
  const enviar = (dadosMoveis: boolean) => {
    setPerguntar(false);
    void fazer(ponte.enviarAgora({ dadosMoveis }));
  };

  const configurar = () => {
    setErro('');
    setTela('configuracoes');
  };

  if (tela === 'configuracoes' && estado.conta) {
    return (
      <Configuracoes
        estado={estado}
        conta={estado.conta}
        fazer={fazer}
        erro={erro || aviso}
        aoFechar={voltar}
      />
    );
  }
  if (tela === 'historico') return <Historico aoFechar={voltar} />;

  return (
    <>
      <Barra
        titulo="Conceito Cloud"
        direita={
          <BotaoDaBarra nome="Configurações" aoTocar={configurar}>
            <Engrenagem />
          </BotaoDaBarra>
        }
      />
      <Conteudo>
        {(erro || aviso) && (
          <p role="alert" className="text-perigo">
            {erro || aviso}
          </p>
        )}

        <Permissoes permissoes={permissoes} fazer={fazer} />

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
          {estado.pastas.length === 0 && (
            <>
              <p>Nenhuma pasta é enviada ainda.</p>
              <button className="botao" onClick={configurar}>
                Escolher o que enviar
              </button>
            </>
          )}
          {estado.pastas.length === 0 ? null : perguntar ? (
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
              disabled={!permissoes.arquivos}
              onClick={() => (estado.wifi ? enviar(false) : setPerguntar(true))}
            >
              Enviar agora
            </button>
          )}
          <button className="botao-leve" onClick={() => setTela('historico')}>
            Ver enviados e erros
          </button>
        </section>
      </Conteudo>
    </>
  );
}
