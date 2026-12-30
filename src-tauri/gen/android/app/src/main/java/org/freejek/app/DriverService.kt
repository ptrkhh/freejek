package org.freejek.app

import android.annotation.SuppressLint
import android.app.ActivityManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.PowerManager
import android.os.SystemClock
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit
import org.json.JSONObject

/**
 * Runs while a driver is online: tells the server where they are and shows what it has for them (orders, chat,
 * cancellations), also when Maps or another app is in front and Android has paused the page, or killed it to save
 * memory: this runs in a process of its own.
 */
class DriverService : Service(), LocationListener {
  companion object {
    private const val ONLINE = 1
    private const val PING_S = 5L // an order is offered for 15 seconds
    private const val QUIET_MS = 120_000L // a position comes every 4 seconds, also while standing still
  }

  @Volatile private var origin = ""
  @Volatile private var key = ""
  @Volatile private var watching = false // the app's driver screen is open; it pings and rings by itself while in front
  @Volatile private var at: Location? = null
  @Volatile private var heard = 0L // when the last position came, on the phone's running clock
  private var lost = false
  private var asked = 0L // when it last asked for positions again
  private var loop: ScheduledExecutorService? = null
  private var lock: PowerManager.WakeLock? = null
  private val notifications by lazy { getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager }
  private val saved by lazy { getSharedPreferences("driver", Context.MODE_PRIVATE) }
  private val locations by lazy { getSystemService(Context.LOCATION_SERVICE) as LocationManager }

  override fun onBind(intent: Intent?): IBinder? = null

  override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
    channels()
    try {
      ServiceCompat.startForeground(this, ONLINE, online(), if (Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION else 0)
    } catch (e: Exception) { // location was switched off for the app, or it is no longer in front
      stopped()
      return START_NOT_STICKY
    }
    // No intent: Android starts it again after killing it. It could bring the last intent back (START_REDELIVER_INTENT),
    // but only after twice the time the driver had been online.
    if (intent != null) saved.edit().putString("origin", intent.getStringExtra("origin")).putString("key", intent.getStringExtra("key"))
      .putBoolean("watching", intent.getBooleanExtra("watching", false)).apply()
    origin = saved.getString("origin", null) ?: ""
    key = saved.getString("key", null) ?: ""
    watching = saved.getBoolean("watching", false)
    if (loop == null) begin()
    return START_STICKY
  }

