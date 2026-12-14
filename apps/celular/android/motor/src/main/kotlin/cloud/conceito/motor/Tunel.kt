package cloud.conceito.motor

import com.jcraft.jsch.HostKey
import com.jcraft.jsch.HostKeyRepository
import com.jcraft.jsch.JSch
import com.jcraft.jsch.JSchException
import com.jcraft.jsch.KeyPair
import com.jcraft.jsch.Session
import com.jcraft.jsch.UserInfo
import java.io.ByteArrayOutputStream
import java.net.UnknownHostException
import java.security.MessageDigest
import java.util.Base64

/** O servidor respondeu, mas ainda não conhece a chave deste celular. */
class NaoAutorizado : IllegalStateException("O servidor ainda não autorizou este celular")

/** A identidade do servidor não é a da primeira vez. Pode ser alguém no meio do caminho. */
class ServidorMudou : IllegalStateException("O servidor não é o mesmo da primeira vez. Não continue antes de falar com quem cuida da nuvem")

data class Destino(val maquina: String, val porta: Int) {
    override fun toString() = if (porta == 22) maquina else "$maquina:$porta"
}

private val MAQUINA = Regex("^[A-Za-z0-9]([A-Za-z0-9._-]{0,251}[A-Za-z0-9])?$")

/** Aceita `maquina`, `maquina:porta` e `usuario@maquina`. O usuário é ignorado: o túnel tem o dele. */
fun lerDestino(bruto: String): Destino {
    val s = bruto.trim().removePrefix("ssh://").removePrefix("ssh ").trim().trimEnd('/').substringAfterLast('@')
    val maquina = s.substringBefore(':')
    val porta = if (':' in s) s.substringAfter(':').toIntOrNull() else 22
    require(MAQUINA.matches(maquina)) { "Endereço do servidor inválido. Use o IP ou o nome, como em 203.0.113.10" }
    require(porta != null && porta in 1..65535) { "Porta inválida no endereço do servidor" }
    return Destino(maquina.lowercase(), porta)
}

class Chave(val privada: ByteArray, val publica: String)

/**
 * Leva o app até a nuvem por SSH, como o programa do Windows (ADR 0011). A chave só alcança a porta da
 * nuvem: não dá terminal nem arquivos do servidor.
 */
class Tunel private constructor(private val sessao: Session, val porta: Int, val identidade: String) : AutoCloseable {
    val base get() = "http://127.0.0.1:$porta"
    /** O login do Google só aceita `localhost`, e não o número. */
    val baseNoNavegador get() = "http://localhost:$porta"
    val vivo get() = sessao.isConnected

    override fun close() = sessao.disconnect()

