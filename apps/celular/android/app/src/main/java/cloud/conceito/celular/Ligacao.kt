package cloud.conceito.celular

import cloud.conceito.motor.Acesso
import cloud.conceito.motor.Nuvem
import cloud.conceito.motor.Tunel
import cloud.conceito.motor.lerDestino
import cloud.conceito.motor.normalizarServidor

/** A nuvem ao alcance, pelo túnel SSH ou por um endereço https. */
class Ligacao private constructor(val nuvem: Nuvem, private val tunel: Tunel?, val noNavegador: String) : AutoCloseable {
    override fun close() {
        nuvem.fechar()
        tunel?.close()
    }

    companion object {
        fun abrir(cofre: Cofre, c: Conta): Ligacao = abrir(cofre, c.modo, c.servidor, Acesso(c.email, c.senha))

        /** [acesso] nulo: ainda sem conta, para entrar pelo navegador. */
        fun abrir(cofre: Cofre, modo: String, servidor: String, acesso: Acesso?): Ligacao {
            if (modo != "ssh") return normalizarServidor(servidor).let { Ligacao(Nuvem(it, acesso), null, it) }
            val destino = lerDestino(servidor)
            val tunel = Tunel.abrir(destino, cofre.chave().privada, cofre.identidade(destino.toString())) {
                cofre.guardarIdentidade(destino.toString(), it)
            }
            return Ligacao(Nuvem(tunel.base, acesso), tunel, tunel.baseNoNavegador)
        }
    }
}
