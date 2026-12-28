package app.radlog

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Shader
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.util.TypedValue
import android.view.View
import android.widget.RemoteViews
import org.json.JSONArray
import org.json.JSONObject
import java.text.NumberFormat
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.Executors

/** Widget pequeno (2x2): nível, bateria, taxa e "ao vivo". */
class WidgetSmall : AppWidgetProvider() {
    override fun onUpdate(ctx: Context, mgr: AppWidgetManager, ids: IntArray) = Widgets.refresh(ctx, chart = false)
}

/** Widget médio (4x2): o do pequeno, as últimas 6 h, a dose de hoje e o "Saí de casa". */
class WidgetMedium : AppWidgetProvider() {
    override fun onUpdate(ctx: Context, mgr: AppWidgetManager, ids: IntArray) = Widgets.refresh(ctx, chart = true)
}

/**
 * Os widgets da tela inicial (3.7.0). O serviço passa cada leitura do RC102
 * (onRc); o widget só é redesenhado a cada 30 s, ou na hora quando muda o
 * nível, a conexão ou o "fora de casa". O gráfico vem do motor (GetChart
 * "6h") e é refeito a cada minuto, como imagem (widget não desenha SVG).
 *
 * Sem o serviço rodando (app fechado pelo Android), o widget não diz
 * "ao vivo": mostra a hora da última leitura.
 */
object Widgets {
    private const val TAG = "RadLog.widget"
    const val ACTION_AWAY = "app.radlog.W_AWAY"
    private const val NUM_MS = 30_000L
    private const val CHART_MS = 60_000L
    private const val ARM_MS = 4_000L

    private val main = Handler(Looper.getMainLooper())
    private val bg = Executors.newSingleThreadExecutor()

    // o que o widget mostra (memória; o essencial vai também para as prefs)
    @Volatile private var rc: JSONObject? = null
    @Volatile private var awayOpen = false
    @Volatile private var awaySince = 0L
    @Volatile private var lang = ""
    @Volatile private var chart: DoubleArray? = null // µSv/h por minuto (NaN = sem dado)
    @Volatile private var armedUntil = 0L
    private var lastKey = ""
    private var lastNum = 0L
    private var lastChart = 0L

    // ---------- entradas ----------

    /** Cada leitura do RC102 (thread principal, do serviço). */
    fun onRc(ctx: Context, st: JSONObject) {
        rc = st
        val now = System.currentTimeMillis()
        val k = key(st)
        val changed = k != lastKey
        if (!changed && now - lastNum < NUM_MS) return
        lastKey = k
        lastNum = now
        refresh(ctx, chart = changed || now - lastChart >= CHART_MS)
    }

    /** "whereabouts" do motor: saiu ou voltou (pelo app, pelo PC ou pelo widget). */
    fun onWhere(ctx: Context, data: String) {
        try { readWhere(JSONObject(data)) } catch (_: Exception) { return }
        refresh(ctx, chart = false, where = false)
    }

    /** O serviço parou: sai o "ao vivo". */
    fun serviceStopped(ctx: Context) = refresh(ctx, chart = false, where = false)

    /** Toque no botão do médio: o primeiro arma, o segundo (até 4 s) faz. */
    fun awayTap(ctx: Context) {
        val app = ctx.applicationContext
        if (RadLogService.instance == null) {
            // app fechado: o toque no widget deixa ligar o serviço de novo
            RadLogService.start(app)
            return
        }
        val now = System.currentTimeMillis()
        if (now >= armedUntil) {
            armedUntil = now + ARM_MS
            refresh(app, chart = false, where = false)
            main.postDelayed({ refresh(app, chart = false, where = false) }, ARM_MS + 100)
            return
        }
        armedUntil = 0
        bg.execute {
            try {
                // o mesmo do botão do Agora (toggleAway no app.js)
                val r = if (awayOpen) Engine.call("SetWhere", JSONArray().put("casa").put("comigo").put("").toString())
                else Engine.call("LeaveHome", JSONArray().put(false).put(true).toString())
                obj(r)?.let { readWhere(it) }
            } catch (e: Exception) {
                Log.w(TAG, "saí de casa/voltei: $e")
            }
            draw(app)
        }
    }

