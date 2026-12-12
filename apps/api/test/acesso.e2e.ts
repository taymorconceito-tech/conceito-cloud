import { afterAll, beforeAll, describe, expect, it, jest } from '@jest/globals';
import { createHash, randomBytes } from 'node:crypto';
import argon2 from 'argon2';
import request from 'supertest';
import { UsuariosService } from '../src/acesso/usuarios.service.js';
import { Sessao, SenhaApp, Usuario } from '../src/banco/entidades.js';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';

const SENHA = 'uma senha de emergencia';
let t: AppDeTeste;
let usuarios: UsuariosService;

beforeAll(async () => {
  const hash = Buffer.from(await argon2.hash(SENHA)).toString('base64');
  t = await criarAppDeTeste({ EMERGENCIA_SENHA_HASH: hash });
  usuarios = t.app.get(UsuariosService);
});
afterAll(() => t?.fechar());

const post = (url: string, corpo: object) =>
  request(t.http).post(`/api/v1/auth/${url}`).set('X-Conceito-CSRF', '1').send(corpo);
const cookieDe = (r: request.Response) => r.get('Set-Cookie')?.[0] ?? '';

describe('usuários', () => {
  it('normaliza o e-mail e não cria duplicado', async () => {
    const u = await usuarios.criar({ email: ' Ana@Exemplo.COM ', nome: 'Ana' });
    expect(u.email).toBe('ana@exemplo.com');
    await expect(usuarios.criar({ email: 'ANA@exemplo.com', nome: 'x' })).rejects.toMatchObject({
      code: 'usuario_existe',
    });
    await expect(usuarios.criar({ email: 'sem-arroba', nome: 'x' })).rejects.toMatchObject({
      code: 'email_invalido',
    });
  });
});

describe('guard global', () => {
  it('recusa rota sem credencial e deixa passar a pública', async () => {
    const r = await request(t.http).get('/api/v1/auth/session');
    expect(r.status).toBe(401);
    expect(r.body).toEqual({ code: 'nao_autenticado', message: 'Entre para continuar' });
    expect((await request(t.http).get('/health')).status).toBe(200);
  });
});

describe('login com Google', () => {
  it('e-mail autorizado recebe um cookie seguro que autentica', async () => {
    await usuarios.criar({ email: 'bia@exemplo.com', nome: 'Bia' });
    const r = await post('session', { idToken: t.google.emitir('Bia@exemplo.com') });
    expect(r.status).toBe(200);
    expect(r.body).toMatchObject({ email: 'bia@exemplo.com', papel: 'membro' });
    const cookie = cookieDe(r);
    for (const parte of ['__Host-sessao=', 'HttpOnly', 'Secure', 'SameSite=Lax', 'Path=/']) {
      expect(cookie).toContain(parte);
    }
    const eu = await request(t.http).get('/api/v1/auth/session').set('Cookie', cookie);
    expect(eu.body.email).toBe('bia@exemplo.com');

    const u = await t.banco.getRepository(Usuario).findOneByOrFail({ email: 'bia@exemplo.com' });
    expect(u.firebaseUid).toBe('uid-Bia@exemplo.com');
  });

  it('recusa outra conta do Google com o mesmo e-mail depois do vínculo', async () => {
    const idToken = t.google.emitir('bia@exemplo.com', { uid: 'outra-conta' });
    expect((await post('session', { idToken })).status).toBe(403);
  });

  it.each([
    ['e-mail fora da lista', 'intruso@exemplo.com', {}],
    ['e-mail não verificado', 'ana@exemplo.com', { emailVerificado: false }],
    ['outro provedor', 'ana@exemplo.com', { provedor: 'password' }],
  ])('recusa com 403: %s', async (_, email, extra) => {
    const r = await post('session', { idToken: t.google.emitir(email, extra) });
    expect(r.status).toBe(403);
    expect(r.body.code).toBe('acesso_nao_autorizado');
    expect(cookieDe(r)).toBe('');
    expect(await usuarios.porEmail('intruso@exemplo.com')).toBeNull();
  });

  it('recusa com 401 token inválido e login antigo, e com 400 corpo vazio', async () => {
    expect((await post('session', { idToken: 'inventado' })).status).toBe(401);
    const velho = t.google.emitir('ana@exemplo.com', {
      autenticadoEm: new Date(Date.now() - 3_600_000),
    });
    expect((await post('session', { idToken: velho })).status).toBe(401);
    expect((await post('session', {})).status).toBe(400);
  });

  it('usuário desativado perde o acesso na hora', async () => {
    const { usuario, cliente } = await t.entrar('saiu@exemplo.com');
    expect((await cliente.get('/api/v1/auth/session')).status).toBe(200);
    await t.banco.getRepository(Usuario).update(usuario.id, { ativo: false });
    expect((await cliente.get('/api/v1/auth/session')).status).toBe(401);
  });
});

