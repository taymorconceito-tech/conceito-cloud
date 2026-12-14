package cloud.conceito.celular

import android.content.Context
import cloud.conceito.motor.Acesso
import cloud.conceito.motor.Destino
import cloud.conceito.motor.Nuvem
import cloud.conceito.motor.Tunel
import cloud.conceito.motor.lerDestino
import cloud.conceito.motor.normalizarServidor
import cloud.conceito.tailnet.Porta

/** A nuvem ao alcance: por SSH, direto ou pela rede do Tailscale, ou por um endereço https. */
class Ligacao private constructor(val nuvem: Nuvem, private val tunel: Tunel?, private val porta: Porta?, val noNavegador: String) : AutoCloseable {
    override fun close() {
        nuvem.fechar()
        tunel?.close()
        porta?.fechar()
    }

    companion object {
        fun abrir(ctx: Context, cofre: Cofre, c: Conta, pessoa: Pessoa? = null): Ligacao = abrir(ctx, cofre, c.modo, c.servidor, Acesso(c.email, c.senha), pessoa)

        /** [acesso] nulo: ainda sem conta, para entrar pelo navegador. Sem [pessoa], não pede login ao Tailscale. */
        fun abrir(ctx: Context, cofre: Cofre, modo: String, servidor: String, acesso: Acesso?, pessoa: Pessoa? = null): Ligacao {
            if (modo == "https") return normalizarServidor(servidor).let { Ligacao(Nuvem(it, acesso), null, null, it) }
            val destino = lerDestino(servidor)
            val porta = if (modo == "tailscale") Tailscale.abrir(ctx, destino, pessoa) else null
            try {
                val por = porta?.let { Destino("127.0.0.1", it.numero().toInt()) } ?: destino
                val tunel = Tunel.abrir(destino, cofre.chave().privada, cofre.identidade(destino.toString()), por) {
                    cofre.guardarIdentidade(destino.toString(), it)
                }
                return Ligacao(Nuvem(tunel.base, acesso), tunel, porta, tunel.baseNoNavegador)
            } catch (e: Exception) {
                porta?.fechar()
                throw e
            }
        }
    }
}
