import type { Item, VersaoResumo } from '@conceito/shared';
import { useQuery } from '@tanstack/react-query';
import { api, baixar, mensagemDe } from '../comum/api';
import { useTentar } from '../comum/Avisos';
import { Dialogo } from '../comum/Dialogo';
import { dataHora, tamanho } from '../comum/formato';
import { useAtualizar } from './consultas';

export function Versoes({ item, aoFechar }: { item: Item; aoFechar: () => void }) {
  const tentar = useTentar();
  const atualizar = useAtualizar();
  const q = useQuery({
    queryKey: ['versoes', item.id],
    queryFn: () => api<VersaoResumo[]>(`/itens/${item.id}/versoes`),
  });
  const restaurar = async (v: VersaoResumo) => {
    const ok = await tentar(
      () => api(`/itens/${item.id}/versoes/${v.id}/restaurar`, { metodo: 'POST' }),
      'Versão restaurada. A que estava em uso foi guardada aqui',
    );
    if (ok) atualizar();
  };
  return (
    <Dialogo titulo={`Versões de ${item.nome}`} aoFechar={aoFechar}>
      {q.isPending && <p>Carregando…</p>}
      {q.isError && <p role="alert">{mensagemDe(q.error)}</p>}
      {q.data?.length === 0 && (
        <p className="text-suave text-sm">
          Nenhuma versão anterior. Quando o arquivo for substituído, o conteúdo antigo aparece aqui.
        </p>
      )}
      <ul className="divide-linha divide-y">
        {q.data?.map((v) => (
          <li key={v.id} className="flex flex-wrap items-center gap-x-4 py-3 text-sm">
            <div className="flex-1">
              <p>Em uso até {dataHora(v.guardadaEm)}</p>
              <p className="text-suave text-xs">{tamanho(v.tamanho)}</p>
            </div>
            <button
              className="min-h-10"
              onClick={() => baixar(`/api/v1/itens/${item.id}/versoes/${v.id}/conteudo`)}
            >
              Baixar
            </button>
            <button className="text-marca min-h-10 font-medium" onClick={() => void restaurar(v)}>
              Restaurar
            </button>
          </li>
        ))}
      </ul>
    </Dialogo>
  );
}
