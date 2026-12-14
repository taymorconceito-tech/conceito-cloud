import { ponte, type Permissao } from './ponte';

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

/** Só as que faltam. */
export function Permissoes({
  permissoes,
  fazer,
}: {
  permissoes: Record<Permissao, boolean>;
  fazer: (p: Promise<unknown>) => Promise<void>;
}) {
  const faltam = (Object.keys(PERMISSOES) as Permissao[]).filter((p) => !permissoes[p]);
  if (faltam.length === 0) return null;
  return (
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
  );
}