    // ---------- atualização ----------

    fun refresh(ctx: Context, chart: Boolean, where: Boolean = true) {
        val app = ctx.applicationContext
        bg.execute {
            if (ids(app).let { it.first.isEmpty() && it.second.isEmpty() }) return@execute
            val live = RadLogService.instance != null
            if (rc == null) rc = load(app)
            if (live) {
                if (where) try { obj(Engine.call("GetWhereabouts", "[]"))?.let { readWhere(it) } } catch (_: Exception) { }
                if (chart || this.chart == null || lang.isEmpty()) {
                    lastChart = System.currentTimeMillis()
                    try {
                        lang = obj(Engine.call("GetSettings", "[]"))?.optString("lang", "") ?: ""
                        if (lang.isEmpty()) lang = "pt"
                    } catch (_: Exception) { }
                    try { obj(Engine.call("GetChart", "[\"6h\"]"))?.optJSONArray("rc")?.let { a -> this.chart = DoubleArray(a.length()) { if (a.isNull(it)) Double.NaN else a.optDouble(it) } } } catch (_: Exception) { }
                }
            }
            draw(app)
        }
    }

    private fun ids(ctx: Context): Pair<IntArray, IntArray> {
        val m = AppWidgetManager.getInstance(ctx)
        return Pair(m.getAppWidgetIds(ComponentName(ctx, WidgetSmall::class.java)),
            m.getAppWidgetIds(ComponentName(ctx, WidgetMedium::class.java)))
    }

    /** Monta e manda os dois tamanhos (thread de fundo). */
    private fun draw(app: Context) {
        val (small, medium) = ids(app)
        if (small.isEmpty() && medium.isEmpty()) return
        val p = app.getSharedPreferences("widgets", Context.MODE_PRIVATE)
        if (lang.isEmpty()) lang = p.getString("lang", "") ?: ""
        rc?.let { p.edit().putString("rc", it.toString()).putString("lang", lang).apply() }
        val v = view(app)
        val m = AppWidgetManager.getInstance(app)
        try {
            if (small.isNotEmpty()) m.updateAppWidget(small, build(app, v, R.layout.widget_small, false))
            if (medium.isNotEmpty()) m.updateAppWidget(medium, build(app, v, R.layout.widget_medium, true))
        } catch (e: Exception) {
            Log.w(TAG, "widget: $e")
        }
    }

    // ---------- o que mostrar ----------

    private data class Shown(
        val res: Context, val loc: Locale, val lv: String, val pc: Boolean, val conn: Boolean, val live: Boolean,
        val usvh: Double, val at: Long, val battery: Int, val today: Double, val hasData: Boolean,
    )

    private fun view(app: Context): Shown {
        val en = lang == "en"
        val loc = if (en) Locale.US else Locale.forLanguageTag("pt-BR")
        val conf = Configuration(app.resources.configuration).apply { setLocale(if (en) Locale.ENGLISH else Locale.forLanguageTag("pt")) }
        val res = app.createConfigurationContext(conf)
        val st = rc
        val live = RadLogService.instance != null
        val pc = st != null && (st.optBoolean("off") || st.optString("state") == "off")
        val conn = live && st != null && !pc && st.optString("state") == "conectado"
        val lv = if (conn) st!!.optString("alertLevel", "").ifEmpty { "seguro" } else "off"
        var usvh = st?.optDouble("usvh", 0.0) ?: 0.0
        var at = st?.optLong("time", 0L) ?: 0L
        if (at <= 0 && st != null) { at = st.optLong("lastT", 0L); usvh = st.optDouble("lastUSv", usvh) }
        val today = st?.let { if (it.optBoolean("todayDevOK")) it.optDouble("todayDev", 0.0) else it.optDouble("today", 0.0) } ?: 0.0
        return Shown(res, loc, lv, pc, conn, live, usvh, at, st?.optDouble("battery", 0.0)?.toInt() ?: 0, today, st != null && at > 0)
    }

