package org.freejek.app

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.webkit.JavascriptInterface
import android.webkit.WebView
import androidx.activity.enableEdgeToEdge
import androidx.core.content.ContextCompat

class MainActivity : TauriActivity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    enableEdgeToEdge()
    super.onCreate(savedInstanceState)
  }

  override fun onWebViewCreate(webView: WebView) {
    webView.addJavascriptInterface(Bridge(webView), "FreejekAndroid")
  }

  /** What src/lib/android.ts calls. */
  inner class Bridge(private val webView: WebView) {
    private var online = false
    private var watching = false

    private fun service() = Intent(this@MainActivity, DriverService::class.java)
    private fun may(permission: String) = checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    @JavascriptInterface
    fun online(origin: String, key: String) = runOnUiThread {
      webView.keepScreenOn = watching
      if (!may(Manifest.permission.ACCESS_FINE_LOCATION) && !may(Manifest.permission.ACCESS_COARSE_LOCATION)) return@runOnUiThread
      if (Build.VERSION.SDK_INT >= 33 && !may(Manifest.permission.POST_NOTIFICATIONS))
        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) {}
      ContextCompat.startForegroundService(this@MainActivity, service().putExtra("origin", origin).putExtra("key", key).putExtra("watching", watching))
      online = true
    }

    @JavascriptInterface
    fun offline() = runOnUiThread {
      webView.keepScreenOn = false
      stopService(service())
      online = false
    }

    @JavascriptInterface
    fun open(url: String) = runOnUiThread {
      val uri = Uri.parse(url)
      if (uri.scheme !in setOf("https", "tel", "sms", "mailto")) return@runOnUiThread
      try {
        startActivity(Intent(Intent.ACTION_VIEW, uri))
      } catch (e: ActivityNotFoundException) { // a tablet without a dialer
      }
    }

    @JavascriptInterface
    fun watching(on: Boolean) = runOnUiThread {
      watching = on
      if (!on) webView.keepScreenOn = false
      if (online) ContextCompat.startForegroundService(this@MainActivity, service().putExtra("watching", on))
    }
  }
}
