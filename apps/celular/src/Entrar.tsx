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
  const [comSenha, setComSenha] = useState(false);
  const [ocupado, setOcupado] = useState<'google' | 'senha'>();
  const [erro, setErro] = useState('');
  const [comando, setComando] = useState('');
  const [copiado, setCopiado] = useState(false);

  async function entrar(comGoogle: boolean) {
    setOcupado(comGoogle ? 'google' : 'senha');
    setErro('');
    setComando('');
    setCopiado(false);
    try {
      await ponte.entrar({ modo, servidor, ...(comGoogle ? { google: true } : { email, senha }) });
      await aoEntrar();
    } catch (falha) {
      const f = comoErro(falha);
      if (f.code === 'nao_autorizado' && f.data?.comando) setComando(f.data.comando);
      else if (f.code !== 'cancelado') setErro(f.message);
    } finally {
      setOcupado(undefined);
    }
  }
  const enviar = (e: SubmitEvent) => {
    e.preventDefault();
    void entrar(!comSenha);
  };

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
      {comSenha && (
        <>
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
            Crie a senha de app na nuvem, pelo computador, em Configurações. Não é a senha do
            Google.
          </p>
        </>
      )}
      <button className="botao" disabled={Boolean(ocupado)}>
        {ocupado ? 'Conectando…' : comSenha ? 'Entrar' : 'Entrar com o Google'}
      </button>
      {ocupado === 'google' ? (
        <>
          <p className="text-suave text-sm">Continue no navegador que vai se abrir.</p>
          <button type="button" className="botao-leve" onClick={() => void ponte.cancelarEntrada()}>
            Cancelar
          </button>
        </>
      ) : (
        <button
          type="button"
          className="botao-leve"
          disabled={Boolean(ocupado)}
          onClick={() => setComSenha(!comSenha)}
        >
          {comSenha ? 'Entrar com o Google' : 'Usar uma senha de app'}
        </button>
      )}
      {erro && (
        <p role="alert" className="text-perigo">
          {erro}
        </p>
      )}
      {comando && (
        <section className="flex flex-col gap-2" aria-label="Autorizar este celular">
          <p role="alert">
            Falta autorizar este celular. No servidor, dentro da pasta da nuvem, rode o comando
            abaixo e depois entre de novo. Ele não contém segredo.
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