  @SuppressLint("WakelockTimeout") // released in onDestroy
  private fun begin() {
    notifications.cancel("stopped", 2)
    heard = SystemClock.elapsedRealtime()
    locate()
    lock = (getSystemService(Context.POWER_SERVICE) as PowerManager).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "freejek:driver").apply { acquire() }
    loop = Executors.newSingleThreadScheduledExecutor().also {
      it.scheduleWithFixedDelay({ try { ping() } catch (e: Exception) { } }, 0, PING_S, TimeUnit.SECONDS) // offline: the next one tries again
    }
  }

  @SuppressLint("MissingPermission") // MainActivity asked
  private fun locate() {
    locations.removeUpdates(this)
    val providers = locations.getProviders(false).filter { it != LocationManager.PASSIVE_PROVIDER } // also what is off: it may come on
    for (p in providers) {
      try {
        if (at == null) locations.getLastKnownLocation(p)?.let(::onLocationChanged)
        locations.requestLocationUpdates(p, 4000, 0f, this, mainLooper)
      } catch (e: SecurityException) { // GPS needs the precise permission; the others still work
      }
    }
  }

  override fun onDestroy() {
    loop?.shutdownNow()
    loop = null
    locations.removeUpdates(this)
    lock?.release()
    notifications.cancel("lost", 2)
    saved.edit().clear().apply()
    super.onDestroy()
  }

  // GPS beats a cell tower's guess, unless GPS has been quiet for a while.
  override fun onLocationChanged(l: Location) {
    heard = SystemClock.elapsedRealtime()
    val old = at
    if (old == null || l.accuracy <= old.accuracy * 2 || l.time - old.time > 20_000) at = l
  }

  // Android before 11 calls these without having defaults for them.
  override fun onProviderEnabled(provider: String) {}
  override fun onProviderDisabled(provider: String) {}
  @Deprecated("Deprecated in Java") override fun onStatusChanged(provider: String?, status: Int, extras: Bundle?) {}

  /** Whether the app itself is in front. Asked of Android, as a page that was killed can't say it is gone. */
  private fun inFront() = (getSystemService(Context.ACTIVITY_SERVICE) as ActivityManager).runningAppProcesses.orEmpty()
    .any { it.processName == packageName && it.importance <= ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND }

  private fun ping() {
    if (watching && inFront()) return
    // Location switched off, no signal, or a phone that stops GPS in the background: the driver can't tell otherwise.
    val now = SystemClock.elapsedRealtime()
    if (lost != (now - heard > QUIET_MS)) {
      lost = !lost
      if (lost) show(JSONObject().put("tag", "lost").put("title", getString(R.string.lost_title)).put("body", getString(R.string.lost_body)))
      else notifications.cancel("lost", 2)
    }
    if (lost && now - asked > QUIET_MS) { // Android keeps refusing what was asked while location was off, also once it is on
      asked = now
      Handler(mainLooper).post { if (loop != null) locate() }
    }
    val l = at ?: return
    val c = URL("$origin/api/fj/driver/ping").openConnection() as HttpURLConnection
    try {
      c.connectTimeout = 8000
      c.readTimeout = 8000
      c.doOutput = true
      c.setRequestProperty("Authorization", "Bearer $key")
      c.setRequestProperty("Content-Type", "application/json")
      c.outputStream.use { it.write(JSONObject().put("lat", l.latitude).put("lon", l.longitude).toString().toByteArray()) }
      when (c.responseCode) {
        200 -> {
          val r = JSONObject(c.inputStream.bufferedReader().use { it.readText() })
          val notices = r.optJSONArray("notices")
          for (i in 0 until (notices?.length() ?: 0)) show(notices!!.getJSONObject(i))
          if (!r.getBoolean("online")) stopSelf()
        }
        401, 404 -> { // the key's day is over, or the account is gone
          stopped()
        }
      }
    } finally {
      c.disconnect()
    }
  }

  private fun stopped() {
    show(JSONObject().put("tag", "stopped").put("title", getString(R.string.stopped_title)).put("body", getString(R.string.stopped_body)))
    stopSelf()
  }

  private fun channels() {
    if (Build.VERSION.SDK_INT < 26) return
    notifications.createNotificationChannel(NotificationChannel("online", getString(R.string.channel_online), NotificationManager.IMPORTANCE_LOW))
    notifications.createNotificationChannel(NotificationChannel("updates", getString(R.string.channel_updates), NotificationManager.IMPORTANCE_HIGH))
    notifications.createNotificationChannel(NotificationChannel("offers", getString(R.string.channel_offers), NotificationManager.IMPORTANCE_HIGH).apply {
      setSound(RingtoneManager.getDefaultUri(RingtoneManager.TYPE_RINGTONE), AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_NOTIFICATION_RINGTONE).build())
      enableVibration(true)
      vibrationPattern = longArrayOf(0, 300, 150, 300, 150, 300)
    })
  }

  private fun open() = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

  private fun online() = NotificationCompat.Builder(this, "online").setSmallIcon(R.drawable.ic_notification).setOngoing(true)
    .setContentTitle(getString(R.string.online_title)).setContentText(getString(R.string.online_body)).setContentIntent(open()).build()

  private fun show(n: JSONObject) {
    val tag = n.getString("tag")
    val offer = tag == "offer"
    val built = NotificationCompat.Builder(this, if (offer) "offers" else "updates").setSmallIcon(R.drawable.ic_notification)
      .setContentTitle(n.getString("title")).setContentText(n.getString("body")).setStyle(NotificationCompat.BigTextStyle().bigText(n.getString("body")))
      .setPriority(NotificationCompat.PRIORITY_MAX).setAutoCancel(true).setContentIntent(open())
      .setCategory(if (offer) NotificationCompat.CATEGORY_CALL else NotificationCompat.CATEGORY_MESSAGE)
      .apply { if (n.optInt("ttl") > 0) setTimeoutAfter(n.getInt("ttl") * 1000L) }
      .build()
    if (offer) built.flags = built.flags or Notification.FLAG_INSISTENT // rings until it is opened or the offer ends
    notifications.notify(tag, 2, built)
  }
}
