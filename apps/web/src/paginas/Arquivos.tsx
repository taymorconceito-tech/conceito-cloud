import type { Item, ItemEncontrado } from '@conceito/shared';
import { useQuery } from '@tanstack/react-query';
import { useRef, useState, type DragEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { useAtualizar, useEspacos, usePasta } from '../arquivos/consultas';
import { enviarSoltos, lerSoltos } from '../arquivos/envios';
import { CriarLink } from '../arquivos/CriarLink';
import { EscolherPasta, type LocalEscolhido } from '../arquivos/EscolherPasta';
import { PedirNome } from '../arquivos/PedirNome';
import { Previa, tipoDePrevia } from '../arquivos/Previa';
import { Versoes } from '../arquivos/Versoes';
import { api, baixar, mensagemDe, urlConteudo } from '../comum/api';
import { useTentar } from '../comum/Avisos';
import { contar, dataHora, tamanho } from '../comum/formato';

type Janela =
  | { tipo: 'nova-pasta' }
  | { tipo: 'renomear' | 'previa' | 'versoes' | 'link'; item: Item }
  | { tipo: 'mover' | 'copiar'; itens: Item[] };

export function Arquivos() {
  const { espacoId = '', pastaId = null } = useParams();
  const [parametros] = useSearchParams();
  const busca = parametros.get('q')?.trim() ?? '';
  const ir = useNavigate();
  const tentar = useTentar();
  const atualizar = useAtualizar();
  const espacos = useEspacos();
  const pasta = usePasta(espacoId, pastaId);
  const encontrados = useQuery({
    queryKey: ['busca', busca],
    queryFn: () => api<ItemEncontrado[]>(`/busca?${new URLSearchParams({ q: busca })}`),
    enabled: busca !== '',
  });

  const [marcados, setMarcados] = useState<Set<string>>(new Set());
  const [janela, setJanela] = useState<Janela | null>(null);
  const [arrastando, setArrastando] = useState(false);
  const entrada = useRef<HTMLInputElement>(null);

  // A seleção é da lista na tela: muda de pasta, recomeça.
  const lista = `${espacoId}/${pastaId}/${busca}`;
  const [listaAnterior, setListaAnterior] = useState(lista);
  if (lista !== listaAnterior) {
    setListaAnterior(lista);
    setMarcados(new Set());
  }

  const consulta = busca ? encontrados : pasta;
  const itens: (Item & { caminho?: string; espacoId?: string })[] = busca
    ? (encontrados.data ?? [])
    : (pasta.data?.pages.flatMap((p) => p.itens) ?? []);
  const trilha = pasta.data?.pages[0]?.trilha ?? [];
  const nomeDoEspaco = espacos.data?.find((e) => e.id === espacoId)?.nome ?? '';
  const selecionados = itens.filter((i) => marcados.has(i.id));
  const aqui: LocalEscolhido = { espacoId, pastaId };

  const abrir = (i: Item & { espacoId?: string }) => {
    if (i.tipo === 'pasta') void ir(`/e/${i.espacoId ?? espacoId}/${i.id}`);
    else if (tipoDePrevia(i)) setJanela({ tipo: 'previa', item: i });
    else baixar(urlConteudo(i.id));
  };
  const alternar = (id: string) => {
    const novo = new Set(marcados);
    if (!novo.delete(id)) novo.add(id);
    setMarcados(novo);
  };
  /** Faz um por um; se algum falhar, os que deram certo continuam valendo. */
  const emCada = async (alvo: Item[], acao: (i: Item) => Promise<unknown>, sucesso: string) => {
    let certos = 0;
    for (const i of alvo) if (await tentar(() => acao(i))) certos++;
    if (certos === alvo.length) await tentar(async () => {}, sucesso);
    setMarcados(new Set());
    atualizar();
  };
  const excluir = (alvo: Item[]) =>
    void emCada(
      alvo,
      (i) => api(`/itens/${i.id}`, { metodo: 'DELETE' }),
      `${contar(alvo.length, 'item foi', 'itens foram')} para a lixeira`,
    );
  const soltar = async (e: DragEvent) => {
    e.preventDefault();
    setArrastando(false);
    if (busca) return;
    const soltos = lerSoltos(e.dataTransfer);
    await tentar(async () => enviarSoltos(await soltos, aqui, atualizar));
  };

  return (
    <div
      className="min-h-[50dvh]"
      onDragOver={(e) => {
        if (busca || !e.dataTransfer.types.includes('Files')) return;
        e.preventDefault();
        setArrastando(true);
      }}
      onDragLeave={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setArrastando(false);
      }}
      onDrop={(e) => void soltar(e)}
    >
      <div className="mb-4 flex flex-wrap items-center gap-3">
        {busca ? (
          <h1 className="min-w-0 flex-1 truncate text-lg font-semibold">Busca por “{busca}”</h1>
        ) : (
          <nav aria-label="Caminho" className="w-full min-w-0 sm:w-auto sm:flex-1">
            <ol className="flex flex-wrap items-center text-lg font-semibold">
              {[{ id: '', nome: nomeDoEspaco }, ...trilha].map((t, n, todas) => (
                <li key={t.id} className="flex min-w-0 items-center">
                  {n > 0 && <span className="text-suave px-2 font-normal">/</span>}
                  {n === todas.length - 1 ? (
                    <span aria-current="page" className="truncate">
                      {t.nome}
                    </span>
                  ) : (
                    <Link
                      className="text-suave truncate hover:underline"
                      to={`/e/${espacoId}/${t.id}`}
                    >
                      {t.nome}
                    </Link>
                  )}
                </li>
              ))}
            </ol>
          </nav>
        )}
        {!busca && (
          <>
            <button className="botao" onClick={() => setJanela({ tipo: 'nova-pasta' })}>
              Nova pasta
            </button>
            <button className="botao botao-principal" onClick={() => entrada.current?.click()}>
              Enviar arquivos
            </button>
            <input
              ref={entrada}
              type="file"
              multiple
              hidden
              aria-label="Escolher arquivos para enviar"
              onChange={(e) => {
                const soltos = [...(e.target.files ?? [])].map((arquivo) => ({
                  arquivo,
                  pastas: [],
                }));
                e.target.value = '';
                void tentar(() => enviarSoltos(soltos, aqui, atualizar));
              }}
            />
          </>
        )}
      </div>

      {selecionados.length > 0 && (
        <div
          role="toolbar"
          aria-label="Itens selecionados"
          className="bg-realce sticky top-2 z-10 mb-3 flex flex-wrap items-center gap-x-4 rounded-md px-4 text-sm"
        >
          <span className="min-h-11 flex-1 content-center font-medium">
            {contar(selecionados.length, 'selecionado', 'selecionados')}
          </span>
          <button
            className="min-h-11"
            onClick={() => setJanela({ tipo: 'mover', itens: selecionados })}
          >
            Mover
          </button>
          <button
            className="min-h-11"
            onClick={() => setJanela({ tipo: 'copiar', itens: selecionados })}
          >
            Copiar
          </button>
          <button className="text-perigo min-h-11" onClick={() => excluir(selecionados)}>
            Excluir
          </button>
          <button className="text-suave min-h-11" onClick={() => setMarcados(new Set())}>
            Limpar seleção
          </button>
        </div>
      )}

      <div
        className={`bg-painel rounded-lg border ${arrastando ? 'border-marca border-dashed' : 'border-linha'}`}
      >
        {consulta.isPending && <p className="text-suave p-6">Carregando…</p>}
        {consulta.isError && (
          <p role="alert" className="p-6">
            {mensagemDe(consulta.error)}
          </p>
        )}
        {consulta.isSuccess && itens.length === 0 && (
          <p className="text-suave p-10 text-center">
            {busca
              ? 'Nenhum arquivo ou pasta com esse nome.'
              : 'Esta pasta está vazia. Arraste arquivos para cá ou use “Enviar arquivos”.'}
          </p>
        )}
        <ul className="divide-linha divide-y">
          {itens.map((i) => (
            <li
              key={i.id}
              className={`flex items-center gap-3 px-3 sm:px-4 ${marcados.has(i.id) ? 'bg-realce' : ''}`}
            >
              <label className="flex size-11 shrink-0 items-center justify-center">
                <input
                  type="checkbox"
                  className="accent-marca size-4"
                  checked={marcados.has(i.id)}
                  onChange={() => alternar(i.id)}
                  aria-label={`Selecionar ${i.nome}`}
                />
              </label>
              <button
                className="flex min-h-14 min-w-0 flex-1 items-center gap-3 text-left"
                onClick={() => abrir(i)}
              >
                <Icone pasta={i.tipo === 'pasta'} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{i.nome}</span>
                  <span className="text-suave block truncate text-xs">
                    {i.caminho ??
                      (i.tipo === 'pasta'
                        ? 'Pasta'
                        : `${tamanho(i.tamanho)}, ${dataHora(i.mtime)}`)}
                  </span>
                </span>
              </button>
              <MenuDoItem
                item={i}
                acoes={[
                  ...(i.tipo === 'arquivo'
                    ? ([
                        ['Baixar', () => baixar(urlConteudo(i.id))],
                        ['Versões', () => setJanela({ tipo: 'versoes', item: i })],
                      ] as Acao[])
                    : []),
                  ['Criar link', () => setJanela({ tipo: 'link', item: i })],
                  ['Renomear', () => setJanela({ tipo: 'renomear', item: i })],
                  ['Mover', () => setJanela({ tipo: 'mover', itens: [i] })],
                  ['Copiar', () => setJanela({ tipo: 'copiar', itens: [i] })],
                  ['Excluir', () => excluir([i])],
                ]}
              />
            </li>
          ))}
        </ul>
        {!busca && pasta.hasNextPage && (
          <button
            className="text-marca min-h-12 w-full text-sm font-medium"
            disabled={pasta.isFetchingNextPage}
            onClick={() => void pasta.fetchNextPage()}
          >
            {pasta.isFetchingNextPage ? 'Carregando…' : 'Mostrar mais'}
          </button>
        )}
      </div>

      {janela?.tipo === 'nova-pasta' && (
        <PedirNome
          titulo="Nova pasta"
          acao="Criar pasta"
          aoFechar={() => setJanela(null)}
          salvar={async (nome) => {
            await api(`/espacos/${espacoId}/pastas`, { metodo: 'POST', corpo: { nome, pastaId } });
            atualizar();
          }}
        />
      )}
      {janela?.tipo === 'renomear' && (
        <PedirNome
          titulo="Renomear"
          acao="Renomear"
          inicial={janela.item.nome}
          aoFechar={() => setJanela(null)}
          salvar={async (nome) => {
            await api(`/itens/${janela.item.id}`, { metodo: 'PATCH', corpo: { nome } });
            atualizar();
          }}
        />
      )}
      {janela?.tipo === 'previa' && <Previa item={janela.item} aoFechar={() => setJanela(null)} />}
      {janela?.tipo === 'link' && <CriarLink item={janela.item} aoFechar={() => setJanela(null)} />}
      {janela?.tipo === 'versoes' && (
        <Versoes item={janela.item} aoFechar={() => setJanela(null)} />
      )}
      {(janela?.tipo === 'mover' || janela?.tipo === 'copiar') && (
        <EscolherPasta
          titulo={`${janela.tipo === 'mover' ? 'Mover' : 'Copiar'} ${contar(janela.itens.length, 'item', 'itens')}`}
          acao={janela.tipo === 'mover' ? 'Mover para cá' : 'Copiar para cá'}
          inicio={aqui}
          excluidos={janela.itens}
          aviso={(destino) =>
            janela.tipo === 'mover' &&
            destino !== espacoId &&
            espacos.data?.find((e) => e.id === espacoId)?.tipo === 'pessoal'
              ? 'As versões anteriores vão junto, e os outros poderão abri-las. Para levar só a versão atual, use Copiar.'
              : undefined
          }
          aoFechar={() => setJanela(null)}
          aoEscolher={(local) => {
            const { tipo, itens: alvo } = janela;
            setJanela(null);
            void emCada(
              alvo,
              (i) =>
                tipo === 'mover'
                  ? api(`/itens/${i.id}`, { metodo: 'PATCH', corpo: { local } })
                  : api(`/itens/${i.id}/copiar`, { metodo: 'POST', corpo: { local } }),
              tipo === 'mover' ? 'Movido' : 'Copiado',
            );
          }}
        />
      )}
    </div>
  );
}

