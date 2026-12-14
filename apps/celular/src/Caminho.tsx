import type { Modo } from './ponte';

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
  return (
    <>
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 font-medium">Como chegar à nuvem</legend>
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="radio"
            name="modo"
            checked={modo === 'ssh'}
            onChange={() => aoMudar({ modo: 'ssh', servidor })}
          />
          Por SSH
        </label>
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="radio"
            name="modo"
            checked={modo === 'https'}
            onChange={() => aoMudar({ modo: 'https', servidor })}
          />
          Por um endereço https
        </label>
      </fieldset>
      <label>
        {modo === 'ssh' ? 'Endereço do servidor' : 'Endereço da nuvem'}
        <input
          className="campo"
          value={servidor}
          onChange={(e) => aoMudar({ modo, servidor: e.target.value })}
          placeholder={modo === 'ssh' ? '192.168.1.20' : 'nuvem.exemplo.ts.net'}
          inputMode="url"
          autoCapitalize="none"
          autoCorrect="off"
          required
        />
      </label>
    </>
  );
}
