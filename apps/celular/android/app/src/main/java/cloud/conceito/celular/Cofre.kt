package cloud.conceito.celular

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import cloud.conceito.motor.Chave
import cloud.conceito.motor.Quando
import cloud.conceito.motor.RegraDeLimpeza
import cloud.conceito.motor.Regras
import cloud.conceito.motor.Tunel
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** Como chegar à nuvem e com que conta. `ssh`, `tailscale` (SSH pela rede dele) ou `https`. */
data class Conta(val modo: String, val servidor: String, val email: String, val senha: String)

/** Configuração do app. A senha e a chave do SSH ficam cifradas com uma chave que não sai do Android Keystore. */
class Cofre(ctx: Context) {
    private val p = ctx.applicationContext.getSharedPreferences("conta", Context.MODE_PRIVATE)

    var conta: Conta?
        get() {
            val senha = decifrar(p.getString("senha", null)) ?: return null
            return Conta(p.getString("modo", "")!!, p.getString("servidor", "")!!, p.getString("email", "")!!, String(senha))
        }
        set(c) {
            p.edit().apply {
                if (c == null) {
                    remove("senha").remove("email")
                } else {
                    putString("modo", c.modo).putString("servidor", c.servidor).putString("email", c.email)
                    putString("senha", cifrar(c.senha.toByteArray()))
                }
            }.apply()
        }

    var regras: Regras
        get() = Regras(Quando.entries.find { it.name == p.getString("quando", null) } ?: Quando.PARADO, p.getBoolean("soWifi", true))
        set(r) = p.edit().putString("quando", r.quando.name).putBoolean("soWifi", r.soWifi).apply()

    var limpeza: RegraDeLimpeza
        get() = RegraDeLimpeza(p.getInt("limpezaMeses", 0).takeIf { it > 0 }, p.getBoolean("limpezaBackup", true))
        set(r) = p.edit().putInt("limpezaMeses", r.meses ?: 0).putBoolean("limpezaBackup", r.exigirBackup).apply()

    /** Por que o envio automático parou até a pessoa agir. */
    var bloqueio: String?
        get() = p.getString("bloqueio", null)
        set(v) = p.edit().putString("bloqueio", v).apply()

    /** O par deste celular, criado na primeira vez. */
    @Synchronized
    fun chave(): Chave {
        val publica = p.getString("ssh_publica", null)
        val privada = decifrar(p.getString("ssh_privada", null))
        if (publica != null && privada != null) return Chave(privada, publica)
        return Tunel.gerarChave().also {
            p.edit().putString("ssh_publica", it.publica).putString("ssh_privada", cifrar(it.privada)).apply()
        }
    }

    /** A identidade de cada servidor SSH, vista na primeira conexão. */
    fun identidade(destino: String): String? = p.getString("servidor:$destino", null)
    fun guardarIdentidade(destino: String, identidade: String) = p.edit().putString("servidor:$destino", identidade).apply()

    private fun segredo(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(APELIDO, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply {
            init(
                KeyGenParameterSpec.Builder(APELIDO, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setKeySize(256)
                    .build(),
            )
        }.generateKey()
    }

    private fun cifrar(b: ByteArray): String {
        val c = Cipher.getInstance(CIFRA).apply { init(Cipher.ENCRYPT_MODE, segredo()) }
        return Base64.encodeToString(c.iv + c.doFinal(b), Base64.NO_WRAP)
    }

    private fun decifrar(s: String?): ByteArray? {
        if (s == null) return null
        return try {
            val b = Base64.decode(s, Base64.NO_WRAP)
            Cipher.getInstance(CIFRA).apply { init(Cipher.DECRYPT_MODE, segredo(), GCMParameterSpec(128, b, 0, 12)) }.doFinal(b, 12, b.size - 12)
        } catch (_: Exception) {
            null // a chave do Keystore se perdeu: é preciso entrar de novo
        }
    }

    private companion object {
        const val APELIDO = "conceito-cofre"
        const val CIFRA = "AES/GCM/NoPadding"
    }
}
