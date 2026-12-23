package app.arza.ui

import android.content.Context
import android.content.Intent
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationManagerCompat
import androidx.lifecycle.compose.LifecycleResumeEffect
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.LiveTopic
import app.arza.data.Notification
import app.arza.data.ReadNotificationsRequest
import app.arza.data.attempt
import app.arza.push.Shade
import kotlinx.coroutines.launch

private const val MOST = 40

fun openNotificationSettings(context: Context) =
    context.startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName))

private fun ArzaApp.readReminders(ids: List<String>) = scope.launch {
    attempt {
        api.readNotifications(ReadNotificationsRequest(ids = ids))
        Shade.sync(this@readReminders, post = false)
    }
        .onSuccess { answers.changed(LiveTopic.Notification) }
}

@Composable
fun NotificationsSheet(onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.notifications)
    val now by answer.now.collectAsState()
    val list = now.value
    val news = rememberUpdatedState(list.orEmpty().filter { it.readAt == null }.map { it.id })
    DisposableEffect(Unit) { onDispose { if (news.value.isNotEmpty()) app.readReminders(news.value) } }
    LazyColumn(contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 28.dp)) {
        item(key = "title") {
            SheetHeading("Reminders")
            NotificationsOff()
        }
        when {
            list == null -> item(key = "waiting") { NotYet(answer, now) }
            list.isEmpty() ->
                item(key = "none") {
                    Quiet("Nothing yet. A task with a due time or an event with a reminder shows up here when it's time.")
                }
            else -> {
                item(key = "old") { OutOfDate(answer, now) }
                items(list.take(MOST), key = { it.id }) { ReminderRow(it) { it.entityId?.let(onOpenId) } }
            }
        }
    }
}

@Composable
private fun ReminderRow(one: Notification, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val fresh = one.readAt == null
    val day = momentIn(one.createdAt)?.toLocalDate()?.let { dayName(it) }?.takeIf { it != "Today" }
    Row(
        Modifier.fillMaxWidth()
            .clip(RowShape)
            .clickable(enabled = one.entityId != null, onClick = onOpen)
            .heightIn(min = 56.dp)
            .padding(vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(Modifier.padding(top = grown(8.dp)).size(7.dp).clip(CircleShape).background(if (fresh) colors.rubric else Color.Transparent))
        Column(Modifier.weight(1f)) {
            Text(
                one.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.titleSmall,
                modifier = if (fresh) Modifier.semantics { stateDescription = "New" } else Modifier,
            )
            val about = listOfNotNull(one.body.ifBlank { null }, day).joinToString(" · ")
            if (about.isNotEmpty()) Text(about, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        }
    }
}

@Composable
private fun NotificationsOff() {
    val context = LocalContext.current
    var off by remember { mutableStateOf(false) }
    LifecycleResumeEffect(Unit) {
        off = !NotificationManagerCompat.from(context).areNotificationsEnabled()
        onPauseOrDispose {}
    }
    if (!off) return
    NoticeBox("Notifications are off on this phone, so reminders only show up in Arza.", Modifier.padding(bottom = 10.dp)) {
        OutlineButton({ openNotificationSettings(context) }) { Text("Turn on") }
    }
}