    private fun build(app: Context, v: Shown, layout: Int, medium: Boolean): RemoteViews {
        val rv = RemoteViews(app.packageName, layout)
        val r = v.res
        val col = color(v.lv)
        rv.setInt(R.id.w_bg, "setImageAlpha", alpha(app) * 255 / 100)
        rv.setImageViewResource(R.id.w_bg, when (v.lv) {
            "atencao" -> R.drawable.bg_w_atencao
            "alarme" -> R.drawable.bg_w_alarme
            "perigo" -> R.drawable.bg_w_perigo
            "seguro" -> R.drawable.bg_w_seguro
            else -> R.drawable.bg_w_off
        })
        rv.setOnClickPendingIntent(R.id.w_root, PendingIntent.getActivity(app, 20,
            Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT))

        // cabeçalho: símbolo + nível, bateria
        rv.setImageViewResource(R.id.w_sym, when (v.lv) {
            "atencao" -> R.drawable.w_sym_atencao
            "alarme" -> R.drawable.w_sym_alarme
            "perigo" -> R.drawable.w_sym_perigo
            "seguro" -> R.drawable.w_sym_seguro
            else -> R.drawable.w_sym_off
        })
        rv.setInt(R.id.w_sym, "setColorFilter", col)
        rv.setTextColor(R.id.w_lv, col)
        rv.setTextViewText(R.id.w_lv, when {
            v.pc -> "RC102"
            !v.conn -> r.getString(R.string.w_noconn)
            else -> r.getString(when (v.lv) {
                "atencao" -> R.string.lv_attn
                "alarme" -> R.string.lv_alarm
                "perigo" -> R.string.lv_danger
                else -> R.string.lv_safe
            })
        })
        val bat = v.conn && v.battery > 0
        rv.setViewVisibility(R.id.w_bat_ic, if (bat) View.VISIBLE else View.GONE)
        rv.setViewVisibility(R.id.w_bat, if (bat) View.VISIBLE else View.GONE)
        rv.setTextViewText(R.id.w_bat, "${v.battery}%")

        // número
        if (v.pc) {
            rv.setTextViewText(R.id.w_num, r.getString(R.string.w_pc))
            rv.setTextViewTextSize(R.id.w_num, TypedValue.COMPLEX_UNIT_SP, 16f)
            rv.setTextColor(R.id.w_num, 0xFFA3ADB4.toInt())
            rv.setViewVisibility(R.id.w_unit, View.GONE)
        } else {
            rv.setTextViewText(R.id.w_num, if (v.conn || v.hasData) fmt(v.usvh, v.loc) else "–")
            rv.setTextViewTextSize(R.id.w_num, TypedValue.COMPLEX_UNIT_SP, 40f)
            rv.setTextColor(R.id.w_num, if (v.conn) 0xFFE7ECEF.toInt() else 0xFFB9C3CA.toInt())
            rv.setViewVisibility(R.id.w_unit, View.VISIBLE)
        }

        // linha de baixo: ao vivo | fora desde | última leitura | o PC está lendo
        val away = v.conn && awayOpen && awaySince > 0
        rv.setViewVisibility(R.id.w_dot, if (v.conn && !away) View.VISIBLE else View.GONE)
        rv.setInt(R.id.w_dot, "setColorFilter", col)
        rv.setViewVisibility(R.id.w_away_ic, if (away) View.VISIBLE else View.GONE)
        rv.setTextColor(R.id.w_status, if (away) 0xFFB79CFF.toInt() else 0xFFA3ADB4.toInt())
        rv.setTextViewText(R.id.w_status, when {
            v.pc -> r.getString(R.string.w_pc_sub)
            away -> r.getString(R.string.w_away, hhmm(awaySince))
            v.conn -> r.getString(R.string.w_live)
            v.hasData -> r.getString(R.string.w_last, hhmm(v.at))
            else -> r.getString(R.string.w_wait)
        })

        if (!medium) return rv

        // médio: gráfico, dose de hoje e botão
        val dm = app.resources.displayMetrics
        chartBitmap(chart, if (v.conn) col else color("off"), !v.conn, (180 * dm.density).toInt(), (60 * dm.density).toInt(), dm.density)
            ?.let { rv.setImageViewBitmap(R.id.w_chart, it) }
        rv.setTextViewText(R.id.w_today_l, r.getString(R.string.w_today))
        rv.setTextViewText(R.id.w_dose, "${fmt(v.today, v.loc)} µSv")
        val armed = System.currentTimeMillis() < armedUntil
        when {
            v.pc -> {
                rv.setViewVisibility(R.id.w_btn_ic, View.GONE)
                rv.setTextViewText(R.id.w_btn_txt, r.getString(R.string.w_take))
                rv.setInt(R.id.w_btn, "setBackgroundResource", R.drawable.w_pill)
                rv.setOnClickPendingIntent(R.id.w_btn, PendingIntent.getBroadcast(app, 21,
                    Intent(app, ActionReceiver::class.java).setAction(RadLogService.ACTION_TAKE), PendingIntent.FLAG_IMMUTABLE))
            }
            else -> {
                rv.setViewVisibility(R.id.w_btn_ic, View.VISIBLE)
                rv.setImageViewResource(R.id.w_btn_ic, if (awayOpen) R.drawable.w_ic_in else R.drawable.w_ic_out)
                rv.setTextViewText(R.id.w_btn_txt, r.getString(when {
                    armed -> R.string.w_again
                    awayOpen -> R.string.w_back
                    else -> R.string.w_out
                }))
                rv.setInt(R.id.w_btn, "setBackgroundResource", when {
                    armed -> R.drawable.w_pill_armed
                    awayOpen -> R.drawable.w_pill_back
                    else -> R.drawable.w_pill
                })
                rv.setOnClickPendingIntent(R.id.w_btn, PendingIntent.getBroadcast(app, 22,
                    Intent(app, ActionReceiver::class.java).setAction(ACTION_AWAY), PendingIntent.FLAG_IMMUTABLE))
            }
        }
        return rv
    }

