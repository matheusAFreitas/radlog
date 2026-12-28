package app.radlog

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.app.NotificationManager
import android.content.Context
import android.content.res.Configuration
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import android.view.WindowManager
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.webkit.WebViewAssetLoader
import org.json.JSONObject
import java.util.concurrent.Executors

/**
 * A tela: o HTML de assets/www num WebView (como o desktop, que usa o
 * WebView2/WebKit). A página chama o motor por RadLogNative.call e recebe
 * as respostas e os eventos por window.__rl.
 */
class MainActivity : Activity() {
    private lateinit var web: WebView
    private val pool = Executors.newCachedThreadPool()
    private var permCb: String? = null

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        try { Engine.start(this) } catch (_: Exception) { /* a tela mostra o erro */ }
        if (prefs().getBoolean("paired", false)) RadLogService.start(this)
        shape = shapeOf(resources.configuration)
        newWeb()
        // 3.2.1: com targetSdk 36 o Android 16+ não chama mais o onBackPressed
        // (o "voltar preditivo" fica ligado sempre) e o gesto/botão de voltar
        // fechava o app. Pelo callback, o voltar vai para a página, que volta
        // à tela anterior ou ao Agora, e só sai do app a partir do Agora.
        if (Build.VERSION.SDK_INT >= 33) {
            onBackInvokedDispatcher.registerOnBackInvokedCallback(
                android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT
            ) { UiBridge.js("window.__rl&&__rl.back()") }
        }
    }

    /**
     * Monta o WebView. O Android pode matar o processo que desenha a página
     * (com o app em segundo plano, para liberar memória): sem tratar isso, a
     * tela voltava toda preta até fechar o app. Agora um WebView novo sobe
     * no lugar (onRenderProcessGone).
     */
    @SuppressLint("SetJavaScriptEnabled")
    private fun newWeb() {
        val loader = WebViewAssetLoader.Builder()
            .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()
        val w = WebView(this)
        web = w
        w.setBackgroundColor(0xFF0B0E10.toInt())
        w.settings.javaScriptEnabled = true
        w.settings.domStorageEnabled = true
        w.settings.setSupportZoom(false) // a página não amplia; o gráfico do espectro tem zoom próprio
        w.settings.allowFileAccess = false
        w.settings.allowContentAccess = false
        w.webViewClient = object : WebViewClient() {
            override fun shouldInterceptRequest(v: WebView, r: WebResourceRequest): WebResourceResponse? =
                loader.shouldInterceptRequest(r.url)

            override fun shouldOverrideUrlLoading(v: WebView, r: WebResourceRequest): Boolean {
                if (r.url.host == "appassets.androidplatform.net") return false
                startActivity(Intent(Intent.ACTION_VIEW, r.url)) // link de fora: navegador
                return true
            }

            override fun onRenderProcessGone(v: WebView, d: RenderProcessGoneDetail): Boolean {
                UiBridge.detach(v)
                (v.parent as? ViewGroup)?.removeView(v)
                v.destroy()
                if (!isFinishing && !isDestroyed) newWeb()
                return true // o app continua; só a página recomeça
            }
        }
        w.addJavascriptInterface(Native(), "RadLogNative")
        setContentView(w)
        UiBridge.attach(w)
        w.loadUrl("https://appassets.androidplatform.net/assets/www/index.html")
    }

    /**
     * Flip 6 (19/11): fechar o celular com o app aberto e abrir na tela de
     * fora, ou o contrário, troca de tela sem recriar a Activity
     * (configChanges). O WebView, pausado no meio da troca, ficava com o
     * tamanho da tela anterior: preto na tela de fora e um retângulo no
     * canto ao abrir. Quando a tela muda de verdade (densidade ou menor
     * lado), um WebView novo sobe no lugar; a página recomeça e pega o
     * estado do motor, que não parou. Girar a tela só pede um novo layout.
     */
    private var shape = ""
    private var resumed = false
    private var rebuild = false

    private fun shapeOf(c: Configuration) = "${c.densityDpi}/${c.smallestScreenWidthDp}"

    override fun onConfigurationChanged(c: Configuration) {
        super.onConfigurationChanged(c)
        val s = shapeOf(c)
        if (shape.isNotEmpty() && s != shape) rebuild = true
        shape = s
        if (rebuild && resumed) rebuildWeb() else web.requestLayout()
    }

    private fun rebuildWeb() {
        rebuild = false
        val old = web
        UiBridge.detach(old)
        (old.parent as? ViewGroup)?.removeView(old)
        old.destroy()
        newWeb()
        UiBridge.paused = !resumed
    }

    override fun onPause() {
        resumed = false
        // tela fora de vista: para os relógios da página e os eventos
        UiBridge.paused = true
        web.onPause()
        super.onPause()
    }

    override fun onResume() {
        super.onResume()
        resumed = true
        val s = shapeOf(resources.configuration)
        if (shape.isNotEmpty() && s != shape) rebuild = true
        shape = s
        if (rebuild) rebuildWeb()
        Engine.syncTimeZone()
        web.onResume()
        UiBridge.resumed()
        // rede de segurança: se a página voltou vazia (sem o script de pé), recarrega
        val w = web
        w.postDelayed({
            if (web === w && !isFinishing) w.evaluateJavascript("!!(window.__rl&&document.getElementById('main').childElementCount)") { r ->
                if (r != "true" && web === w) w.reload()
            }
        }, 2500)
    }

    override fun onDestroy() {
        UiBridge.detach(web)
        web.destroy()
        pool.shutdown()
        super.onDestroy()
    }

    // Android 12 e antes (do 13 em diante vai pelo callback do onCreate)
    @Deprecated("Activity sem AndroidX")
    override fun onBackPressed() {
        UiBridge.js("window.__rl&&__rl.back()")
    }

    private fun prefs() = getSharedPreferences("radlog", Context.MODE_PRIVATE)

    private fun done(id: String, json: String) = UiBridge.js("window.__rl&&__rl.done(${JSONObject.quote(id)},$json)")

    // ---------- permissões ----------

    private fun has(p: String) = checkSelfPermission(p) == PackageManager.PERMISSION_GRANTED

    private fun btPerms(): Array<String> = if (Build.VERSION.SDK_INT >= 31) {
        arrayOf(Manifest.permission.BLUETOOTH_SCAN, Manifest.permission.BLUETOOTH_CONNECT)
    } else {
        arrayOf(Manifest.permission.ACCESS_FINE_LOCATION)
    }

    private fun permState(): JSONObject {
        val pm = getSystemService(PowerManager::class.java)
        val nm = getSystemService(NotificationManager::class.java)
        return JSONObject()
            .put("bluetooth", btPerms().all { has(it) })
            .put("btOn", try { Engine.ble.enabled() } catch (_: Exception) { getSystemService(android.bluetooth.BluetoothManager::class.java)?.adapter?.isEnabled == true })
            .put("notifications", if (Build.VERSION.SDK_INT >= 33) has(Manifest.permission.POST_NOTIFICATIONS) else nm.areNotificationsEnabled())
            .put("battery", pm.isIgnoringBatteryOptimizations(packageName))
            .put("fullScreen", if (Build.VERSION.SDK_INT >= 34) nm.canUseFullScreenIntent() else true)
            .put("location", has(Manifest.permission.ACCESS_FINE_LOCATION))
    }

    override fun onRequestPermissionsResult(code: Int, perms: Array<out String>, res: IntArray) {
        super.onRequestPermissionsResult(code, perms, res)
        permCb?.let { done(it, JSONObject().put("r", permState()).toString()) }
        permCb = null
    }

    @SuppressLint("BatteryLife") // o app precisa ler o dia todo com a tela apagada
    private fun askBattery() {
        val i = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName"))
        try { startActivity(i) } catch (_: Exception) {
            startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))
        }
    }

    inner class Native {
        /** Chama um método do motor; a resposta volta por __rl.done(id, …). */
        @JavascriptInterface
        fun call(id: String, method: String, args: String) {
            pool.execute {
                val out = try { Engine.call(method, args) } catch (e: Exception) {
                    JSONObject().put("e", e.message ?: e.toString()).toString()
                }
                done(id, out)
            }
        }

        /** Funções do Android (permissões, serviço, alarme). */
        @JavascriptInterface
        fun native(id: String, name: String, arg: String) {
            runOnUiThread {
                val ok = { r: Any? -> done(id, JSONObject().put("r", r ?: JSONObject.NULL).toString()) }
                when (name) {
                    "perms" -> ok(permState())
                    "askBluetooth" -> { permCb = id; requestPermissions(btPerms(), 1) }
                    "askNotifications" -> if (Build.VERSION.SDK_INT >= 33) {
                        permCb = id; requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 2)
                    } else ok(permState())
                    "askBattery" -> { askBattery(); ok(true) }
                    "askLocation" -> { // trilha (3.4.0): só "enquanto o app está em uso"
                        permCb = id
                        requestPermissions(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION), 3)
                    }
                    "openLocation" -> { // negou de vez: abre os ajustes do app
                        startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$packageName")))
                        ok(true)
                    }
                    "saveDownload" -> { // arg: {"name","mime","data"}; grava em Downloads/RadLog (sem permissão: MediaStore)
                        pool.execute {
                            val out = try {
                                val o = JSONObject(arg)
                                val name = o.getString("name").replace(Regex("[^A-Za-z0-9._-]"), "_")
                                val cv = android.content.ContentValues().apply {
                                    put(android.provider.MediaStore.Downloads.DISPLAY_NAME, name)
                                    // octet-stream: o Android não troca a extensão (.gpx)
                                    put(android.provider.MediaStore.Downloads.MIME_TYPE, "application/octet-stream")
                                    put(android.provider.MediaStore.Downloads.RELATIVE_PATH, android.os.Environment.DIRECTORY_DOWNLOADS + "/RadLog")
                                    put(android.provider.MediaStore.Downloads.IS_PENDING, 1)
                                }
                                val cr = contentResolver
                                val uri = cr.insert(android.provider.MediaStore.Downloads.EXTERNAL_CONTENT_URI, cv) ?: throw Exception("não deu para criar o arquivo em Downloads")
                                try {
                                    cr.openOutputStream(uri)?.use { it.write(o.getString("data").toByteArray()) } ?: throw Exception("não deu para gravar em Downloads")
                                } catch (e: Exception) { cr.delete(uri, null, null); throw e }
                                cr.update(uri, android.content.ContentValues().apply { put(android.provider.MediaStore.Downloads.IS_PENDING, 0) }, null, null)
                                // o nome final (o Android acrescenta "(1)" se já existe)
                                var saved = name
                                cr.query(uri, arrayOf(android.provider.MediaStore.Downloads.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) saved = c.getString(0) ?: name }
                                JSONObject().put("r", JSONObject().put("name", saved).put("dir", android.os.Environment.DIRECTORY_DOWNLOADS + "/RadLog")).toString()
                            } catch (e: Exception) {
                                JSONObject().put("e", e.message ?: e.toString()).toString()
                            }
                            done(id, out)
                        }
                    }
                    "share" -> try { // arg: {"name","mime","data"}; o arquivo sai pelo "compartilhar"
                        val o = JSONObject(arg)
                        val dir = java.io.File(cacheDir, "compartilhar").apply { mkdirs(); listFiles()?.forEach { it.delete() } }
                        val name = o.getString("name").replace(Regex("[^A-Za-z0-9._-]"), "_")
                        val f = java.io.File(dir, name)
                        f.writeText(o.getString("data"))
                        val uri = androidx.core.content.FileProvider.getUriForFile(this@MainActivity, "$packageName.files", f)
                        val i = Intent(Intent.ACTION_SEND).setType(o.optString("mime", "application/octet-stream"))
                            .putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        i.clipData = android.content.ClipData.newRawUri(name, uri)
                        startActivity(Intent.createChooser(i, name))
                        ok(true)
                    } catch (e: Exception) {
                        done(id, JSONObject().put("e", e.message ?: e.toString()).toString())
                    }
                    "askFullScreen" -> {
                        if (Build.VERSION.SDK_INT >= 34) startActivity(Intent(Settings.ACTION_MANAGE_APP_USE_FULL_SCREEN_INTENT, Uri.parse("package:$packageName")))
                        ok(true)
                    }
                    "openBluetooth" -> { startActivity(Intent(Settings.ACTION_BLUETOOTH_SETTINGS)); ok(true) }
                    "paired" -> {
                        prefs().edit().putBoolean("paired", arg == "true").apply()
                        if (arg == "true") RadLogService.start(this@MainActivity)
                        ok(true)
                    }
                    "isPaired" -> ok(prefs().getBoolean("paired", false))
                    "silence" -> { RadLogService.instance?.silence(); ok(true) }
                    "owner" -> { // "phone" pega o RC102, "pc" solta
                        val svc = RadLogService.instance
                        if (svc != null) svc.setOwner(arg == "phone") else if (arg == "phone") RadLogService.start(this@MainActivity)
                        ok(true)
                    }
                    "alarm" -> ok(JSONObject().put("sev", UiBridge.alarmSev ?: JSONObject.NULL).put("quiet", UiBridge.alarmQuiet))
                    "keepOn" -> {
                        if (arg == "true") window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                        else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                        ok(true)
                    }
                    "info" -> ok(JSONObject().put("model", Build.MODEL).put("android", Build.VERSION.RELEASE)
                        .put("sdk", Build.VERSION.SDK_INT).put("app", packageManager.getPackageInfo(packageName, 0).versionName))
                    "testAlarm" -> { // arg: o som ("sirene", "bipes", "perigo")
                        if (UiBridge.alarmSev == null) {
                            AlarmSound.play(arg.ifEmpty { "sirene" }, false)
                            window.decorView.postDelayed({ if (UiBridge.alarmSev == null) AlarmSound.stop() }, 5000)
                        }
                        ok(true)
                    }
                    "widgetAlpha" -> { // 3.7.1: opacidade do fundo dos widgets ("" só lê)
                        arg.toIntOrNull()?.let { Widgets.setAlpha(this@MainActivity, it) }
                        ok(Widgets.alpha(this@MainActivity))
                    }
                    "exit" -> { finish(); ok(true) }
                    else -> done(id, JSONObject().put("e", "função desconhecida: $name").toString())
                }
            }
        }
    }
}
