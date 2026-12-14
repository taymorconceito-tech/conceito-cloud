import { useEffect, useState } from 'react';
import { comoErro, ponte, type DadosDoHistorico } from './ponte';
import { Tela } from './Tela';

export function Historico({ aoFechar }: { aoFechar: () => void }) {
  const [dados, setDados] = useState<DadosDoHistorico>();
  const [erro, setErro] = useState('');
  useEffect(() => {
    ponte.historico().then(setDados, (e) => setErro(comoErro(e).message));
  }, []);

  return (
    <Tela titulo="Enviados e erros" aoVoltar={aoFechar}>
      <section className="cartao" aria-label="Histórico">
        {erro && <p role="alert">{erro}</p>}
        {dados && dados.erros.length > 0 && (
          <>
            <h2 className="font-semibold">Com erro</h2>
            <ul className="flex flex-col gap-2">
              {dados.erros.map((l) => (
                <li key={l.caminho} className="break-all">
                  {l.caminho}
                  <span className="text-perigo block text-sm">{l.erro}</span>
                </li>
              ))}
            </ul>
          </>
        )}
        <h2 className="font-semibold">Últimos enviados</h2>
        {dados?.enviados.length === 0 && <p className="text-suave">Nada ainda.</p>}
        <ul className="flex flex-col gap-2">
          {dados?.enviados.map((l, i) => (
            <li key={i} className="break-all">
              {l.caminho}
              {l.enviadoEm && (
                <span className="text-suave block text-sm">
                  {new Date(l.enviadoEm).toLocaleString('pt-BR')}
                </span>
              )}
            </li>
          ))}
        </ul>
        {dados && dados.liberados.length > 0 && (
          <>
            <h2 className="font-semibold">Apagados do celular (estão na nuvem)</h2>
            <ul className="flex flex-col gap-2">
              {dados.liberados.map((l, i) => (
                <li key={i} className="break-all">
                  {l.caminho}
                  {l.liberadoEm && (
                    <span className="text-suave block text-sm">
                      {new Date(l.liberadoEm).toLocaleString('pt-BR')}
                    </span>
                  )}
                </li>
              ))}
            </ul>
          </>
        )}
      </section>
    </Tela>
  );
}
