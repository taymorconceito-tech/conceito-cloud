import type { Item, LinkCriado } from '@conceito/shared';
import { useState, type FormEvent } from 'react';
import { api, peloTunel } from '../comum/api';
import { useAvisar, useTentar } from '../comum/Avisos';
import { Dialogo } from '../comum/Dialogo';
import { dataHora } from '../comum/formato';

/** Link temporário para quem não usa a nuvem. O endereço aparece uma vez só. */
export function CriarLink({ item, aoFechar }: { item: Item; aoFechar: () => void }) {
  const tentar = useTentar();
  const avisar = useAvisar();
  const [link, setLink] = useState<LinkCriado | null>(null);
  const [ocupado, setOcupado] = useState(false);
  const [soAqui, setSoAqui] = useState(false);

  const criar = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    const senha = String(f.get('senha'));
    setOcupado(true);
    await tentar(async () => {
      const corpo = { horas: Number(f.get('horas')), ...(senha && { senha }) };
      const novo = await api<LinkCriado>(`/itens/${item.id}/links`, { metodo: 'POST', corpo });
      // Sem LINKS_URL no servidor, vem só o caminho.
      setSoAqui(novo.url.startsWith('/') && peloTunel());
      setLink({ ...novo, url: new URL(novo.url, location.origin).href });
    });
    setOcupado(false);
  };

  return (
    <Dialogo titulo={`Link para ${item.nome}`} aoFechar={aoFechar}>
      {link ? (
        <>
          {soAqui && (
            <p role="alert" className="text-perigo mb-3 text-sm">
              Este link só abre neste computador. Para mandar a alguém de fora, o servidor precisa
              do Tailscale.
            </p>
          )}
          <p className="text-sm">
            Copie agora: o endereço não aparece de novo. Ele abre em até 1 minuto e vale até{' '}
            {dataHora(link.expiraEm)}.
          </p>
          <p className="bg-realce mt-3 rounded-md p-3 font-mono text-sm break-all select-all">
            {link.url}
          </p>
          {link.comSenha && (
            <p className="text-suave mt-3 text-sm">Envie a senha por outro meio, não junto.</p>
          )}
          <button
            className="botao botao-principal mt-4 w-full"
            onClick={() =>
              void navigator.clipboard.writeText(link.url).then(
                () => avisar('Link copiado'),
                () => avisar('Não deu para copiar. Selecione o link e copie à mão', true),
              )
            }
          >
            Copiar link
          </button>
        </>
      ) : (
        <form onSubmit={(e) => void criar(e)} className="flex flex-col gap-4">
          <p className="text-suave text-sm">
            Quem tiver o link baixa {item.tipo === 'pasta' ? 'a pasta inteira' : 'o arquivo'} sem
            precisar de conta. Para cancelar antes do prazo, vá em Configurações.
          </p>
          <label className="text-sm">
            Vale por
            <select className="campo mt-1" name="horas" defaultValue="24">
              <option value="24">1 dia</option>
              <option value="72">3 dias</option>
              <option value="168">7 dias</option>
            </select>
          </label>
          <label className="text-sm">
            Senha (opcional)
            <input
              className="campo mt-1"
              name="senha"
              type="text"
              autoComplete="off"
              minLength={6}
              maxLength={200}
            />
          </label>
          <button className="botao botao-principal" disabled={ocupado}>
            Criar link
          </button>
        </form>
      )}
    </Dialogo>
  );
}
