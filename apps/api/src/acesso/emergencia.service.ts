import { Inject, Injectable } from '@nestjs/common';
import argon2 from 'argon2';
import type { Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';
import { LimiteService } from './limite.service.js';
import { UsuariosService } from './usuarios.service.js';

@Injectable()
export class EmergenciaService {
  constructor(
    @Inject(AMBIENTE) private readonly env: Ambiente,
    private readonly limite: LimiteService,
    private readonly usuarios: UsuariosService,
  ) {}

  async entrar(email: string, senha: string, ip: string): Promise<Usuario> {
    const hash = this.env.EMERGENCIA_SENHA_HASH;
    // Desligado responde como rota inexistente.
    if (!hash) throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');

    // O teto geral é alto: com 5, qualquer um na rede manteria o acesso de emergência bloqueado.
    const chaves = [`emergencia:${ip}`, { chave: 'emergencia', max: 100 }];
    const usuario = await this.limite.tentar(chaves, async () => {
      const confere = await argon2.verify(Buffer.from(hash, 'base64').toString(), senha);
      const u = await this.usuarios.porEmail(email);
      return confere && u?.papel === 'admin' ? u : null;
    });
    if (!usuario) throw new ErroApp(401, 'credencial_invalida', 'E-mail ou senha incorretos');
    return usuario;
  }
}
