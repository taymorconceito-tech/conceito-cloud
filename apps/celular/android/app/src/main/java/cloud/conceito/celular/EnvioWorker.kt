package cloud.conceito.celular

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.SystemClock
import androidx.core.app.NotificationCompat
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequest
import androidx.work.PeriodicWorkRequest
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import cloud.conceito.motor.Andamento
import cloud.conceito.motor.Interrompido
import cloud.conceito.motor.Limpeza
import cloud.conceito.motor.NaoAutorizado
import cloud.conceito.motor.Nuvem
import cloud.conceito.motor.PARADO_DEPOIS_DE_MS
import cloud.conceito.motor.Quando
import cloud.conceito.motor.Recusa
import cloud.conceito.motor.Remessa
import cloud.conceito.motor.SemConexao
import cloud.conceito.motor.ServidorMudou
import cloud.conceito.motor.impedimento
import java.util.concurrent.TimeUnit
import java.util.concurrent.locks.ReentrantLock

/** Uma rodada de envio. Roda a cada 15 minutos, se as regras deixarem, ou quando a pessoa pede. */
class EnvioWorker(ctx: Context, params: WorkerParameters) : Worker(ctx, params) {
    private val cofre = Cofre(ctx)
    private val banco = Banco.de(ctx)
    private val pedido = inputData.getBoolean(PEDIDO, false)
    /** A pessoa pediu para apagar do celular tudo o que já está na nuvem. Esta rodada não envia nada. */
    private val limpar = inputData.getBoolean(LIMPAR, false)
    private val dadosMoveis = inputData.getBoolean(DADOS_MOVEIS, false)

    /** A conta e a conexão com que esta rodada começou. */
    private var usada: Conta? = null
    private var pastas = emptyList<Long>()

    override fun doWork(): Result {
        // Duas rodadas não podem mexer no mesmo arquivo ao mesmo tempo. A pedida espera: com a pessoa
        // usando o celular, a automática para sozinha.
        if (!(if (pedido) uma.tryLock(60, TimeUnit.SECONDS) else uma.tryLock())) {
            if (limpar) situacaoDaLimpeza("um envio está em andamento. Tente de novo quando ele terminar")
            return Result.success()
        }
        try {
            val conta = cofre.conta ?: return Result.success()
            usada = conta
            pastas = banco.pastas().map { it.id }
            if (cofre.bloqueio != null || banco.pastas().isEmpty()) return Result.success()
            if (!pedido) esperarFicarParado()
            motivo()?.let {
                situacao(it)
                return Result.success()
            }
            segurar()
            if (limpar) {
                Ligacao.abrir(applicationContext, cofre, conta).use { limparCom(it.nuvem, 0) }
                return Result.success()
            }
            situacao("enviando")
            Ligacao.abrir(applicationContext, cofre, conta).use { l ->
                val r = Remessa(l.nuvem, banco, seguir = ::podeSeguir, aoAndar = { andamento = it }).rodar()
                situacao(if (r.erros == 0) "em dia" else "${r.erros} com erro")
                // Uma vez por dia basta: o prazo é de meses.
                val meses = cofre.limpeza.meses
                val ultima = banco.valor("limpeza_em")?.toLongOrNull() ?: 0
                if (meses != null && System.currentTimeMillis() - ultima !in 0..DIA_MS) limparCom(l.nuvem, meses)
            }
        } catch (_: Interrompido) {
            situacao(motivo() ?: "continua na próxima vez")
        } catch (e: SemConexao) {
            situacao(e.message ?: "sem conexão")
        } catch (e: NaoAutorizado) {
            parar(e.message!!)
        } catch (e: ServidorMudou) {
            parar(e.message!!)
        } catch (e: PrecisaDoTailscale) {
            parar(e.message!!)
        } catch (e: Recusa) {
            // Insistir com a senha errada bloquearia o acesso por 15 minutos.
            if (e.status == 401) parar("A senha deste celular foi recusada. Entre de novo") else situacao(e.message ?: "a nuvem recusou")
        } catch (e: Exception) {
            situacao("erro: ${e.message ?: e.javaClass.simpleName}")
        } finally {
            andamento = null
            uma.unlock()
        }
        return Result.success()
    }

    private fun limparCom(nuvem: Nuvem, meses: Int) {
        val r = Limpeza(nuvem, banco, cofre.limpeza.exigirBackup, ::podeSeguir).rodar(meses)
        val feito = when (r.apagados) {
            0 -> "nada foi apagado"
            1 -> "1 arquivo apagado do celular"
            else -> "${r.apagados} arquivos apagados do celular"
        }
        val resto = r.motivo ?: if (r.mantidos > 0) "${r.mantidos} ficaram, porque não deu para confirmar a cópia" else null
        situacaoDaLimpeza(if (resto == null) feito else "$feito: $resto")
    }

    private fun situacaoDaLimpeza(texto: String) {
        banco.guardar("limpeza", texto)
        banco.guardar("limpeza_em", System.currentTimeMillis().toString())
    }

    private fun motivo(): String? {
        val a = comoEsta(applicationContext)
        if (!pedido) return impedimento(cofre.regras, a)
        return when {
            !a.conectado -> "sem internet"
            !a.wifi && !dadosMoveis && cofre.regras.soWifi -> "esperando o Wi-Fi"
            else -> null
        }
    }

