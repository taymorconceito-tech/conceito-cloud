import type { ItemDaLixeira } from '@conceito/shared';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useAtualizar, useEspacos } from '../arquivos/consultas';
import { api, mensagemDe } from '../comum/api';
import { useTentar } from '../comum/Avisos';
import { Dialogo } from '../comum/Dialogo';
import { dataHora } from '../comum/formato';

export function Lixeira() {
  const q = useQuery({
    queryKey: ['lixeira'],
    queryFn: () => api<ItemDaLixeira[]>('/lixeira'),
  });
  const espacos = useEspacos();
  const tentar = useTentar();
  const atualizar = useAtualizar();
  const [apagando, setApagando] = useState<ItemDaLixeira | null>(null);

  const restaurar = async (i: ItemDaLixeira) => {
    const ok = await tentar(
      () => api(`/lixeira/${i.id}/restaurar`, { metodo: 'POST' }),
      `${i.nome} foi restaurado`,
    );
    if (ok) atualizar();
  };
  const apagar = async (i: ItemDaLixeira) => {
    setApagando(null);
    if (await tentar(() => api(`/lixeira/${i.id}`, { metodo: 'DELETE' }), 'Apagado para sempre')) {
      atualizar();
    }
  };

  return (
    <>
      <h1 className="mb-1 text-lg font-semibold">Lixeira</h1>
      <p className="text-suave mb-4 text-sm">
        Os itens saem daqui sozinhos depois de um tempo (30 dias, se ninguém mudou a configuração).
      </p>
      <div className="border-linha bg-painel rounded-lg border">
        {q.isPending && <p className="text-suave p-6">Carregando…</p>}
        {q.isError && (
          <p role="alert" className="p-6">
            {mensagemDe(q.error)}
          </p>
        )}
        {q.data?.length === 0 && (
          <p className="text-suave p-10 text-center">A lixeira está vazia.</p>
        )}
        <ul className="divide-linha divide-y">
          {q.data?.map((i) => (
            <li key={i.id} className="flex flex-wrap items-center gap-x-4 px-4 py-2">
              <div className="min-w-0 flex-1 basis-52">
                <p className="truncate font-medium">{i.nome}</p>
                <p className="text-suave truncate text-xs">
                  {espacos.data?.find((e) => e.id === i.espacoId)?.nome} / {i.caminhoOriginal},
                  excluído em {dataHora(i.excluidoEm)}
                </p>
              </div>
              <button
                className="text-marca min-h-11 text-sm font-medium"
                onClick={() => void restaurar(i)}
              >
                Restaurar
              </button>
              <button className="text-perigo min-h-11 text-sm" onClick={() => setApagando(i)}>
                Apagar
              </button>
            </li>
          ))}
        </ul>
      </div>
      {apagando && (
        <Dialogo titulo="Apagar para sempre?" aoFechar={() => setApagando(null)}>
          <p className="text-sm">
            “{apagando.nome}” e as versões guardadas serão apagados. Não dá para desfazer.
          </p>
          <button className="botao botao-perigo mt-4 w-full" onClick={() => void apagar(apagando)}>
            Apagar para sempre
          </button>
        </Dialogo>
      )}
    </>
  );
}
