package app.arza.ui

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import app.arza.arza
import app.arza.backup.Access
import app.arza.backup.Backup
import app.arza.backup.BackupNow
import app.arza.backup.CameraRoll
import app.arza.backup.NotBackedUp
import app.arza.data.Connection
import app.arza.data.attempt
import app.arza.music.waiting
import coil3.compose.AsyncImage
import java.time.Instant

private const val AT_ONCE = 400L

private fun photos(n: Int) = plural(n, "photo or video", "photos and videos")

fun backupTrouble(now: BackupNow): String? =
    when {
        now.access == Access.None -> "Camera backup can't see this phone's photos."
        now.comparing -> "Looking at what your server already has…"
        now.failed.isNotEmpty() -> "${photos(now.failed.size)} not backed up."
        now.running && now.waiting > 0 -> "Backing up, ${counted(now.waiting)} to go."
        now.waiting > 0 -> "${photos(now.waiting)} to back up."
        else -> null
    }

private fun whyWaiting(now: BackupNow, online: Boolean, metered: Boolean): String =
    when {
        !online -> "They go when there's a connection."
        now.wifiOnly && metered -> "They go when the phone is on Wi-Fi."
        now.stoppedWhy.isNotEmpty() -> "It stopped: ${now.stoppedWhy}. Arza keeps trying."
        else -> "They go in a moment."
    }

private fun saysBackup(now: BackupNow, online: Boolean, metered: Boolean): String {
    if (!now.on) return "Every photo and video the camera takes goes to Photos on your server."
    val waits = if (now.waiting > 0 && !now.running) whyWaiting(now, online, metered) else ""
    val done = if (now.backedUp > 0) "${counted(now.backedUp)} on your server." else ""
    val checked =
        now.finishedAt.takeIf { it > 0 && !now.running }?.let { "Last checked ${momentInWords(Instant.ofEpochMilli(it).toString())}." }
    val all = now.backedUp + now.waiting + now.failed.size
    if (now.access == Access.None) return done
    val state =
        backupTrouble(now)
            ?: when {
                now.access == Access.Some -> ""
                all == 0 -> "No photos to back up yet."
                else -> "Everything is backed up."
            }
    return listOf(state, waits, done, checked.orEmpty()).filter { it.isNotEmpty() }.joinToString(" ")
}

@Composable
fun BackupRows() {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    val now by app.backup.now.collectAsState()
    val online by Connection.online.collectAsState()
    val metered by Connection.metered.collectAsState()
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(lifecycle, now.on, now.running) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { attempt { app.backup.look() } }
    }

    var askedAt by remember { mutableLongStateOf(0L) }
    val ask =
        rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { answers ->
            val before = now.access
            app.backup.turn(on = now.on || answers.any { (what, yes) -> yes && what != Manifest.permission.ACCESS_MEDIA_LOCATION })
            val refusedAtOnce = System.currentTimeMillis() - askedAt < AT_ONCE
            if (app.backup.now.value.access == before && before != Access.All && refusedAtOnce)
                context.startActivity(
                    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", context.packageName, null))
                )
        }

    fun allow() {
        askedAt = System.currentTimeMillis()
        ask.launch(CameraRoll.permissions)
    }

    SettingLine(
        SettingRow.Backup,
        saysBackup(now, online, metered),
        on = now.on,
        onTurn = { on -> if (on && now.access != Access.All) allow() else app.backup.turn(on) },
        below =
            if (!now.on) null
            else
                ({
                    for ((name, part) in now.sending) {
                        Text(
                            name,
                            style = MaterialTheme.typography.bodySmall,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(top = 8.dp),
                        )
                        ShelfProgressBar((part * 100).toInt(), 100, Modifier.padding(top = 4.dp), colors.ochre)
                    }
                    if (now.access != Access.All)
                        NoticeBox(
                            if (now.access == Access.None) "Arza isn't allowed to see this phone's photos, so nothing is backed up."
                            else "Arza is only allowed to see some of this phone's photos. Those are backed up, and the rest aren't.",
                            Modifier.padding(top = 8.dp),
                        ) {
                            OutlineButton(onClick = ::allow) { Text(if (now.access == Access.None) "Allow" else "Allow more") }
                        }
                    SwitchRow("Only on Wi-Fi", "", now.wifiOnly) { app.backup.onlyOnWifi(it) }
                    if (now.waiting > 0 && !now.running && now.stoppedWhy.isNotEmpty() && online && !(now.wifiOnly && metered))
                        SmallButton("Try now") { app.backup.start() }
                    if (now.failed.isNotEmpty()) NotBackedUpList(now.failed) { app.backup.retry() }
                }),
    )
}

private const val MOST = 5

@Composable
private fun NotBackedUpList(failed: List<NotBackedUp>, onAgain: () -> Unit) {
    val colors = LocalArzaColors.current
    var all by rememberSaveable { mutableStateOf(false) }
    Row(verticalAlignment = Alignment.CenterVertically) {
        DayLabel("Not backed up", Modifier.weight(1f))
        SmallButton("Try again", onClick = onAgain)
    }
    for (one in if (all) failed else failed.take(MOST)) {
        Row(
            Modifier.padding(vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            AsyncImage(
                one.uri,
                null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.size(44.dp).clip(RowShape).background(colors.muted),
            )
            Column(Modifier.weight(1f)) {
                Text(one.name, style = MaterialTheme.typography.bodySmall)
                Text(one.why, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
            }
        }
    }
    if (!all && failed.size > MOST)
        QuietButton({ all = true }, color = colors.mutedText) { Text("Show ${counted(failed.size - MOST)} more") }
}