type Acao = [string, () => void];

function MenuDoItem({ item, acoes }: { item: Item; acoes: Acao[] }) {
  const ref = useRef<HTMLDetailsElement>(null);
  const fechar = () => {
    if (ref.current) ref.current.open = false;
  };
  return (
    <details
      ref={ref}
      className="relative"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) fechar();
      }}
      onKeyDown={(e) => e.key === 'Escape' && fechar()}
    >
      <summary
        aria-label={`Ações de ${item.nome}`}
        className="text-suave hover:bg-realce flex size-11 cursor-pointer list-none items-center justify-center rounded-md text-xl"
      >
        ⋮
      </summary>
      <ul className="border-linha bg-painel absolute right-0 z-10 w-40 rounded-md border py-1 shadow-lg">
        {acoes.map(([nome, acao]) => (
          <li key={nome}>
            <button
              className={`hover:bg-realce min-h-11 w-full px-4 text-left text-sm ${nome === 'Excluir' ? 'text-perigo' : ''}`}
              onClick={() => {
                fechar();
                acao();
              }}
            >
              {nome}
            </button>
          </li>
        ))}
      </ul>
    </details>
  );
}

const Icone = ({ pasta }: { pasta: boolean }) => (
  <svg viewBox="0 0 24 24" aria-hidden className="text-marca size-6 shrink-0">
    {pasta ? (
      <path
        fill="currentColor"
        d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"
      />
    ) : (
      <path
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinejoin="round"
        d="M6 3h8l4 4v14H6zM14 3v4h4"
      />
    )}
  </svg>
);