describe('sessão', () => {
  it('vence, e renova quando usada', async () => {
    const { usuario, cliente } = await t.entrar('carla@exemplo.com');
    const repo = t.banco.getRepository(Sessao);
    const amanha = new Date(Date.now() + 86_400_000);
    await repo.update(
      { userId: usuario.id },
      { ultimoUso: new Date(Date.now() - 7_200_000), expiraEm: amanha },
    );
    const r = await cliente.get('/api/v1/auth/session');
    expect(cookieDe(r)).toContain('__Host-sessao=');
    const s = await repo.findOneByOrFail({ userId: usuario.id });
    expect(s.expiraEm.getTime()).toBeGreaterThan(amanha.getTime());

    await repo.update({ userId: usuario.id }, { expiraEm: new Date(Date.now() - 1000) });
    expect((await cliente.get('/api/v1/auth/session')).status).toBe(401);
  });

  it('logout encerra a sessão no servidor', async () => {
    const { cliente } = await t.entrar('davi@exemplo.com');
    const r = await cliente.post('/api/v1/auth/logout');
    expect(r.status).toBe(204);
    expect(cookieDe(r)).toContain('Expires=Thu, 01 Jan 1970');
    expect((await cliente.get('/api/v1/auth/session')).status).toBe(401);
  });

  it('exige o cabeçalho anti-CSRF para mudar dados', async () => {
    const { cookie } = await t.entrar('eva@exemplo.com');
    const r = await request(t.http).post('/api/v1/auth/logout').set('Cookie', cookie);
    expect(r.status).toBe(403);
    expect(r.body.code).toBe('csrf');
    const login = await request(t.http).post('/api/v1/auth/session').send({ idToken: 'x' });
    expect(login.status).toBe(403);
  });

  it('lista as próprias sessões e não encerra a de outra pessoa', async () => {
    const a = await t.entrar('fabio@exemplo.com');
    const b = await t.entrar('gil@exemplo.com');
    const lista = (await a.cliente.get('/api/v1/auth/sessoes')).body;
    expect(lista).toHaveLength(1);
    expect(lista[0].atual).toBe(true);
    expect((await b.cliente.delete(`/api/v1/auth/sessoes/${lista[0].id}`)).status).toBe(404);
    expect((await a.cliente.delete(`/api/v1/auth/sessoes/${lista[0].id}`)).status).toBe(204);
    expect((await a.cliente.get('/api/v1/auth/session')).status).toBe(401);
  });
});

describe('senhas de app', () => {
  it('autentica por Basic, não mostra o hash e para de valer quando revogada', async () => {
    const { usuario, cliente } = await t.entrar('hugo@exemplo.com');
    const criada = await cliente.post('/api/v1/auth/senhas-app').send({ nome: 'Notebook' });
    expect(criada.status).toBe(201);
    const { id, senha } = criada.body;
    const basic = () => request(t.http).get('/api/v1/auth/session').auth('Hugo@exemplo.com', senha);

    const varias = await Promise.all(Array.from({ length: 12 }, basic));
    expect(varias.map((r) => r.status)).toEqual(Array(12).fill(200));

    const lista = await cliente.get('/api/v1/auth/senhas-app');
    expect(lista.body).toEqual([
      { id, nome: 'Notebook', criadaEm: expect.any(String), ultimoUso: expect.any(String) },
    ]);
    const salvo = await t.banco.getRepository(SenhaApp).findOneByOrFail({ userId: usuario.id });
    expect(salvo.hash).toMatch(/^\$argon2id\$/);

    expect((await cliente.delete(`/api/v1/auth/senhas-app/${id}`)).status).toBe(204);
    expect((await basic()).status).toBe(401);
    expect((await cliente.get('/api/v1/auth/senhas-app')).body).toEqual([]);
  });

  it('um dispositivo não cria outras senhas', async () => {
    const { cliente } = await t.entrar('iris@exemplo.com');
    const { senha } = (await cliente.post('/api/v1/auth/senhas-app').send({ nome: 'PC' })).body;
    const r = await request(t.http)
      .post('/api/v1/auth/senhas-app')
      .auth('iris@exemplo.com', senha)
      .set('X-Conceito-CSRF', '1')
      .send({ nome: 'outra' });
    expect(r.status).toBe(403);
  });

  it('bloqueia depois de 5 senhas erradas, mesmo enviadas juntas', async () => {
    await usuarios.criar({ email: 'joao@exemplo.com', nome: 'João' });
    const rs = await Promise.all(
      Array.from({ length: 10 }, (_, i) =>
        request(t.http).get('/api/v1/auth/session').auth('joao@exemplo.com', `errada-${i}`),
      ),
    );
    const status = rs.map((r) => r.status);
    expect(status.filter((s) => s === 401)).toHaveLength(5);
    expect(status.filter((s) => s === 429)).toHaveLength(5);
  });
});

