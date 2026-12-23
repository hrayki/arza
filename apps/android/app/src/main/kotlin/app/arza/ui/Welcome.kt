package app.arza.ui

import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.UploadFile
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.edit
import app.arza.arza
import app.arza.data.LiveTopic
import app.arza.data.NewTask
import app.arza.data.SettingsChange
import app.arza.data.TitleKind
import app.arza.data.attempt
import app.arza.data.userMessage
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.temporal.ChronoUnit
import kotlinx.coroutines.launch

fun LazyListScope.welcome(
    day: LocalDate,
    onAdd: (NewTask) -> Unit,
    onWriteNote: () -> Unit,
    onUpload: () -> Unit,
    onSheet: (Sheet) -> Unit,
    onGo: (Screen) -> Unit,
) {
    item(key = "welcome") {
        Masthead("Welcome")
        Text(
            "Arza keeps what you plan, write, read, watch and save in one place, on your own server. Begin with anything. " +
                "This page fills with your day as you go.",
            style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp, lineHeight = 28.sp),
            modifier = Modifier.padding(top = 8.dp, bottom = 18.dp),
        )
    }
    item(key = "plan") { QuickAddField(day, "Plan something, like “Call Anna at 15:00”", onAdd, Modifier.padding(bottom = 12.dp)) }
    item(key = "ways") {
        val colors = LocalArzaColors.current
        Column {
            Way(Icons.Default.EditNote, colors.tyrian, "Write a note", "It saves as you type.", onWriteNote)
            Way(Icons.AutoMirrored.Filled.Article, colors.slate, "Save a link", "Arza keeps a copy of the article to read later.") {
                onSheet(Sheet.LookUp(TitleKind.Article))
            }
            Way(
                Icons.Default.UploadFile,
                colors.ochre,
                "Upload files",
                "Documents, photos, videos and music. Search reads the words inside them.",
                onUpload,
            )
            Way(Icons.Default.Movie, colors.indigo, "Add a book, movie or show", "Arza remembers where you are in each one.") {
                onSheet(Sheet.LookUp(TitleKind.Movie))
            }
            Way(Icons.Default.CloudUpload, colors.sap, "Turn on camera backup", "Every photo and video you take goes to your server.") {
                onGo(Screen.Backup)
            }
        }
    }
}

@Composable
private fun Way(icon: ImageVector, color: Color, title: String, about: String, onClick: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).clickable(onClick = onClick).padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(icon, null, tint = color, modifier = Modifier.size(24.dp))
        Column {
            Text(title, style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp, lineHeight = 26.sp))
            Text(about, style = MaterialTheme.typography.bodyMedium, color = LocalArzaColors.current.mutedText)
        }
    }
}

private fun sameClock(a: ZoneId, b: ZoneId): Boolean {
    val now = Instant.now()
    return (0L until 12L).map { now.plus(it * 30, ChronoUnit.DAYS) }.all { a.rules.getOffset(it) == b.rules.getOffset(it) }
}

private fun cityOf(zone: ZoneId) = zone.id.substringAfterLast('/').replace('_', ' ')

@Composable
fun ZoneNotice() {
    val setting = rememberOwnersZone()
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val device = ZoneId.systemDefault()
    val prefs = remember { context.getSharedPreferences("home", Context.MODE_PRIVATE) }
    val question = "${device.id} ${setting.id}"
    var answered by remember { mutableStateOf(prefs.getString("zone", null)) }
    if (answered == question || sameClock(setting, device)) return
    NoticeBox(
        "This device is on ${cityOf(device)} time. Your AI and reminders go by ${cityOf(setting)} time.",
        Modifier.padding(vertical = 8.dp),
    ) {
        OutlinedButton(
            onClick = {
                prefs.edit { putString("zone", question) }
                answered = question
            }
        ) {
            Text("Keep ${cityOf(setting)}")
        }
        Button(
            onClick = {
                scope.launch {
                    attempt { app.api.updateSettings(SettingsChange(timeZone = device.id)) }
                        .onSuccess { app.answers.changed(LiveTopic.Settings) }
                        .onFailure { app.notify(it.userMessage()) }
                }
            }
        ) {
            Text("Use ${cityOf(device)}")
        }
    }
}
