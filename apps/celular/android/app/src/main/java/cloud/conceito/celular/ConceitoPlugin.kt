package cloud.conceito.celular

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.PowerManager
import android.os.SystemClock
import android.provider.Settings
import androidx.activity.OnBackPressedCallback
import androidx.lifecycle.Lifecycle
import cloud.conceito.motor.Acesso
import cloud.conceito.motor.Arquivo
import cloud.conceito.motor.Estado
import cloud.conceito.motor.LoginCancelado
import cloud.conceito.motor.NaoAutorizado
import cloud.conceito.motor.Pasta
import cloud.conceito.motor.Quando
import cloud.conceito.motor.Recusa
import cloud.conceito.motor.RegraDeLimpeza
import cloud.conceito.motor.Regras
import cloud.conceito.motor.Tunel
import cloud.conceito.motor.entrarPeloNavegador
import cloud.conceito.motor.ignorado
import cloud.conceito.motor.lerDestino
import cloud.conceito.motor.normalizarServidor
import com.getcapacitor.JSArray
import com.getcapacitor.JSObject
import com.getcapacitor.Plugin
import com.getcapacitor.PluginCall
import com.getcapacitor.PluginMethod
import com.getcapacitor.annotation.CapacitorPlugin
import java.io.File
import java.util.concurrent.Executor
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger

/** A ponte entre as telas (apps/celular/src/ponte.ts) e o Android. */
@CapacitorPlugin(name = "Conceito")
class ConceitoPlugin : Plugin() {
    private val fila = Executors.newSingleThreadExecutor()
    /** À parte: o login espera a pessoa por minutos, e a tela continua consultando o estado. */
    private val demorada = Executors.newSingleThreadExecutor()
    private val entrada = AtomicInteger()
    private val cofre by lazy { Cofre(context) }
    private val banco by lazy { Banco.de(context) }
    private val raiz get() = Environment.getExternalStorageDirectory()