describe('ligar um computador pelo navegador', () => {
  const novo = () => {
    const verificador = randomBytes(32).toString('base64url');
    return { verificador, desafio: createHash('sha256').update(verificador).digest('base64url') };
  };
  const trocar = (codigo: string, verificador: string) =>
    post('computador/trocar', { codigo, verificador });

  it('o código vira uma senha de app, uma vez só e só para quem começou', async () => {
    const { cliente } = await t.entrar('lia@exemplo.com');
    const pedir = async (desafio: string) => {
      const r = await cliente.post('/api/v1/auth/computador').send({ nome: 'PC da Lia', desafio });
      expect(r.status).toBe(200);
      return r.body.codigo as string;
    };
    const { verificador, desafio } = novo();
    const codigo = await pedir(desafio);
    // Autorizar ainda não cria nada: quem desiste não deixa senha para trás.
    expect((await cliente.get('/api/v1/auth/senhas-app')).body).toEqual([]);

    const ok = await trocar(codigo, verificador);
    expect(ok.status).toBe(201);
    expect(ok.body).toMatchObject({ usuario: 'lia@exemplo.com', nome: 'PC da Lia' });
    const eu = await request(t.http)
      .get('/api/v1/auth/session')
      .auth(ok.body.usuario, ok.body.senha);
    expect(eu.body.email).toBe('lia@exemplo.com');
    expect((await trocar(codigo, verificador)).status).toBe(400);

    const outro = await pedir(desafio);
    expect((await trocar(outro, novo().verificador)).status).toBe(400);
    expect((await trocar(outro, verificador)).status).toBe(400);
  });

  it('o código vence, e não vale para quem foi desativado', async () => {
    const { cliente } = await t.entrar('mia@exemplo.com');
    const { verificador, desafio } = novo();
    const pedir = async () =>
      (await cliente.post('/api/v1/auth/computador').send({ nome: 'PC', desafio })).body.codigo;
    const velho = await pedir();
    const relogio = jest.spyOn(Date, 'now').mockReturnValue(Date.now() + 3 * 60_000);
    const vencido = await trocar(velho, verificador);
    relogio.mockRestore();
    expect(vencido.status).toBe(400);

    const codigo = await pedir();
    await usuarios.desativar('mia@exemplo.com');
    expect((await trocar(codigo, verificador)).status).toBe(400);
  });

  it('exige uma sessão do navegador e o cabeçalho anti-CSRF', async () => {
    const { cliente } = await t.entrar('nei@exemplo.com');
    const { senha } = (await cliente.post('/api/v1/auth/senhas-app').send({ nome: 'PC' })).body;
    const corpo = { nome: 'outro', desafio: novo().desafio };
    expect((await post('computador', corpo)).status).toBe(401);
    expect((await post('computador', corpo).auth('nei@exemplo.com', senha)).status).toBe(403);
    const semCsrf = await request(t.http)
      .post('/api/v1/auth/computador/trocar')
      .send({ codigo: 'x', verificador: 'x'.repeat(43) });
    expect(semCsrf.status).toBe(403);
  });
});

describe('desativar', () => {
  it('encerra as sessões e revoga as senhas de app; reativar não as devolve', async () => {
    const { cliente } = await t.entrar('desligado@exemplo.com');
    const { usuario, senha } = (await cliente.post('/api/v1/auth/senhas-app').send({ nome: 'pc' }))
      .body;
    const comSenha = () => request(t.http).get('/api/v1/auth/session').auth(usuario, senha);
    expect((await comSenha()).status).toBe(200);
    expect(await usuarios.desativar('DESLIGADO@exemplo.com')).toBe(true);
    expect((await cliente.get('/api/v1/auth/session')).status).toBe(401);
    expect((await comSenha()).status).toBe(401);
    expect(await usuarios.reativar('desligado@exemplo.com')).toBe(true);
    expect((await comSenha()).status).toBe(401);
    expect(await usuarios.desativar('ninguem@exemplo.com')).toBe(false);
  });
});

describe('acesso de emergência', () => {
  const entrar = (email: string, senha: string) => post('emergencia', { email, senha });

  it('só o administrador entra, e 5 erros bloqueiam até a senha certa', async () => {
    await usuarios.criar({ email: 'chefe@exemplo.com', nome: 'Chefe', papel: 'admin' });
    const ok = await entrar('chefe@exemplo.com', SENHA);
    expect(ok.status).toBe(200);
    expect(cookieDe(ok)).toContain('__Host-sessao=');

    expect((await entrar('ana@exemplo.com', SENHA)).status).toBe(401);
    for (let i = 0; i < 4; i++) {
      expect((await entrar('chefe@exemplo.com', 'errada')).status).toBe(401);
    }
    expect((await entrar('chefe@exemplo.com', SENHA)).status).toBe(429);
    // De outro aparelho a senha certa continua valendo.
    const outro = post('emergencia', { email: 'chefe@exemplo.com', senha: SENHA });
    expect((await outro.set('X-Forwarded-For', '100.64.0.9')).status).toBe(200);

    await t.banco.query(`UPDATE login_attempts SET bloqueado_ate = now() - interval '1 second'`);
    expect((await entrar('chefe@exemplo.com', SENHA)).status).toBe(200);
  });

  it('desligado responde 404', async () => {
    const outro = await criarAppDeTeste();
    try {
      const r = await request(outro.http)
        .post('/api/v1/auth/emergencia')
        .set('X-Conceito-CSRF', '1')
        .send({ email: 'a@b.c', senha: 'x' });
      expect(r.status).toBe(404);
    } finally {
      await outro.fechar();
    }
  });
});
