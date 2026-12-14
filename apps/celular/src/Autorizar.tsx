import { useState } from 'react';

/** O servidor ainda não conhece a chave deste celular. */
export function Autorizar({ comando, depois }: { comando: string; depois: string }) {
  const [aviso, setAviso] = useState('');
  return (
    <section className="flex flex-col gap-2" aria-label="Autorizar este celular">
      <p role="alert">
        Falta autorizar este celular. No servidor, dentro da pasta da nuvem, rode o comando abaixo e
        depois {depois}. Ele não contém segredo.
      </p>
      <code className="bg-realce rounded-lg p-3 text-sm break-all select-all">{comando}</code>
      <button
        type="button"
        className="botao-leve"
        onClick={() =>
          void navigator.clipboard.writeText(comando).then(
            () => setAviso('Comando copiado.'),
            () => setAviso('Não consegui copiar. Segure o dedo no comando para selecionar.'),
          )
        }
      >
        Copiar comando
      </button>
      {aviso && <p role="status">{aviso}</p>}
    </section>
  );
}
