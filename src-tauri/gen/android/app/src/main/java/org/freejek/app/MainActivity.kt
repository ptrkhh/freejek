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

  override fun onStart() {
    super.onStart()
    DriverService.visible = true
  }

  override fun onStop() {
    super.onStop()
    DriverService.visible = false
  }

  override fun onWebViewCreate(webView: WebView) {
    webView.addJavascriptInterface(Bridge(webView), "FreejekAndroid")
  }

  /** What src/lib/android.ts calls. */
  inner class Bridge(private val webView: WebView) {
    @JavascriptInterface
    fun online(origin: String, key: String) = runOnUiThread {
      webView.keepScreenOn = DriverService.watching
      if (!DriverService.mayLocate(this@MainActivity)) return@runOnUiThread
      if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED)
        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) {}
      ContextCompat.startForegroundService(this@MainActivity, Intent(this@MainActivity, DriverService::class.java).putExtra("origin", origin).putExtra("key", key))
    }

    @JavascriptInterface
    fun offline() = runOnUiThread {
      webView.keepScreenOn = false
      stopService(Intent(this@MainActivity, DriverService::class.java))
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
      DriverService.watching = on
      if (!on) webView.keepScreenOn = false
    }
  }
}
