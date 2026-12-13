import { useState, type SubmitEvent } from 'react';
import { comoErro, ponte, type EstadoDoApp } from './ponte';

export function Entrar({
  estado,
  aoEntrar,
}: {
  estado: EstadoDoApp;
  aoEntrar: () => Promise<void>;
}) {
  const [modo, setModo] = useState(estado.conta?.modo ?? 'ssh');
  const [servidor, setServidor] = useState(estado.conta?.servidor ?? '');
  const [email, setEmail] = useState(estado.conta?.email ?? '');
  const [senha, setSenha] = useState('');
  const [ocupado, setOcupado] = useState(false);
  const [erro, setErro] = useState('');
  const [comando, setComando] = useState('');
  const [copiado, setCopiado] = useState(false);

  async function enviar(e: SubmitEvent) {
    e.preventDefault();
    setOcupado(true);
    setErro('');
    setComando('');
    setCopiado(false);
    try {
      await ponte.entrar({ modo, servidor, email, senha });
      await aoEntrar();
    } catch (falha) {
      const f = comoErro(falha);
      if (f.code === 'nao_autorizado' && f.data?.comando) setComando(f.data.comando);
      else setErro(f.message);
    } finally {
      setOcupado(false);
    }
  }

  return (
    <form onSubmit={enviar} className="cartao">
      {estado.bloqueio && <p role="alert">{estado.bloqueio}</p>}
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 font-medium">Como chegar à nuvem</legend>
        <label className="flex items-center gap-2">
          <input
            type="radio"
            name="modo"
            checked={modo === 'ssh'}
            onChange={() => setModo('ssh')}
          />
          Por SSH
        </label>
        <label className="flex items-center gap-2">
          <input
            type="radio"
            name="modo"
            checked={modo === 'https'}
            onChange={() => setModo('https')}
          />
          Por um endereço https
        </label>
      </fieldset>
      <label>
        {modo === 'ssh' ? 'Endereço do servidor' : 'Endereço da nuvem'}
        <input
          className="campo"
          value={servidor}
          onChange={(e) => setServidor(e.target.value)}
          placeholder={modo === 'ssh' ? '192.168.1.20' : 'nuvem.exemplo.ts.net'}
          inputMode="url"
          autoCapitalize="none"
          autoCorrect="off"
          required
        />
      </label>
      <label>
        E-mail
        <input
          className="campo"
          type="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          required
        />
      </label>
      <label>
        Senha de app
        <input
          className="campo"
          type="password"
          value={senha}
          onChange={(e) => setSenha(e.target.value)}
          autoComplete="off"
          required
        />
      </label>
      <p className="text-suave text-sm">
        Crie a senha de app na nuvem, pelo computador, em Configurações. Não é a senha do Google.
      </p>
      <button className="botao" disabled={ocupado}>
        {ocupado ? 'Conectando…' : 'Entrar'}
      </button>
      {erro && (
        <p role="alert" className="text-perigo">
          {erro}
        </p>
      )}
      {comando && (
        <section className="flex flex-col gap-2" aria-label="Autorizar este celular">
          <p role="alert">
            Falta autorizar este celular. No servidor, dentro da pasta da nuvem, rode o comando
            abaixo e depois toque em Entrar de novo. Ele não contém segredo.
          </p>
          <code className="bg-realce rounded-lg p-3 text-sm break-all select-all">{comando}</code>
          <button
            type="button"
            className="botao-leve"
            onClick={() =>
              void navigator.clipboard.writeText(comando).then(
                () => setCopiado(true),
                () => setErro('Não consegui copiar. Segure o dedo no comando para selecionar'),
              )
            }
          >
            {copiado ? 'Copiado' : 'Copiar comando'}
          </button>
        </section>
      )}
    </form>
  );
}
