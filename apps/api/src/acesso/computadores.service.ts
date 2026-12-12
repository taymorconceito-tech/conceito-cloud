import { randomBytes } from 'node:crypto';
import { Injectable } from '@nestjs/common';
import type { Usuario } from '../banco/entidades.js';
import { sha256 } from './sessoes.service.js';
import { UsuariosService } from './usuarios.service.js';

const VALIDADE = 2 * 60_000;

interface Espera {
  email: string;
  nome: string;
  desafio: string;
  ate: number;
}

/**
 * Liga o programa do computador a quem já entrou no navegador, sem digitar senha. O navegador
 * recebe um código de uso único e o entrega ao programa, que prova ser quem começou o pedido com o
 * segredo por trás do desafio (PKCE, RFC 7636). Os códigos ficam só na memória: se a api reiniciar
 * nesses dois minutos, basta clicar de novo.
 */
@Injectable()
export class ComputadoresService {
  private readonly esperas = new Map<string, Espera>();

  constructor(private readonly usuarios: UsuariosService) {}

  autorizar(usuario: Usuario, desafio: string, nome: string): string {
    const agora = Date.now();
    for (const [chave, e] of this.esperas) if (e.ate <= agora) this.esperas.delete(chave);
    const codigo = randomBytes(32).toString('base64url');
    this.esperas.set(sha256(codigo), {
      email: usuario.email,
      nome,
      desafio,
      ate: agora + VALIDADE,
    });
    return codigo;
  }

  /** O código vale uma vez só, mesmo quando o verificador está errado. */
  async resgatar(
    codigo: string,
    verificador: string,
  ): Promise<{ usuario: Usuario; nome: string } | null> {
    const chave = sha256(codigo);
    const espera = this.esperas.get(chave);
    this.esperas.delete(chave);
    if (!espera || espera.ate <= Date.now()) return null;
    if (sha256(verificador, 'base64url') !== espera.desafio) return null;
    // Quem foi desativado nesse meio-tempo não entra.
    const usuario = await this.usuarios.porEmail(espera.email);
    return usuario && { usuario, nome: espera.nome };
  }
}
