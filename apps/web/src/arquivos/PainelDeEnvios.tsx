import { contar, tamanho } from '../comum/formato';
import { fila, useEnvios, type Envio } from './envios';

const situacao = (e: Envio) =>
  ({
    espera: 'Na fila',
    enviando: `${tamanho(e.enviado)} de ${tamanho(e.total)}`,
    pausado: 'Pausado',
    pronto: 'Enviado',
    erro: e.erro ?? 'Falhou',
  })[e.estado];

export function PainelDeEnvios() {
  const envios = useEnvios();
  if (!envios.length) return null;
  const faltam = envios.filter((e) => e.estado !== 'pronto').length;
  return (
    <section
      aria-label="Envios"
      className="border-linha bg-painel fixed right-0 bottom-0 z-20 w-full border-t sm:right-4 sm:bottom-4 sm:w-96 sm:rounded-lg sm:border"
    >
      <div className="flex items-center px-4 py-2">
        <h2 className="flex-1 text-sm font-semibold">
          {faltam ? `Enviando ${contar(faltam, 'arquivo', 'arquivos')}` : 'Envios concluídos'}
        </h2>
        <button
          className="text-suave min-h-10 text-sm disabled:opacity-40"
          disabled={faltam === envios.length}
          onClick={() => fila.limparProntos()}
        >
          Limpar
        </button>
      </div>
      <ul className="max-h-56 overflow-y-auto px-4 pb-3">
        {envios.map((e) => (
          <li key={e.id} className="py-2 text-sm">
            <div className="flex items-center gap-3">
              <span className="min-w-0 flex-1 truncate">{e.nome}</span>
              {(e.estado === 'enviando' || e.estado === 'espera') && (
                <button aria-label={`Pausar ${e.nome}`} onClick={() => fila.pausar(e.id)}>
                  Pausar
                </button>
              )}
              {(e.estado === 'pausado' || e.estado === 'erro') && (
                <button aria-label={`Continuar ${e.nome}`} onClick={() => fila.retomar(e.id)}>
                  Continuar
                </button>
              )}
              {e.estado !== 'pronto' && (
                <button
                  className="text-perigo"
                  aria-label={`Cancelar ${e.nome}`}
                  onClick={() => fila.cancelar(e.id)}
                >
                  Cancelar
                </button>
              )}
            </div>
            {e.estado === 'enviando' && (
              <progress
                className="accent-marca mt-1 h-1.5 w-full"
                max={e.total || 1}
                value={e.enviado}
                aria-label={`Progresso de ${e.nome}`}
              />
            )}
            <p className={`text-xs ${e.estado === 'erro' ? 'text-perigo' : 'text-suave'}`}>
              {situacao(e)}
            </p>
          </li>
        ))}
      </ul>
    </section>
  );
}
