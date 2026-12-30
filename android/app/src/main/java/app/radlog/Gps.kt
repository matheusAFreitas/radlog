package app.radlog

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.location.LocationRequest
import android.os.Build
import android.os.Looper
import android.util.Log
import org.json.JSONArray
import java.util.concurrent.Executors

/**
 * GPS da trilha (3.4.0): enquanto o motor diz que há trilha gravando, pega a
 * posição a cada ~2 s e manda para o motor (AddTrackPoint), que junta a taxa
 * do RC102 daquele instante. A posição não sai daqui para nenhum outro lugar.
 */
object Gps {
    private const val TAG = "RadLog.gps"
    private const val EVERY_MS = 2000L
    private val pool = Executors.newSingleThreadExecutor()
    private var lm: LocationManager? = null
    @Volatile var on = false
        private set

    private val listener = object : LocationListener {
        override fun onLocationChanged(l: Location) {
            val args = JSONArray().put(l.latitude).put(l.longitude).put(if (l.hasAccuracy()) l.accuracy.toDouble() else 0.0).put(l.time)
            pool.execute {
                try { Engine.call("AddTrackPoint", args.toString()) } catch (e: Exception) { Log.w(TAG, "ponto: $e") }
            }
        }
        @Deprecated("API antiga") override fun onStatusChanged(p: String?, s: Int, b: android.os.Bundle?) {}
        override fun onProviderEnabled(p: String) {}
        override fun onProviderDisabled(p: String) {}
    }

    fun allowed(ctx: Context) = ctx.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED

    /** Liga o GPS (sem a permissão, não liga). */
    fun start(ctx: Context): Boolean {
        if (on) return true
        if (!allowed(ctx)) return false
        val m = ctx.getSystemService(LocationManager::class.java) ?: return false
        // o "fused" junta GPS, Wi-Fi e rede (melhor perto de prédios); sem ele, o GPS puro
        val prov = if (Build.VERSION.SDK_INT >= 31 && m.hasProvider(LocationManager.FUSED_PROVIDER)) LocationManager.FUSED_PROVIDER else LocationManager.GPS_PROVIDER
        return try {
            if (Build.VERSION.SDK_INT >= 31) {
                // 3.9.1: o pedido antigo (tempo, distância) sai em qualidade "balanceada":
                // no fused isso é posição de Wi-Fi/rede (20–50 m, espaçada) quando nenhum
                // outro app está usando o GPS. A trilha pede precisão alta de propósito.
                val req = LocationRequest.Builder(EVERY_MS)
                    .setQuality(LocationRequest.QUALITY_HIGH_ACCURACY)
                    .setMinUpdateIntervalMillis(1000L)
                    .build()
                m.requestLocationUpdates(prov, req, ctx.mainExecutor, listener)
            } else {
                m.requestLocationUpdates(prov, EVERY_MS, 0f, listener, Looper.getMainLooper())
            }
            lm = m
            on = true
            Log.i(TAG, "GPS ligado ($prov)")
            true
        } catch (e: SecurityException) {
            Log.w(TAG, "sem permissão: $e"); false
        } catch (e: Exception) {
            Log.w(TAG, "não ligou: $e"); false
        }
    }

    fun stop() {
        if (!on) return
        try { lm?.removeUpdates(listener) } catch (_: Exception) { }
        lm = null
        on = false
        Log.i(TAG, "GPS desligado")
    }
}