    // ---------- opacidade do fundo (3.7.1, Ajustes > Celular) ----------

    const val ALPHA_DEF = 90

    /** Opacidade do fundo em %, de 30 (bem transparente) a 100 (fechado). */
    fun alpha(ctx: Context): Int =
        ctx.getSharedPreferences("widgets", Context.MODE_PRIVATE).getInt("alpha", ALPHA_DEF).coerceIn(30, 100)

    fun setAlpha(ctx: Context, pct: Int) {
        ctx.getSharedPreferences("widgets", Context.MODE_PRIVATE).edit().putInt("alpha", pct.coerceIn(30, 100)).apply()
        refresh(ctx, chart = false, where = false)
    }

    // ---------- ajudantes ----------

    private fun key(st: JSONObject): String {
        val off = st.optBoolean("off") || st.optString("state") == "off"
        return "${st.optString("state")}|$off|${st.optString("alertLevel")}"
    }

    private fun readWhere(w: JSONObject) {
        awayOpen = !w.isNull("open") && w.optJSONObject("open") != null
        awaySince = if (awayOpen) w.optLong("since", 0L).takeIf { it > 0 } ?: w.optJSONObject("open")!!.optLong("from", 0L) else 0L
    }

    /** O "r" da resposta do motor (às vezes vem como texto JSON). */
    private fun obj(resp: String): JSONObject? {
        val o = JSONObject(resp)
        return when (val r = o.opt("r")) {
            is JSONObject -> r
            is String -> try { JSONObject(r) } catch (_: Exception) { null }
            else -> null
        }
    }

