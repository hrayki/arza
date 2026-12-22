package app.arza.ui

import android.content.Intent
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationManagerCompat
import androidx.lifecycle.compose.LifecycleResumeEffect
import app.arza.arza
import app.arza.data.Notification
import app.arza.data.ReadNotificationsRequest
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.push.Shade
import kotlinx.coroutines.launch

@Composable
fun NotificationsSheet(onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    var notifications by remember { mutableStateOf<List<Notification>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    val changes by app.changes.collectAsState()
    val unread by Shade.unread.collectAsState()
    LaunchedEffect(reloads, changes, unread) {
        attempt { app.api.listNotifications() }
            .onSuccess {
                notifications = it
                error = null
            }
            .onFailure { error = it.userMessage() }
    }

    fun read(ids: List<String>?, then: () -> Unit = {}) {
        app.scope.launch {
            attempt {
                app.api.readNotifications(ReadNotificationsRequest(ids = ids))
                Shade.sync(app, post = false)
            }
                .onSuccess { then() }
                .onFailure { app.notify(it.userMessage()) }
        }
    }

    val list = notifications
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text("Reminders", style = MaterialTheme.typography.titleLarge, modifier = Modifier.weight(1f))
            if (list.orEmpty().any { it.readAt == null }) {
                TextButton(onClick = { read(null) { reloads++ } }) { Text("Mark all read") }
            }
        }
        NotificationsOff()
        when {
            list == null -> error?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
            list.isEmpty() ->
                Text(
                    "Nothing yet. A task with a due time or an event with a reminder shows up here when it's time.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = colors.mutedText,
                    modifier = Modifier.padding(vertical = 16.dp),
                )
            else ->
                LazyColumn(modifier = Modifier.fillMaxWidth().heightIn(max = 480.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(list, key = { it.id }) { n ->
                        ReminderRow(n) {
                            if (n.readAt == null) read(listOf(n.id))
                            n.entityId?.let(onOpenId)
                        }
                    }
                }
        }
    }
}

@Composable
private fun ReminderRow(n: Notification, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    val unread = n.readAt == null
    ArzaCard(onClick = onClick, containerColor = if (unread) colors.surfaceCard else colors.surfaceRaised.copy(alpha = 0.55f)) {
        Row(verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Box(
                modifier =
                    Modifier.padding(top = 6.dp).size(8.dp).clip(CircleShape).background(if (unread) colors.rubric else Color.Transparent)
            )
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(n.title.ifBlank { "Untitled" }, style = MaterialTheme.typography.titleSmall)
                if (n.body.isNotBlank()) Text(n.body, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 3)
                val stamp = formatRelativeTime(n.createdAt)
                if (stamp.isNotBlank()) Text(stamp, style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
            }
        }
    }
}

@Composable
fun NotificationsOff() {
    val context = LocalContext.current
    var off by remember { mutableStateOf(false) }
    LifecycleResumeEffect(Unit) {
        off = !NotificationManagerCompat.from(context).areNotificationsEnabled()
        onPauseOrDispose {}
    }
    if (!off) return
    NoticeBox("Notifications are off on this phone, so reminders only show up in Arza.") {
        OutlinedButton(
            onClick = {
                context.startActivity(
                    Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                )
            }
        ) {
            Text("Turn on")
        }
    }
}
