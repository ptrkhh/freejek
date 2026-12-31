package org.freejek.app

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.view.WindowManager
import android.webkit.JavascriptInterface
import android.webkit.WebView
import androidx.activity.enableEdgeToEdge
import androidx.core.app.NotificationManagerCompat

private val SITES = listOf("https://freejek.org", "https://staging.freejek.org")

class MainActivity : TauriActivity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    enableEdgeToEdge()
    super.onCreate(savedInstanceState)
  }

  override fun onWebViewCreate(webView: WebView) {
    webView.addJavascriptInterface(Bridge(webView), "FreejekAndroid")
  }

  /** What src/lib/android.ts calls. Android offers it to every page and frame, so it acts for Freejek's own pages only. */
  inner class Bridge(private val webView: WebView) {
    private var origin: String? = null // set while online
    private var key = ""
    private var watching = false

    /** On the main thread, the only one that may ask the web view where it is. */
    private fun ours(act: (site: String) -> Unit) = runOnUiThread {
      SITES.find { webView.url?.startsWith("$it/") == true }?.let(act)
    }

    private fun service() = Intent(this@MainActivity, DriverService::class.java)

    // Not startForegroundService: that crashes the app if the driver has just left it, and the service if it is stopped
    // before it has begun.
    private fun start() {
      if (origin == null) return
      try {
        startService(service().putExtra("origin", origin).putExtra("key", key).putExtra("watching", watching))
      } catch (e: IllegalStateException) { // in the background; the page asks again once it is back in front
      }
    }

    // On the window: the web view's own keepScreenOn didn't always reach it, so the screen stayed on after going offline.
    private fun awake(on: Boolean) =
      if (on) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON) else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)

    private fun may(permission: String) = checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    /** The site is the one the web view shows, whatever the page says. */
    @JavascriptInterface
    fun online(said: String, key: String) = ours { site ->
      awake(watching)
      if (!may(Manifest.permission.ACCESS_FINE_LOCATION) && !may(Manifest.permission.ACCESS_COARSE_LOCATION)) return@ours
      if (Build.VERSION.SDK_INT >= 33 && !may(Manifest.permission.POST_NOTIFICATIONS))
        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) {}
      origin = site
      this.key = key
      start()
    }

    @JavascriptInterface
    fun offline() = ours {
      awake(false)
      stopService(service())
      origin = null
    }

    /** Whether orders can ring behind another app: not when notifications are off for Freejek. */
    @JavascriptInterface
    fun rings() = NotificationManagerCompat.from(this@MainActivity).areNotificationsEnabled()

    @JavascriptInterface
    fun open(url: String) = ours {
      val uri = Uri.parse(url)
      if (uri.scheme !in setOf("https", "tel", "sms", "mailto")) return@ours
      try {
        startActivity(Intent(Intent.ACTION_VIEW, uri))
      } catch (e: ActivityNotFoundException) { // a tablet without a dialer
      }
    }

    @JavascriptInterface
    fun watching(on: Boolean) = ours {
      watching = on
      if (!on) awake(false)
      start()
    }
  }
}
