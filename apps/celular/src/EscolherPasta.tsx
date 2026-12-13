import { useEffect, useState } from 'react';
import { comoErro, ponte } from './ponte';

const WHATSAPP = 'Android/media/com.whatsapp/WhatsApp/Media';
const SUGESTOES = [
  { nome: 'Câmera', caminho: 'DCIM/Camera', destino: 'Celular/Camera' },
  {
    nome: 'WhatsApp, imagens',
    caminho: `${WHATSAPP}/WhatsApp Images`,
    destino: 'Celular/WhatsApp Imagens',
  },
  {
    nome: 'WhatsApp, vídeos',
    caminho: `${WHATSAPP}/WhatsApp Video`,
    destino: 'Celular/WhatsApp Videos',
  },
];

export function EscolherPasta({ aoFechar }: { aoFechar: () => void }) {
  const [caminho, setCaminho] = useState('');
  const [conteudo, setConteudo] = useState<{ arquivos: number; pastas: string[] }>();
  const [espacos, setEspacos] = useState<{ id: string; tipo: string; nome: string }[]>([]);
  const [espacoId, setEspacoId] = useState('');
  const [destino, setDestino] = useState<string>();
  const [subpastas, setSubpastas] = useState(false);
  const [erro, setErro] = useState('');
  const [ocupado, setOcupado] = useState(false);

  useEffect(() => {
    ponte.espacos().then(
      ({ espacos }) => {
        setEspacos(espacos);
        setEspacoId(espacos.find((e) => e.tipo === 'pessoal')?.id ?? '');
      },
      (e) => setErro(comoErro(e).message),
    );
  }, []);

  useEffect(() => {
    let vale = true;
    ponte.listarPastas({ caminho }).then(
      (c) => vale && setConteudo(c),
      (e) => vale && setErro(comoErro(e).message),
    );
    return () => {
      vale = false;
    };
  }, [caminho]);

  const abrir = (novo: string) => {
    setErro('');
    setConteudo(undefined);
    setCaminho(novo);
  };

  async function incluir() {
    setOcupado(true);
    setErro('');
    try {
      await ponte.incluirPasta({ caminho, espacoId, destino: destino!, subpastas });
      aoFechar();
    } catch (e) {
      setErro(comoErro(e).message);
    } finally {
      setOcupado(false);
    }
  }

  const aviso = erro && (
    <p role="alert" className="text-perigo">
      {erro}
    </p>
  );

  if (destino !== undefined) {
    return (
      <section className="cartao" aria-label="Destino">
        <h2 className="font-semibold break-words">{caminho}</h2>
        <label>
          Espaço na nuvem
          <select className="campo" value={espacoId} onChange={(e) => setEspacoId(e.target.value)}>
            {espacos.map((e) => (
              <option key={e.id} value={e.id}>
                {e.nome}
              </option>
            ))}
          </select>
        </label>
        {espacos.find((e) => e.id === espacoId)?.tipo === 'empresa' && (
          <p role="alert" className="text-perigo">
            Tudo desta pasta poderá ser visto por todos da empresa.
          </p>
        )}
        <label>
          Pasta na nuvem
          <input className="campo" value={destino} onChange={(e) => setDestino(e.target.value)} />
        </label>
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            checked={subpastas}
            onChange={(e) => setSubpastas(e.target.checked)}
          />
          Incluir as subpastas
        </label>
        <p className="text-suave text-sm">
          Vai tudo o que já está na pasta e o que aparecer nela depois.
        </p>
        {aviso}
        <button
          className="botao"
          disabled={ocupado || !espacoId || !destino.trim()}
          onClick={() => void incluir()}
        >
          Enviar esta pasta
        </button>
        <button className="botao-leve" onClick={() => setDestino(undefined)}>
          Voltar
        </button>
      </section>
    );
  }

  return (
    <section className="cartao" aria-label="Escolher pasta">
      <h2 className="font-semibold">Qual pasta enviar?</h2>
      {caminho === '' &&
        SUGESTOES.map((s) => (
          <button
            key={s.caminho}
            className="botao-leve text-left"
            onClick={() => {
              abrir(s.caminho);
              setDestino(s.destino);
            }}
          >
            {s.nome}
          </button>
        ))}
      <p className="text-suave text-sm break-words">
        {caminho ? `Em ${caminho}` : 'Ou procure no celular:'}
        {conteudo && caminho && `, ${conteudo.arquivos} arquivos`}
      </p>
      {aviso}
      {caminho && (
        <>
          <button
            className="botao"
            disabled={!conteudo}
            onClick={() => setDestino(`Celular/${caminho.split('/').pop()}`)}
          >
            Usar esta pasta
          </button>
          <button
            className="botao-leve text-left"
            onClick={() => abrir(caminho.split('/').slice(0, -1).join('/'))}
          >
            ↑ Pasta de cima
          </button>
        </>
      )}
      {conteudo?.pastas.map((p) => (
        <button
          key={p}
          className="border-linha min-h-11 border-b text-left break-words"
          onClick={() => abrir(caminho ? `${caminho}/${p}` : p)}
        >
          {p}
        </button>
      ))}
      <button className="botao-leve" onClick={aoFechar}>
        Cancelar
      </button>
    </section>
  );
}