    /** O voltar do Android volta uma tela. Sem tela para fechar, sai do app, como sem este código. */
    override fun load() {
        activity.onBackPressedDispatcher.addCallback(activity, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (hasListeners("voltar")) return notifyListeners("voltar", JSObject())
                isEnabled = false
                activity.onBackPressedDispatcher.onBackPressed()
                isEnabled = true
            }
        })
    }

    private class Falha(val codigo: String, mensagem: String, val dados: JSObject? = null) : Exception(mensagem)

    /** Fora da tela: rede e disco não podem travá-la. */
    private fun fazer(call: PluginCall, onde: Executor = fila, fn: () -> JSObject?) = onde.execute {
        try {
            val r = fn()
            if (r == null) call.resolve() else call.resolve(r)
        } catch (e: Falha) {
            call.reject(e.message, e.codigo, null, e.dados)
        } catch (e: Recusa) {
            call.reject(if (e.status == 401) "E-mail ou senha de app incorretos" else e.message, e.codigo)
        } catch (e: Exception) {
            call.reject(e.message ?: "Algo deu errado", "erro")
        }
    }

    private fun PluginCall.texto(nome: String): String = getString(nome)?.trim().orEmpty().ifEmpty { throw Falha("dados", "Preencha todos os campos") }

    @PluginMethod
    fun estado(call: PluginCall) = fazer(call) {
        val c = cofre.conta
        val r = cofre.regras
        JSObject().apply {
            put("conta", c?.let { JSObject().put("modo", it.modo).put("servidor", it.servidor).put("email", it.email) })
            put("bloqueio", cofre.bloqueio)
            put("regras", JSObject().put("quando", r.quando.name.lowercase()).put("soWifi", r.soWifi))
            put("permissoes", permissoes())
            val l = cofre.limpeza
            put("limpeza", JSObject().put("meses", l.meses).put("exigirBackup", l.exigirBackup).put("situacao", banco.valor("limpeza")).put("situacaoEm", banco.valor("limpeza_em")?.toLongOrNull()))
            put("liberados", banco.contar(Estado.LIBERADO))
            put("bytesEnviados", banco.tamanho(Estado.ENVIADO))
            put("wifi", comoEsta(context).wifi)
            put("pastas", JSArray(banco.pastas().map { JSObject().put("id", it.id).put("caminho", curto(it.caminho)).put("destino", it.destino).put("subpastas", it.subpastas) }))
            put("enviados", banco.contar(Estado.ENVIADO))
            put("pendentes", banco.contar(Estado.PENDENTE))
            put("erros", banco.contar(Estado.ERRO))
            put("situacao", banco.valor("situacao"))
            put("situacaoEm", banco.valor("situacao_em")?.toLongOrNull())
            put("andamento", EnvioWorker.andamento?.let { JSObject().put("nome", it.nome).put("feito", it.feito).put("total", it.total).put("faltam", it.faltam) })
        }
    }

    private fun curto(caminho: String) = caminho.removePrefix(raiz.path).trimStart('/')

    // ---------- conta ----------

    /** Com o Google, pelo navegador, ou com uma senha de app digitada. */
    @PluginMethod
    fun entrar(call: PluginCall) {
        // Uma tentativa nova encerra a que ficou esperando o navegador.
        val vez = entrada.incrementAndGet()
        fazer(call, demorada) {
            val (modo, servidor) = caminho(call)
            val google = call.getBoolean("google", false) == true
            chegando(servidor) {
                val acesso = if (google) pelaConta(modo, servidor, vez) else Acesso(call.texto("email").lowercase(), call.texto("senha"))
                JSObject().put("nome", concluir(modo, servidor, acesso, vez))
            }
        }
    }

    private fun caminho(call: PluginCall): Pair<String, String> {
        val modo = call.texto("modo")
        return modo to call.texto("servidor").let { if (modo == "https") normalizarServidor(it) else lerDestino(it).toString() }
    }

    private fun <T> chegando(servidor: String, fn: () -> T): T = try {
        fn()
    } catch (_: NaoAutorizado) {
        val comando = Tunel.comando(aparelho, cofre.chave().publica, cofre.identidade(servidor))
        throw Falha("nao_autorizado", "O servidor ainda não autorizou este celular", JSObject().put("comando", comando))
    } catch (_: LoginCancelado) {
        throw Falha("cancelado", "O login foi cancelado")
    } finally {
        LoginService.desligar(context)
    }

    /** Durante o login no navegador, o Android poderia congelar o app, e o túnel pararia junto. */
    private fun pessoa(vez: Int) = Pessoa(abrirLogin = {
        LoginService.ligar(context)
        abrirNavegador(it, vez)
    }, desistiu = { entrada.get() != vez })

    /** Outro caminho até a mesma nuvem, com a conta atual. Só guarda se funcionar. */
    @PluginMethod
    fun definirConexao(call: PluginCall) {
        val vez = entrada.incrementAndGet()
        fazer(call, demorada) {
            val (modo, servidor) = caminho(call)
            val conta = cofre.conta ?: throw Falha("sem_conta", "Entre primeiro")
            chegando(servidor) {
                // Primeiro sem a conta: com o endereço errado, a senha guardada não vai para um estranho.
                Ligacao.abrir(context, cofre, modo, servidor, null, pessoa(vez)).use { it.nuvem.conferirEndereco() }
                val nova = conta.copy(modo = modo, servidor = servidor)
                val pessoal = try {
                    Ligacao.abrir(context, cofre, nova, pessoa(vez)).use { l -> l.nuvem.espacos().first { it.tipo == "pessoal" }.id }
                } catch (e: Recusa) {
                    if (e.status == 401) null else throw e
                }
                if (pessoal == null || pessoal != banco.valor("pessoal")) {
                    throw Falha("outra_nuvem", "Este endereço não reconhece a sua conta. Para usar outra nuvem, saia da conta e entre de novo")
                }
                if (entrada.get() != vez) throw LoginCancelado() // a pessoa desistiu, ou saiu da conta
                cofre.conta = nova
                cofre.bloqueio = null
            }
            null
        }
    }

    @PluginMethod
    fun cancelarEntrada(call: PluginCall) {
        entrada.incrementAndGet()
        call.resolve()
    }

    private val aparelho get() = "${Build.MANUFACTURER}-${Build.MODEL}"

    private fun pelaConta(modo: String, servidor: String, vez: Int): Acesso = pessoa(vez).let { p ->
        Ligacao.abrir(context, cofre, modo, servidor, null, p).use { l ->
            entrarPeloNavegador(l.nuvem, l.noNavegador, aparelho, cancelado = p.desistiu, abrir = p.abrirLogin)
        }
    }

    /** O navegador de verdade: o Google não aceita login dentro do app, e abre outra janela para a conta. */
    private fun abrirNavegador(url: String, vez: Int) {
        // Depois do login do Tailscale a pessoa ainda está no navegador, e o Android só deixa abrir outra
        // página com o app na frente.
        val fim = SystemClock.elapsedRealtime() + 5 * 60_000
        while (!activity.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) {
            if (entrada.get() != vez) throw LoginCancelado()
            if (SystemClock.elapsedRealtime() > fim) throw Falha("erro", "O login não terminou. Tente de novo")
            Thread.sleep(200)
        }
        try {
            activity.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
        } catch (_: ActivityNotFoundException) {
            throw Falha("sem_navegador", "Este celular não tem um navegador para abrir o login")
        }
    }

    private fun concluir(modo: String, servidor: String, acesso: Acesso, vez: Int): String {
        val (quem, espacos) = Ligacao.abrir(context, cofre, modo, servidor, acesso, pessoa(vez)).use { it.nuvem.quem() to it.nuvem.espacos() }
        val antes = banco.valor("pessoal")
        val pessoal = espacos.first { it.tipo == "pessoal" }.id
        // O id do espaço pessoal diz de quem é a conta, e em que nuvem, mesmo por outro endereço.
        if (antes != null && antes != pessoal) {
            banco.limpar()
            cofre.limpeza = RegraDeLimpeza() // cada conta decide se quer apagar
        }
        banco.guardar("pessoal", pessoal)
        cofre.conta = Conta(modo, servidor, quem.email, acesso.senha)
        cofre.bloqueio = null
        return quem.nome
    }

    @PluginMethod
    fun sair(call: PluginCall) = fazer(call) {
        entrada.incrementAndGet() // uma troca de conexão em andamento traria a conta de volta
        cofre.conta = null
        cofre.bloqueio = null
        null
    }

    // ---------- pastas ----------

    /** Subpastas de um lugar do armazenamento, para a pessoa escolher. */
    @PluginMethod
    fun listarPastas(call: PluginCall) = fazer(call) {
        val dir = dentro(call.getString("caminho").orEmpty())
        val filhos = dir.listFiles() ?: throw Falha("sem_permissao", "Não consegui abrir esta pasta. Confira a permissão de acesso aos arquivos")
        JSObject()
            .put("arquivos", filhos.count { it.isFile && !ignorado(it.name) })
            .put("pastas", JSArray(filhos.filter { it.isDirectory && !ignorado(it.name) }.map { it.name }.sortedBy { it.lowercase() }))
    }

    private fun dentro(caminho: String): File {
        val f = File(raiz, caminho).canonicalFile
        val base = raiz.canonicalFile
        if (f != base && !f.path.startsWith(base.path + "/")) throw Falha("dados", "Pasta inválida")
        return f
    }

    @PluginMethod
    fun espacos(call: PluginCall) = fazer(call) {
        val conta = cofre.conta ?: throw Falha("sem_conta", "Entre primeiro")
        val lista = Ligacao.abrir(context, cofre, conta).use { it.nuvem.espacos() }
        JSObject().put("espacos", JSArray(lista.map { JSObject().put("id", it.id).put("tipo", it.tipo).put("nome", it.nome) }))
    }

    @PluginMethod
    fun incluirPasta(call: PluginCall) = fazer(call) {
        val dir = dentro(call.texto("caminho"))
        if (dir == raiz.canonicalFile) throw Falha("dados", "Escolha uma pasta, e não o armazenamento inteiro")
        if (!dir.isDirectory) throw Falha("dados", "Esta pasta não existe neste celular")
        val subpastas = call.getBoolean("subpastas", false) == true
        // O mesmo arquivo iria duas vezes para a nuvem.
        for (p in banco.pastas()) {
            val repetida = p.caminho == dir.path || p.subpastas && dir.path.startsWith(p.caminho + "/") || subpastas && p.caminho.startsWith(dir.path + "/")
            if (repetida) throw Falha("repetida", "Esta pasta já está incluída em ${curto(p.caminho)}")
        }
        banco.incluir(Pasta(0, dir.path, call.texto("espacoId"), call.texto("destino").trim('/'), subpastas))
        null
    }

    @PluginMethod
    fun esquecerPasta(call: PluginCall) = fazer(call) {
        banco.esquecer(call.data.optLong("id"))
        null
    }

    // ---------- envio ----------

    @PluginMethod
    fun definirRegras(call: PluginCall) = fazer(call) {
        val quando = Quando.entries.find { it.name.equals(call.getString("quando"), true) } ?: throw Falha("dados", "Regra inválida")
        cofre.regras = Regras(quando, call.getBoolean("soWifi", true) == true)
        null
    }

    @PluginMethod
    fun enviarAgora(call: PluginCall) = fazer(call) {
        EnvioWorker.agora(context, call.getBoolean("dadosMoveis", false) == true)
        null
    }

    // ---------- limpeza ----------

    @PluginMethod
    fun definirLimpeza(call: PluginCall) = fazer(call) {
        val meses = call.getInt("meses")
        if (meses != null && meses !in 1..60) throw Falha("dados", "Prazo inválido")
        cofre.limpeza = RegraDeLimpeza(meses, call.getBoolean("exigirBackup", true) != false)
        null
    }

    /** Apaga do celular tudo o que já está na nuvem. A frase digitada é conferida aqui também. */
    @PluginMethod
    fun limparAgora(call: PluginCall) = fazer(call) {
        if (!call.texto("confirmacao").equals(FRASE, true)) throw Falha("dados", "Digite \"$FRASE\" para confirmar")
        banco.guardar("limpeza", "conferindo cada arquivo antes de apagar")
        banco.guardar("limpeza_em", System.currentTimeMillis().toString())
        EnvioWorker.limparAgora(context)
        null
    }

    @PluginMethod
    fun historico(call: PluginCall) = fazer(call) {
        fun lista(l: List<Arquivo>) = JSArray(l.map { JSObject().put("caminho", it.caminho).put("enviadoEm", it.enviadoEm).put("liberadoEm", it.liberadoEm).put("erro", it.erro) })
        JSObject().put("enviados", lista(banco.recentes(Estado.ENVIADO, 100))).put("erros", lista(banco.recentes(Estado.ERRO, 100))).put("liberados", lista(banco.recentes(Estado.LIBERADO, 100)))
    }

    // ---------- permissões ----------

    private fun tem(permissao: String) = context.checkSelfPermission(permissao) == PackageManager.PERMISSION_GRANTED

    private fun permissoes() = JSObject()
        .put("arquivos", if (Build.VERSION.SDK_INT >= 30) Environment.isExternalStorageManager() else tem(Manifest.permission.WRITE_EXTERNAL_STORAGE))
        .put("localizacao", Build.VERSION.SDK_INT < 29 || tem(Manifest.permission.ACCESS_MEDIA_LOCATION))
        .put("avisos", Build.VERSION.SDK_INT < 33 || tem(Manifest.permission.POST_NOTIFICATIONS))
        .put("bateria", context.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(context.packageName))

    /** Abre o pedido do Android. A resposta aparece em `estado`, quando a pessoa volta. */
    @PluginMethod
    fun pedirPermissao(call: PluginCall) {
        val app = Uri.parse("package:${context.packageName}")
        when (call.getString("qual")) {
            "arquivos" ->
                if (Build.VERSION.SDK_INT >= 30) abrir(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, app))
                else activity.requestPermissions(arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE, Manifest.permission.WRITE_EXTERNAL_STORAGE), 1)
            "localizacao" ->
                if (Build.VERSION.SDK_INT >= 33) activity.requestPermissions(arrayOf(Manifest.permission.READ_MEDIA_IMAGES, Manifest.permission.ACCESS_MEDIA_LOCATION), 2)
                else if (Build.VERSION.SDK_INT >= 29) activity.requestPermissions(arrayOf(Manifest.permission.ACCESS_MEDIA_LOCATION), 2)
            "avisos" -> if (Build.VERSION.SDK_INT >= 33) activity.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 3)
            "bateria" -> abrir(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, app))
        }
        call.resolve()
    }

    private fun abrir(i: Intent) {
        try {
            activity.startActivity(i)
        } catch (_: ActivityNotFoundException) {
            activity.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}")))
        }
    }

    private companion object {
        /** A mesma de apps/celular/src/Limpeza.tsx. */
        const val FRASE = "apagar do celular"
    }
}
