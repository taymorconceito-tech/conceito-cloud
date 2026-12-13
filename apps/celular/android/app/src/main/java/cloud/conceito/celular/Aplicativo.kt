package cloud.conceito.celular

import android.app.Application
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.PowerManager
import android.os.SystemClock
import cloud.conceito.motor.Aparelho

class Aplicativo : Application() {
    override fun onCreate() {
        super.onCreate()
        Tela.observar(this)
        EnvioWorker.agendar(this)
    }
}

/** Desde quando a tela está apagada. Se o processo nasceu com ela apagada, conta a partir daí. */
object Tela {
    @Volatile private var apagadaDesde: Long? = null

    fun observar(ctx: Context) {
        if (!ctx.getSystemService(PowerManager::class.java).isInteractive) apagadaDesde = SystemClock.elapsedRealtime()
        val filtro = IntentFilter(Intent.ACTION_SCREEN_OFF).apply { addAction(Intent.ACTION_SCREEN_ON) }
        ctx.registerReceiver(object : BroadcastReceiver() {
            override fun onReceive(c: Context, i: Intent) {
                apagadaDesde = if (i.action == Intent.ACTION_SCREEN_OFF) SystemClock.elapsedRealtime() else null
            }
        }, filtro)
    }

    fun apagadaHa(ctx: Context): Long? {
        if (ctx.getSystemService(PowerManager::class.java).isInteractive) return null
        val desde = apagadaDesde ?: SystemClock.elapsedRealtime().also { apagadaDesde = it }
        return SystemClock.elapsedRealtime() - desde
    }
}

fun comoEsta(ctx: Context): Aparelho {
    val redes = ctx.getSystemService(ConnectivityManager::class.java)
    // Com uma VPN ligada, a rede ativa é a dela, e traz junto o transporte que está por baixo.
    val rede = redes.getNetworkCapabilities(redes.activeNetwork)
    return Aparelho(
        telaApagadaHaMs = Tela.apagadaHa(ctx),
        carregando = ctx.getSystemService(BatteryManager::class.java).isCharging,
        wifi = rede != null && (rede.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || rede.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)),
        conectado = rede?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true,
    )
}
