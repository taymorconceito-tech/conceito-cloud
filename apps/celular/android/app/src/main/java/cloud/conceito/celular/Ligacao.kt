package cloud.conceito.celular

import cloud.conceito.motor.Nuvem
import cloud.conceito.motor.Tunel
import cloud.conceito.motor.lerDestino
import cloud.conceito.motor.normalizarServidor

/** A nuvem ao alcance, pelo túnel SSH ou por um endereço https. */
class Ligacao private constructor(val nuvem: Nuvem, private val tunel: Tunel?) : AutoCloseable {
    override fun close() {
        nuvem.fechar()
        tunel?.close()
    }

    companion object {
        fun abrir(cofre: Cofre, c: Conta): Ligacao {
            if (c.modo != "ssh") return Ligacao(Nuvem(normalizarServidor(c.servidor), c.email, c.senha), null)
            val destino = lerDestino(c.servidor)
            val tunel = Tunel.abrir(destino, cofre.chave().privada, cofre.identidade(destino.toString())) {
                cofre.guardarIdentidade(destino.toString(), it)
            }
            return Ligacao(Nuvem(tunel.base, c.email, c.senha), tunel)
        }
    }
}
