import type {
  LinkResumo,
  SenhaAppCriada,
  SenhaAppResumo,
  SessaoResumo,
  SituacaoDoBackup,
  UsoDoDisco,
} from '@conceito/shared';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { useUsuario } from '../acesso/AuthContext';
import { api } from '../comum/api';
import { useAvisar, useTentar } from '../comum/Avisos';
import { Dialogo } from '../comum/Dialogo';
import { contar, dataHora, tamanho } from '../comum/formato';

export function Configuracoes() {
  const usuario = useUsuario();
  const tentar = useTentar();
  const avisar = useAvisar();
  const consultas = useQueryClient();
  const senhas = useQuery({
    queryKey: ['senhas-app'],
    queryFn: () => api<SenhaAppResumo[]>('/auth/senhas-app'),
  });
  const sessoes = useQuery({
    queryKey: ['sessoes'],
    queryFn: () => api<SessaoResumo[]>('/auth/sessoes'),
  });
  const links = useQuery({ queryKey: ['links'], queryFn: () => api<LinkResumo[]>('/links') });
  const disco = useQuery({ queryKey: ['disco'], queryFn: () => api<UsoDoDisco>('/disco') });
  const backup = useQuery({
    queryKey: ['backup'],
    queryFn: () => api<SituacaoDoBackup>('/backup'),
  });
  const [nova, setNova] = useState<SenhaAppCriada | null>(null);

  const recarregar = (chave: string) => void consultas.invalidateQueries({ queryKey: [chave] });
  const criar = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = e.currentTarget;
    const nome = String(new FormData(form).get('nome'));
    await tentar(async () => {
      setNova(await api<SenhaAppCriada>('/auth/senhas-app', { metodo: 'POST', corpo: { nome } }));
      form.reset();
    });
    recarregar('senhas-app');
  };
  const remover = async (caminho: string, chave: string, texto: string) => {
    await tentar(() => api(caminho, { metodo: 'DELETE' }), texto);
    recarregar(chave);
  };

  return (
    <div className="max-w-2xl space-y-10">
      <section>
        <h1 className="text-lg font-semibold">Configurações</h1>
        <p className="text-suave text-sm">
          {usuario.nome} ({usuario.email})
        </p>
        {disco.data && (
          <p className={`mt-2 text-sm ${disco.data.alerta ? 'text-perigo font-medium' : ''}`}>
            {tamanho(disco.data.livre)} livres de {tamanho(disco.data.total)}
            {disco.data.alerta && '. O disco está quase cheio: esvazie a lixeira ou troque o disco'}
          </p>
        )}
        {backup.data && <Backup b={backup.data} />}
      </section>

      <section>
        <h2 className="font-semibold">Senhas de app</h2>
        <p className="text-suave mt-1 mb-4 text-sm">
          Para a unidade de rede, o rclone e o programa de sincronização. Crie uma por aparelho:
          assim você desliga um sem mexer nos outros.
        </p>
        <form onSubmit={(e) => void criar(e)} className="flex flex-wrap gap-3">
          <input
            className="campo flex-1 basis-48"
            name="nome"
            aria-label="Nome do aparelho"
            placeholder="Ex.: Notebook da sala"
            maxLength={100}
            required
          />
          <button className="botao botao-principal">Criar senha</button>
        </form>
        <ul className="divide-linha mt-3 divide-y">
          {senhas.data?.map((s) => (
            <li key={s.id} className="flex items-center gap-4 py-2 text-sm">
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{s.nome}</p>
                <p className="text-suave text-xs">
                  {s.ultimoUso ? `Usada em ${dataHora(s.ultimoUso)}` : 'Nunca usada'}
                </p>
              </div>
              <button
                className="text-perigo min-h-11"
                onClick={() =>
                  void remover(`/auth/senhas-app/${s.id}`, 'senhas-app', `${s.nome} foi desligado`)
                }
              >
                Revogar
              </button>
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h2 className="font-semibold">Links ativos</h2>
        {links.data?.length === 0 && (
          <p className="text-suave mt-1 text-sm">
            Nenhum. Para criar um, abra o menu de um arquivo ou pasta e escolha “Criar link”.
          </p>
        )}
        <ul className="divide-linha mt-2 divide-y">
          {links.data?.map((l) => (
            <li key={l.id} className="flex items-center gap-4 py-2 text-sm">
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{l.nome}</p>
                <p className="text-suave text-xs">
                  Até {dataHora(l.expiraEm)}, {l.comSenha ? 'com senha' : 'sem senha'},{' '}
                  {contar(l.downloads, 'download', 'downloads')}
                </p>
              </div>
              <button
                className="text-perigo min-h-11"
                aria-label={`Cancelar o link de ${l.nome}`}
                onClick={() => void remover(`/links/${l.id}`, 'links', 'Link cancelado')}
              >
                Cancelar
              </button>
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h2 className="font-semibold">Onde você está conectado</h2>
        <ul className="divide-linha mt-2 divide-y">
          {sessoes.data?.map((s) => (
            <li key={s.id} className="flex items-center gap-4 py-2 text-sm">
              <div className="min-w-0 flex-1">
                <p className="truncate">
                  {s.atual ? 'Este aparelho' : (s.navegador ?? 'Aparelho')}
                </p>
                <p className="text-suave text-xs">Último uso em {dataHora(s.ultimoUso)}</p>
              </div>
              {!s.atual && (
                <button
                  className="text-perigo min-h-11"
                  onClick={() =>
                    void remover(`/auth/sessoes/${s.id}`, 'sessoes', 'Aparelho desconectado')
                  }
                >
                  Desconectar
                </button>
              )}
            </li>
          ))}
        </ul>
      </section>

      {nova && (
        <Dialogo titulo="Senha criada" aoFechar={() => setNova(null)}>
          <p className="text-sm">Copie agora: ela não aparece de novo.</p>
          <dl className="mt-3 space-y-2 text-sm">
            <dt className="text-suave">Usuário</dt>
            <dd>{nova.usuario}</dd>
            <dt className="text-suave">Senha</dt>
            <dd className="bg-realce rounded-md p-3 font-mono break-all select-all">
              {nova.senha}
            </dd>
          </dl>
          <button
            className="botao botao-principal mt-4 w-full"
            onClick={() =>
              void navigator.clipboard.writeText(nova.senha).then(
                () => avisar('Senha copiada'),
                () => avisar('Não deu para copiar. Selecione a senha e copie à mão', true),
              )
            }
          >
            Copiar senha
          </button>
        </Dialogo>
      )}
    </div>
  );
}

function Backup({ b }: { b: SituacaoDoBackup }) {
  if (!b.ligado) {
    return (
      <p className="mt-2 text-sm">
        Backup desligado: se o disco do servidor quebrar, os arquivos se perdem. Quem cuida do
        servidor liga com <code>bash scripts/configurar-backup.sh</code>.
      </p>
    );
  }
  const onde = b.destino === 'servidor' ? ' em outro servidor' : b.destino ? ' em outro disco' : '';
  const ultimo = b.fim
    ? `Último backup${onde}: ${dataHora(b.fim)}`
    : 'Backup ligado, ainda sem a primeira cópia';
  const problema = b.falhou || (b.fim !== null && !b.emDia);
  return (
    <p className={`mt-2 text-sm ${problema ? 'text-perigo font-medium' : ''}`}>
      {ultimo}
      {problema && '. Há um problema com o backup: avise quem cuida do servidor'}
    </p>
  );
}