    companion object {
        private const val USUARIO = "conceito-nuvem"
        private const val PORTA_DA_NUVEM = 18080

        init {
            // As versões do Java para Ed25519 e X25519 não existem em todo Android.
            JSch.setConfig("keypairgen.eddsa", "com.jcraft.jsch.bc.KeyPairGenEdDSA")
            JSch.setConfig("keypairgen_fromprivate.eddsa", "com.jcraft.jsch.bc.KeyPairGenEdDSA")
            JSch.setConfig("ssh-ed25519", "com.jcraft.jsch.bc.SignatureEd25519")
            JSch.setConfig("xdh", "com.jcraft.jsch.bc.XDH")
        }

        fun gerarChave(): Chave {
            val par = KeyPair.genKeyPair(JSch(), KeyPair.ED25519)
            val privada = ByteArrayOutputStream().also { par.writeOpenSSHv1PrivateKey(it, null) }.toByteArray()
            val publica = "ssh-ed25519 " + Base64.getEncoder().encodeToString(par.publicKeyBlob)
            par.dispose()
            return Chave(privada, publica)
        }

        /**
         * [conhecida] é a identidade vista na primeira vez (`tipo base64`), ou nula. [aoVer] a recebe
         * mesmo quando o servidor recusa a chave: ela vai no comando de autorização. [por] é onde se conecta
         * de fato, quando outra rede leva até o destino.
         */
        fun abrir(destino: Destino, privada: ByteArray, conhecida: String?, por: Destino = destino, aoVer: (String) -> Unit): Tunel {
            val jsch = JSch()
            jsch.addIdentity("celular", privada, null, null)
            val guarda = Conhecido(conhecida)
            jsch.hostKeyRepository = guarda
            val s = jsch.getSession(USUARIO, por.maquina, por.porta)
            s.setConfig("StrictHostKeyChecking", "yes")
            s.setConfig("PreferredAuthentications", "publickey")
            // O mesmo tipo da primeira vez: o servidor tem várias chaves, e outra pareceria outro servidor.
            conhecida?.substringBefore(' ')?.let { tipo ->
                s.setConfig("server_host_key", if (tipo == "ssh-rsa") "rsa-sha2-512,rsa-sha2-256" else tipo)
            }
            s.serverAliveInterval = 20_000
            s.serverAliveCountMax = 3
            try {
                s.connect(20_000)
                guarda.vista?.let(aoVer)
                val porta = s.setPortForwardingL("127.0.0.1", 0, "127.0.0.1", PORTA_DA_NUVEM)
                return Tunel(s, porta, guarda.vista.orEmpty())
            } catch (e: JSchException) {
                s.disconnect()
                if (guarda.mudou) throw ServidorMudou()
                guarda.vista?.let(aoVer)
                if (e.message.orEmpty().startsWith("Auth ", true)) throw NaoAutorizado()
                throw SemConexao("não consegui falar com o servidor por SSH em $destino: ${motivo(e)}", e)
            }
        }

        /** O que a pessoa pode conferir; o texto técnico só quando não se sabe o que é. */
        private fun motivo(e: JSchException): String {
            val causas = generateSequence<Throwable>(e) { it.cause }.take(5).toList()
            val texto = causas.joinToString(" / ") { it.message ?: it.javaClass.simpleName }
            return when {
                causas.any { it is UnknownHostException } -> "esse endereço não existe. Confira se está escrito certo"
                texto.contains("refused", true) -> "o servidor está ligado, mas não aceita SSH nessa porta"
                texto.contains("timeout", true) || texto.contains("timed out", true) || texto.contains("unreachable", true) || texto.contains("No route", true) ->
                    "o celular não chegou até ele. Confira se está no Wi-Fi da mesma rede e sem VPN"
                else -> texto
            }
        }

        /** Como o ssh-keygen mostra. */
        fun impressao(identidade: String): String {
            val chave = Base64.getDecoder().decode(identidade.substringAfter(' '))
            return "SHA256:" + Base64.getEncoder().withoutPadding().encodeToString(MessageDigest.getInstance("SHA-256").digest(chave))
        }

        /** O que se roda no servidor, uma vez, para autorizar este celular. Não contém segredo. */
        fun comando(nome: String, publica: String, identidade: String?): String {
            val limpo = nome.replace(Regex("[^A-Za-z0-9._-]+"), "-").trim('.', '_', '-').take(60).trimEnd('.', '_', '-').ifEmpty { "celular" }
            return "sudo bash scripts/acesso-ssh.sh autorizar $limpo \"$publica\"" + (identidade?.let { " " + impressao(it) } ?: "")
        }
    }

    private class Conhecido(val esperada: String?) : HostKeyRepository {
        var vista: String? = null
        var mudou = false

        override fun check(host: String?, key: ByteArray): Int {
            val tamanho = ((key[0].toInt() and 255) shl 24) or ((key[1].toInt() and 255) shl 16) or ((key[2].toInt() and 255) shl 8) or (key[3].toInt() and 255)
            val atual = String(key, 4, tamanho, Charsets.US_ASCII) + " " + Base64.getEncoder().encodeToString(key)
            if (esperada != null && esperada != atual) {
                mudou = true
                return HostKeyRepository.CHANGED
            }
            vista = atual
            return HostKeyRepository.OK
        }

        override fun add(hostkey: HostKey?, ui: UserInfo?) = Unit
        override fun remove(host: String?, type: String?) = Unit
        override fun remove(host: String?, type: String?, key: ByteArray?) = Unit
        override fun getKnownHostsRepositoryID(): String = "conceito"
        override fun getHostKey(): Array<HostKey> = emptyArray()
        override fun getHostKey(host: String?, type: String?): Array<HostKey> = emptyArray()
    }
}