    private fun load(ctx: Context): JSONObject? = try {
        ctx.getSharedPreferences("widgets", Context.MODE_PRIVATE).getString("rc", null)?.let { JSONObject(it) }
    } catch (_: Exception) { null }

    private fun color(lv: String) = when (lv) {
        "perigo" -> 0xFFF0656A.toInt()
        "alarme" -> 0xFFF28C38.toInt()
        "atencao" -> 0xFFF5B84A.toInt()
        "seguro" -> 0xFF6EE7A0.toInt()
        else -> 0xFF7C96AA.toInt()
    }

    /** As casas do número como na notificação (0,12 · 2,31 · 14,8 · 123). */
    private fun fmt(v: Double, loc: Locale): String {
        val d = when {
            v >= 100 -> 0
            v >= 10 -> 1
            v >= 0.1 -> 2
            else -> 3
        }
        val nf = NumberFormat.getNumberInstance(loc)
        nf.minimumFractionDigits = d
        nf.maximumFractionDigits = d
        return nf.format(v)
    }

    private fun hhmm(ms: Long): String {
        val today = SimpleDateFormat("yyyyMMdd", Locale.US)
        val now = Date()
        val d = Date(ms)
        // de outro dia: dd/MM HH:mm (nunca mês/dia)
        val f = if (today.format(d) == today.format(now)) "HH:mm" else "dd/MM HH:mm"
        return SimpleDateFormat(f, Locale.US).format(d)
    }

    /** As últimas 6 h como imagem: área com degradê e a linha na cor do nível. */
    private fun chartBitmap(vals: DoubleArray?, col: Int, endDot: Boolean, w: Int, h: Int, dp: Float): Bitmap? {
        if (vals == null || vals.isEmpty() || w <= 0 || h <= 0) return null
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val c = Canvas(bmp)
        val pad = 3 * dp
        val base = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = 0x1FFFFFFF; strokeWidth = dp }
        c.drawLine(0f, h - dp / 2, w.toFloat(), h - dp / 2, base)
        var max = 0.0
        for (x in vals) if (!x.isNaN() && x > max) max = x
        if (max <= 0) return bmp
        max *= 1.15
        val n = vals.size
        val xOf = { i: Int -> if (n == 1) w / 2f else i * (w - pad) / (n - 1).toFloat() }
        val yOf = { x: Double -> (h - (x / max) * (h - pad)).toFloat() }
        val line = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE; strokeWidth = 1.8f * dp; color = col
            strokeJoin = Paint.Join.ROUND; strokeCap = Paint.Cap.ROUND
        }
        val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            shader = LinearGradient(0f, 0f, 0f, h.toFloat(), (col and 0x00FFFFFF) or 0x59000000, col and 0x00FFFFFF, Shader.TileMode.CLAMP)
        }
        // um trecho por pedaço sem buraco
        var i = 0
        var lastX = -1f
        var lastY = 0f
        while (i < n) {
            while (i < n && vals[i].isNaN()) i++
            if (i >= n) break
            val l = Path()
            val a = Path()
            val start = i
            while (i < n && !vals[i].isNaN()) {
                val x = xOf(i)
                val y = yOf(vals[i])
                if (i == start) { l.moveTo(x, y); a.moveTo(x, h.toFloat()); a.lineTo(x, y) } else { l.lineTo(x, y); a.lineTo(x, y) }
                lastX = x; lastY = y
                i++
            }
            a.lineTo(lastX, h.toFloat()); a.close()
            c.drawPath(a, fill)
            c.drawPath(l, line)
        }
        if (endDot && lastX >= 0) c.drawCircle(lastX, lastY, 2.6f * dp, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = col })
        return bmp
    }
}
