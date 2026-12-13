package cloud.conceito.celular

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat

/** Não faz nada: só mantém o app acordado enquanto a pessoa entra com o Google no navegador. */
class LoginService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        getSystemService(NotificationManager::class.java)
            .createNotificationChannel(NotificationChannel("login", "Login em andamento", NotificationManager.IMPORTANCE_LOW))
        val aviso = NotificationCompat.Builder(this, "login")
            .setSmallIcon(android.R.drawable.stat_sys_upload)
            .setContentTitle("Entrando na nuvem pelo navegador")
            .setOngoing(true)
            .build()
        try {
            if (Build.VERSION.SDK_INT >= 29) startForeground(3, aviso, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC) else startForeground(3, aviso)
        } catch (_: IllegalStateException) {
            stopSelf() // o app já saiu da frente
        }
        return START_NOT_STICKY
    }

    companion object {
        fun ligar(ctx: Context) {
            try {
                // E não startForegroundService: parar esse antes de ele começar derruba o app.
                ctx.startService(Intent(ctx, LoginService::class.java))
            } catch (_: IllegalStateException) {
                // O app já saiu da frente. Sem o aviso, o login ainda costuma funcionar.
            }
        }

        fun desligar(ctx: Context) {
            ctx.stopService(Intent(ctx, LoginService::class.java))
        }
    }
}