    private var conferidoEm = 0L
    private var pode = true

    /** Consultado a cada trecho de 64 KB; o estado do aparelho, no máximo uma vez por segundo. */
    private fun podeSeguir(): Boolean {
        if (isStopped) return false
        val agora = SystemClock.elapsedRealtime()
        if (agora - conferidoEm > 1000) {
            conferidoEm = agora
            pode = motivo() == null && aindaVale()
        }
        return pode
    }

    /** A pessoa pode sair da conta ou parar uma pasta no meio da rodada: nada mais é enviado nem apagado. */
    private fun aindaVale() = cofre.conta?.email == usada?.email && banco.pastas().map { it.id }.containsAll(pastas)

    /** A rodada cai a cada 15 minutos: se faltam poucos minutos de tela apagada, vale esperar. */
    private fun esperarFicarParado() {
        if (cofre.regras.quando != Quando.PARADO) return
        while (!isStopped) {
            val ha = Tela.apagadaHa(applicationContext) ?: return
            if (ha >= PARADO_DEPOIS_DE_MS) return
            Thread.sleep(minOf(PARADO_DEPOIS_DE_MS - ha + 100, 10_000))
        }
    }

    /** Com o aviso na tela, o Android deixa passar dos 10 minutos. Se não deixar, envia o que der. */
    private fun segurar() {
        try {
            setForegroundAsync(ForegroundInfo(AVISO, aviso(), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)).get(10, TimeUnit.SECONDS)
        } catch (_: Exception) {
        }
    }

    override fun getForegroundInfo() = ForegroundInfo(AVISO, aviso(), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)

    private fun aviso(): Notification {
        canais(applicationContext)
        return NotificationCompat.Builder(applicationContext, "envio")
            .setSmallIcon(android.R.drawable.stat_sys_upload)
            .setContentTitle(if (limpar) "Liberando espaço no celular" else "Enviando para a nuvem")
            .setOngoing(true)
            .setContentIntent(abrir())
            .build()
    }

    private fun abrir() = PendingIntent.getActivity(applicationContext, 0, Intent(applicationContext, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)

    private fun situacao(texto: String) {
        if (limpar) return situacaoDaLimpeza(texto)
        banco.guardar("situacao", texto)
        banco.guardar("situacao_em", System.currentTimeMillis().toString())
    }

    /** Só a pessoa resolve: para de tentar e avisa uma vez. */
    private fun parar(texto: String) {
        // A pessoa trocou a conexão ou saiu no meio da rodada: a falha é do caminho antigo.
        if (cofre.conta != usada) return
        cofre.bloqueio = texto
        situacao(texto)
        canais(applicationContext)
        val n = NotificationCompat.Builder(applicationContext, "problema")
            .setSmallIcon(android.R.drawable.stat_notify_error)
            .setContentTitle("O envio para a nuvem parou")
            .setContentText(texto)
            .setContentIntent(abrir())
            .setAutoCancel(true)
            .build()
        try {
            applicationContext.getSystemService(NotificationManager::class.java).notify(PROBLEMA, n)
        } catch (_: SecurityException) {
        }
    }

    companion object {
        private const val PEDIDO = "pedido"
        private const val LIMPAR = "limpar"
        private const val DIA_MS = 24 * 3_600_000L
        private const val DADOS_MOVEIS = "dadosMoveis"
        private const val AVISO = 1
        private const val PROBLEMA = 2
        private val uma = ReentrantLock()

        @Volatile var andamento: Andamento? = null
            private set

        private val comRede = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()

        fun agendar(ctx: Context) {
            val p = PeriodicWorkRequest.Builder(EnvioWorker::class.java, 15, TimeUnit.MINUTES).setConstraints(comRede).build()
            WorkManager.getInstance(ctx).enqueueUniquePeriodicWork("envio", ExistingPeriodicWorkPolicy.KEEP, p)
        }

        fun agora(ctx: Context, dadosMoveis: Boolean) {
            val p = OneTimeWorkRequest.Builder(EnvioWorker::class.java).setConstraints(comRede)
                .setInputData(workDataOf(PEDIDO to true, DADOS_MOVEIS to dadosMoveis)).build()
            WorkManager.getInstance(ctx).enqueueUniqueWork("envio-agora", ExistingWorkPolicy.REPLACE, p)
        }

        /** Conferir e apagar gasta poucos dados: não espera o Wi-Fi. */
        fun limparAgora(ctx: Context) {
            val p = OneTimeWorkRequest.Builder(EnvioWorker::class.java).setConstraints(comRede)
                .setInputData(workDataOf(PEDIDO to true, LIMPAR to true, DADOS_MOVEIS to true)).build()
            WorkManager.getInstance(ctx).enqueueUniqueWork("limpar-agora", ExistingWorkPolicy.REPLACE, p)
        }

        private fun canais(ctx: Context) {
            val m = ctx.getSystemService(NotificationManager::class.java)
            m.createNotificationChannel(NotificationChannel("envio", "Envio em andamento", NotificationManager.IMPORTANCE_LOW))
            m.createNotificationChannel(NotificationChannel("problema", "Problemas no envio", NotificationManager.IMPORTANCE_DEFAULT))
        }
    }
}
