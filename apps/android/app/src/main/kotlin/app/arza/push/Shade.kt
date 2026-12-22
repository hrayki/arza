package app.arza.push

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.MainActivity
import app.arza.R
import app.arza.data.Notification
import app.arza.data.NotificationKind
import app.arza.ui.Place
import java.time.Duration
import java.time.Instant
import java.time.OffsetDateTime
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

object Shade {
    private const val PREFS = "push"
    private const val REMINDERS = "reminders"
    private const val UPDATES = "updates"

    private val _unread = MutableStateFlow(0)
    val unread: StateFlow<Int> = _unread.asStateFlow()

    fun channels(context: Context) {
        context
            .getSystemService(NotificationManager::class.java)
            .createNotificationChannels(
                listOf(
                    NotificationChannel(REMINDERS, "Reminders", NotificationManager.IMPORTANCE_HIGH),
                    NotificationChannel(UPDATES, "Other notifications", NotificationManager.IMPORTANCE_DEFAULT),
                )
            )
    }

    suspend fun sync(app: ArzaApp, post: Boolean = true) =
        app.account.run {
            val list = app.api.listNotifications()
            _unread.value = list.count { it.readAt == null }
            val prefs = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            val shown = prefs.getStringSet("shown", null).orEmpty().toMutableSet()
            val unread = toShow(list, Instant.now())
            val nm = NotificationManagerCompat.from(app)
            for (n in unread) {
                if (n.id in shown) continue
                if (post) post(app, n)
                shown += n.id
            }
            for (id in shown.toList()) {
                if (unread.none { it.id == id }) {
                    nm.cancel(id, 0)
                    shown -= id
                }
            }
            prefs.edit { putStringSet("shown", shown) }
        }

    fun toShow(list: List<Notification>, now: Instant): List<Notification> = list.filter { n ->
        val at = parseInstant(n.createdAt)
        n.readAt == null && at != null && Duration.between(at, now) < Duration.ofDays(1)
    }

    private fun parseInstant(s: String): Instant? = runCatching { OffsetDateTime.parse(s).toInstant() }.getOrNull()

    fun clear(context: Context) {
        val nm = NotificationManagerCompat.from(context)
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.getStringSet("shown", null).orEmpty().forEach { nm.cancel(it, 0) }
        prefs.edit { clear() }
        _unread.value = 0
    }

    private fun post(app: ArzaApp, n: Notification) {
        if (ContextCompat.checkSelfPermission(app, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return
        val reminder = n.kind == NotificationKind.Reminder
        val open =
            Intent(app, MainActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
                .putExtra(MainActivity.NOTIFICATION, n.id)
                .apply {
                    n.entityId?.let { putExtra(MainActivity.ENTITY, it) }
                    if (reminder) putExtra(MainActivity.OPEN, Place.Calendar.name)
                }
        val b =
            NotificationCompat.Builder(app, if (reminder) REMINDERS else UPDATES)
                .setSmallIcon(R.drawable.ic_stat_arza)
                .setContentTitle(n.title.ifBlank { "Arza" })
                .setAutoCancel(true)
                .setCategory(if (reminder) NotificationCompat.CATEGORY_REMINDER else NotificationCompat.CATEGORY_STATUS)
                .setContentIntent(
                    PendingIntent.getActivity(app, n.id.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
                )
        if (n.body.isNotBlank()) b.setContentText(n.body).setStyle(NotificationCompat.BigTextStyle().bigText(n.body))
        parseInstant(n.createdAt)?.toEpochMilli()?.let { b.setWhen(it).setShowWhen(true) }
        NotificationManagerCompat.from(app).notify(n.id, 0, b.build())
    }
}
