package app.arza.push

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import androidx.core.app.NotificationCompat
import app.arza.R
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

class Messaging : FirebaseMessagingService() {
    override fun onMessageReceived(message: RemoteMessage) {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val channelId = "arza_reminders"
        nm.createNotificationChannel(NotificationChannel(channelId, "Reminders", NotificationManager.IMPORTANCE_DEFAULT))
        val notif =
            NotificationCompat.Builder(this, channelId)
                .setSmallIcon(R.drawable.ic_stat_arza)
                .setContentTitle(message.notification?.title ?: "Arza")
                .setContentText(message.notification?.body ?: "You have a reminder")
                .setAutoCancel(true)
                .build()
        nm.notify(System.currentTimeMillis().toInt(), notif)
    }
}
