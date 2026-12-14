import type { Modo } from './ponte';

const MODOS: { modo: Modo; nome: string; campo: string; exemplo: string; ajuda?: string }[] = [
  {
    modo: 'tailscale',
    nome: 'Pelo Tailscale, de qualquer lugar',
    campo: 'Nome do servidor no Tailscale',
    exemplo: 'servidor',
    ajuda:
      'Não precisa do app do Tailscale. Na primeira vez, o navegador pede a sua conta de lá: entre e volte para este app.',
  },
  { modo: 'ssh', nome: 'Por SSH', campo: 'Endereço do servidor', exemplo: '192.168.1.20' },
  {
    modo: 'https',
    nome: 'Por um endereço https',
    campo: 'Endereço da nuvem',
    exemplo: 'nuvem.exemplo.ts.net',
  },
];

/** Por onde o app chega à nuvem: usado ao entrar e nas configurações. */
export function Caminho({
  modo,
  servidor,
  aoMudar,
}: {
  modo: Modo;
  servidor: string;
  aoMudar: (novo: { modo: Modo; servidor: string }) => void;
}) {
  const atual = MODOS.find((m) => m.modo === modo)!;
  return (
    <>
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 font-medium">Como chegar à nuvem</legend>
        {MODOS.map((m) => (
          <label key={m.modo} className="flex min-h-11 items-center gap-2">
            <input
              type="radio"
              name="modo"
              checked={modo === m.modo}
              onChange={() => aoMudar({ modo: m.modo, servidor })}
            />
            {m.nome}
          </label>
        ))}
      </fieldset>
      <label>
        {atual.campo}
        <input
          className="campo"
          value={servidor}
          onChange={(e) => aoMudar({ modo, servidor: e.target.value })}
          placeholder={atual.exemplo}
          inputMode="url"
          autoCapitalize="none"
          autoCorrect="off"
          required
        />
      </label>
      {atual.ajuda && <p className="text-suave text-sm">{atual.ajuda}</p>}
    </>
  );
}
