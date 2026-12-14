package cloud.conceito.celular

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.os.Build
import cloud.conceito.motor.Destino
import cloud.conceito.motor.LoginCancelado
import cloud.conceito.motor.SemConexao
import cloud.conceito.tailnet.Celular
import cloud.conceito.tailnet.Porta
import cloud.conceito.tailnet.Tailnet
import java.io.File
import java.net.NetworkInterface

/** Só a pessoa resolve, no navegador. */
class PrecisaDoTailscale : IllegalStateException("O Tailscale pede para entrar de novo")

/** Quem está olhando a tela e pode entrar no Tailscale, se ele pedir. */
class Pessoa(val abrirLogin: (String) -> Unit, val desistiu: () -> Boolean)

/** A rede do Tailscale dentro do app (apps/celular/tailnet). Fica ligada só enquanto é usada. */
object Tailscale {
    private var observando = false

    /** Uma porta neste celular que leva a [destino]. Serve para uma conexão. */
    fun abrir(ctx: Context, destino: Destino, pessoa: Pessoa?): Porta {
        observar(ctx.applicationContext)
        var falhaAoAbrir: Exception? = null
        val celular = object : Celular {
            override fun interfaces() = listarInterfaces()
            override fun desistiu() = falhaAoAbrir != null || pessoa?.desistiu?.invoke() == true
            override fun abrirLogin(url: String) {
                // Uma exceção daqui derrubaria o app: ela passa pelo Go.
                try {
                    pessoa?.abrirLogin?.invoke(url)
                } catch (e: Exception) {
                    falhaAoAbrir = e
                }
            }
        }
        val nome = "conceito-" + Build.MODEL.lowercase().replace(Regex("[^a-z0-9]+"), "-").trim('-').take(40).trimEnd('-')
        try {
            return Tailnet.abrir(File(ctx.filesDir, "tailscale").path, nome.trimEnd('-'), "${destino.maquina}:${destino.porta}", pessoa != null, celular)
        } catch (e: Exception) {
            falhaAoAbrir?.let { throw it }
            throw when (e.message) {
                Tailnet.PrecisaEntrar -> PrecisaDoTailscale()
                Tailnet.Cancelado -> LoginCancelado()
                else -> SemConexao(e.message ?: "o Tailscale não respondeu", e)
            }
        }
    }

    /** O formato está em apps/celular/tailnet/interfaces.go. */
    private fun listarInterfaces(): String = try {
        NetworkInterface.getNetworkInterfaces()?.toList().orEmpty().mapNotNull { i ->
            try {
                val ips = i.interfaceAddresses.mapNotNull { a -> a.address?.hostAddress?.let { "${it.substringBefore('%')}/${a.networkPrefixLength}" } }
                "${i.name} ${i.index} ${i.mtu} ${i.isUp} ${i.interfaceAddresses.any { it.broadcast != null }} ${i.isLoopback} ${i.isPointToPoint} ${i.supportsMulticast()}|${ips.joinToString(" ")}"
            } catch (_: Exception) {
                null // a interface sumiu no meio da leitura
            }
        }.joinToString("\n")
    } catch (_: Exception) {
        ""
    }

    /** Sem isto, ao trocar do Wi-Fi para os dados móveis a conexão ficaria presa na rede antiga. */
    @Synchronized
    private fun observar(ctx: Context) {
        if (observando) return
        ctx.getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            private var atual: Network? = null

            override fun onLinkPropertiesChanged(rede: Network, dados: LinkProperties) {
                atual = rede
                Tailnet.mudouRede(dados.interfaceName.orEmpty())
            }

            override fun onLost(rede: Network) {
                if (rede == atual) Tailnet.mudouRede("")
            }
        })
        observando = true
    }
}
