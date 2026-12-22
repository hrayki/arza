package app.arza.ui

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import app.arza.arza
import app.arza.backup.Access
import app.arza.backup.BackupNow
import app.arza.backup.CameraRoll
import app.arza.data.Connection
import app.arza.data.attempt
import coil3.compose.AsyncImage
import java.time.Instant
import java.util.Locale
import kotlinx.coroutines.launch

private fun count(n: Int) = "%,d".format(Locale.ENGLISH, n)

private fun photos(n: Int) = if (n == 1) "1 photo or video" else "${count(n)} photos and videos"

fun backupLine(now: BackupNow): String =
    when {
        !now.on -> "Off"
        now.access == Access.None -> "Arza can't see this phone's photos"
        now.comparing -> "Looking at what your server already has…"
        now.failed.isNotEmpty() -> "${count(now.failed.size)} not backed up"
        now.running && now.waiting > 0 -> "Backing up, ${count(now.waiting)} to go"
        now.waiting > 0 -> "${count(now.waiting)} waiting"
        now.access == Access.Some -> "Only the photos you allowed are backed up"
        now.backedUp > 0 -> "Everything is backed up"
        else -> "On"
    }

private fun whyWaiting(now: BackupNow, online: Boolean, metered: Boolean): String =
    when {
        !online -> "They go when there's a connection."
        now.wifiOnly && metered -> "They go when the phone is on Wi-Fi."
        now.stoppedWhy.isNotEmpty() -> "It stopped: ${now.stoppedWhy}. Arza keeps trying."
        else -> "They go in a moment."
    }

@Composable
fun BackupScreen(onBack: () -> Unit) {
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
            if (app.backup.now.value.access == before && before != Access.All && refusedAtOnce) {
                context.startActivity(
                    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", context.packageName, null))
                )
            }
        }

    fun allow() {
        askedAt = System.currentTimeMillis()
        ask.launch(CameraRoll.permissions)
    }

    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(title = "Camera backup", onBack = onBack)
        HorizontalDivider(color = colors.border)
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "switches") {
                ArzaCard {
                    SwitchLine("Back up photos and videos", "Everything the camera takes goes to Photos on your server.", now.on) { on ->
                        if (on && now.access != Access.All) allow() else app.backup.turn(on)
                    }
                    if (now.on) {
                        Spacer(Modifier.height(12.dp))
                        SwitchLine("Only on Wi-Fi", "", now.wifiOnly, app.backup::onlyOnWifi)
                    }
                }
            }
            if (now.on && now.access != Access.All) {
                item(key = "access") {
                    NoticeBox(
                        if (now.access == Access.None) "Arza isn't allowed to see this phone's photos, so nothing is backed up."
                        else "Arza is only allowed to see some of this phone's photos. Those are backed up, and the rest aren't."
                    ) {
                        OutlinedButton(onClick = ::allow) { Text(if (now.access == Access.None) "Allow" else "Allow more") }
                    }
                }
            }
            if (now.on && now.access != Access.None) {
                item(key = "state") { BackupState(now, online, metered) }
                if (now.failed.isNotEmpty()) {
                    item(key = "failed") {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("Not backed up", style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                            TextButton(onClick = { app.backup.retry() }) { Text("Try again") }
                        }
                    }
                    items(now.failed, key = { it.mark }) { no ->
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            AsyncImage(
                                model = no.uri,
                                contentDescription = null,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.size(44.dp).clip(RoundedCornerShape(6.dp)).background(colors.surfaceRaised),
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(no.name, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Text(no.why, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
                            }
                        }
                    }
                }
            }
        }
    }
}

private const val AT_ONCE = 400L

@Composable
private fun SwitchLine(label: String, detail: String, on: Boolean, onChange: (Boolean) -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().toggleable(value = on, role = Role.Switch, onValueChange = onChange),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.titleSmall)
            if (detail.isNotEmpty()) Text(detail, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
        }
        OnOff(on, onChange = null)
    }
}

@Composable
private fun BackupState(now: BackupNow, online: Boolean, metered: Boolean) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    ArzaCard(modifier = Modifier.fillMaxWidth()) {
        val all = now.backedUp + now.waiting + now.failed.size
        Text(
            when {
                now.comparing -> "Looking at what your server already has…"
                all == 0 -> "No photos to back up yet"
                now.running && now.waiting > 0 -> "Backing up ${photos(now.waiting)}"
                now.waiting > 0 -> "${photos(now.waiting).replaceFirstChar(Char::uppercase)} waiting"
                now.failed.isEmpty() -> "Everything is backed up"
                else -> "${photos(now.failed.size)} not backed up"
            },
            style = MaterialTheme.typography.titleMedium,
        )
        Spacer(Modifier.height(4.dp))
        val done =
            listOfNotNull(
                "${count(now.backedUp)} on your server".takeIf { now.backedUp > 0 },
                now.finishedAt.takeIf { it > 0 && !now.running }?.let { "last checked ${ago(it)}" },
            )
        if (done.isNotEmpty()) Text(done.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        if (now.waiting > 0 && !now.running) {
            Text(whyWaiting(now, online, metered), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
            if (now.stoppedWhy.isNotEmpty() && online && !(now.wifiOnly && metered)) {
                TextButton(onClick = { app.backup.start() }, contentPadding = PaddingValues(0.dp)) { Text("Try now") }
            }
        }
        for ((name, part) in now.sending) {
            Spacer(Modifier.height(10.dp))
            Text(name, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Spacer(Modifier.height(4.dp))
            LinearProgressIndicator(
                progress = { part },
                color = colors.ochre,
                trackColor = colors.surfaceRaised,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

private fun ago(millis: Long) = formatRelativeTime(Instant.ofEpochMilli(millis).toString())
