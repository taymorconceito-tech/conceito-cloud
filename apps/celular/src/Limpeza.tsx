import { useState } from 'react';
import { Dialogo } from '../../web/src/comum/Dialogo';
import { Escudo, Lixeira, Relogio } from './Icones';
import { Grupo, Linha, LinhaBotao, LinhaChave } from './Lista';
import { ponte, type EstadoDoApp } from './ponte';

/** A mesma de ConceitoPlugin.kt, que confere de novo. */
const FRASE = 'apagar do celular';
const PADRAO = 5;
/** Sem ícone, mas alinhada com as outras linhas. */
const RECUO = <span className="block size-6" />;
const PRAZOS = [1, 2, 3, 5, 6, 12];
const emMeses = (n: number) => (n === 1 ? '1 mês' : `${n} meses`);

function tamanho(bytes: number) {
  const gb = bytes / 1024 ** 3;
  return gb >= 1
    ? `${gb.toLocaleString('pt-BR', { maximumFractionDigits: 1 })} GB`
    : `${Math.ceil(bytes / 1024 ** 2).toLocaleString('pt-BR')} MB`;
}

export function Limpeza({
  estado,
  fazer,
}: {
  estado: EstadoDoApp;
  fazer: (p: Promise<unknown>) => Promise<void>;
}) {
  const [janela, setJanela] = useState<'prazo' | 'semBackup' | 'tudo'>();
  const [meses, setMeses] = useState(PADRAO);
  const [frase, setFrase] = useState('');
  const { limpeza, enviados, bytesEnviados } = estado;
  const fechar = () => setJanela(undefined);
  const definir = (nova: { meses?: number; exigirBackup?: boolean }) => {
    fechar();
    const r = { ...limpeza, ...nova };
    void fazer(ponte.definirLimpeza({ meses: r.meses, exigirBackup: r.exigirBackup }));
  };
  const escolherPrazo = () => {
    setMeses(limpeza.meses ?? PADRAO);
    setJanela('prazo');
  };
  const protecao = limpeza.exigirBackup
    ? 'Só é apagado o que está igual na nuvem e já entrou num backup dela.'
    : 'Só é apagado o que está igual na nuvem. O backup não é conferido.';

  return (
    <>
      <Grupo titulo="Liberar espaço no celular">
        <LinhaChave
          icone={<Relogio />}
          titulo="Apagar sozinho depois de um tempo"
          detalhe={
            limpeza.meses
              ? 'Some só do celular. Na nuvem, tudo continua.'
              : 'Desligado: o app só copia, e nada é apagado do celular.'
          }
          ligada={Boolean(limpeza.meses)}
          aoMudar={(ligar) => (ligar ? escolherPrazo() : definir({ meses: undefined }))}
        />
        {limpeza.meses && (
          <LinhaBotao
            icone={RECUO}
            titulo="Prazo"
            detalhe={`${emMeses(limpeza.meses)} depois do envio`}
            aoTocar={escolherPrazo}
            abre
          />
        )}
        <LinhaChave
          icone={<Escudo />}
          titulo="Só apagar o que já está no backup"
          detalhe={
            limpeza.exigirBackup
              ? 'Protege as fotos se o disco da nuvem quebrar'
              : 'Sem essa proteção, a única cópia pode ser a da nuvem'
          }
          ligada={limpeza.exigirBackup}
          aoMudar={(ligar) => (ligar ? definir({ exigirBackup: true }) : setJanela('semBackup'))}
        />
        {limpeza.situacao && (
          <Linha
            icone={RECUO}
            titulo="Última limpeza"
            detalhe={
              limpeza.situacao +
              (limpeza.situacaoEm
                ? ` (${new Date(limpeza.situacaoEm).toLocaleString('pt-BR')})`
                : '')
            }
          />
        )}
        <LinhaBotao
          icone={<Lixeira />}
          titulo="Apagar agora tudo o que já foi enviado"
          detalhe={
            enviados === 0
              ? 'Nada para apagar agora'
              : `Até ${enviados} ${enviados === 1 ? 'arquivo' : 'arquivos'}, ${tamanho(bytesEnviados)}`
          }
          disabled={enviados === 0}
          aoTocar={() => {
            setFrase('');
            setJanela('tudo');
          }}
          perigo
          abre
        />
      </Grupo>

      {janela === 'prazo' && (
        <Dialogo titulo="Apagar do celular sozinho" aoFechar={fechar}>
          <div className="flex flex-col gap-3">
            <label>
              Quanto tempo depois do envio
              <select
                className="campo"
                value={meses}
                onChange={(e) => setMeses(Number(e.target.value))}
              >
                {PRAZOS.map((n) => (
                  <option key={n} value={n}>
                    {emMeses(n)}
                  </option>
                ))}
              </select>
            </label>
            <p>
              Vale para todas as pastas enviadas. {protecao} As fotos apagadas somem da galeria e
              das conversas do WhatsApp, e passam a existir só na nuvem.
            </p>
            <button className="botao" onClick={() => definir({ meses })}>
              {limpeza.meses ? 'Salvar' : 'Ligar a limpeza'}
            </button>
          </div>
        </Dialogo>
      )}

      {janela === 'semBackup' && (
        <Dialogo titulo="Apagar mesmo sem backup?" aoFechar={fechar}>
          <div className="flex flex-col gap-3">
            <p>
              Sem essa proteção, a única cópia das fotos pode ser a do disco da nuvem. Se ele
              quebrar, elas se perdem.
            </p>
            <button
              className="botao-leve text-perigo"
              onClick={() => definir({ exigirBackup: false })}
            >
              Apagar mesmo sem backup
            </button>
          </div>
        </Dialogo>
      )}

      {janela === 'tudo' && (
        <Dialogo titulo="Apagar tudo do celular?" aoFechar={fechar}>
          <div className="flex flex-col gap-3">
            <p>
              Até <strong>{enviados}</strong> {enviados === 1 ? 'arquivo' : 'arquivos'} (
              {tamanho(bytesEnviados)}), de todas as pastas enviadas, inclusive os de hoje. Não dá
              para desfazer no celular. Na nuvem, tudo continua.
            </p>
            <p className="text-suave text-sm">{protecao}</p>
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                fechar();
                void fazer(ponte.limparAgora({ confirmacao: frase }));
              }}
            >
              <label>
                <span>
                  Para confirmar, digite <strong>{FRASE}</strong>
                </span>
                <input
                  className="campo"
                  value={frase}
                  onChange={(e) => setFrase(e.target.value)}
                  autoComplete="off"
                  autoCapitalize="none"
                />
              </label>
              <button
                className="botao-leve text-perigo"
                disabled={frase.trim().toLowerCase() !== FRASE}
              >
                Apagar do celular
              </button>
            </form>
          </div>
        </Dialogo>
      )}
    </>
  );
}
