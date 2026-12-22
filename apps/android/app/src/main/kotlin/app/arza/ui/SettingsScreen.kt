package app.arza.ui

import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.History
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.BuildConfig
import app.arza.arza
import app.arza.backup.Backup
import app.arza.data.Activity
import app.arza.data.SessionInfo
import app.arza.data.attempt
import app.arza.data.userMessage
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

private val themes = listOf("light" to "Light", "dark" to "Dark", "system" to "Automatic")
private val browsers = listOf("Edg/" to "Edge", "Firefox/" to "Firefox", "Chrome/" to "Chrome", "Safari/" to "Safari")
private val systems =
    listOf("Android" to "Android", "iPhone" to "iOS", "iPad" to "iOS", "Mac OS X" to "macOS", "Windows" to "Windows", "Linux" to "Linux")

private fun deviceName(agent: String): String {
    if (agent.isBlank()) return "Unknown device"
    if (agent.startsWith("Arza Android", ignoreCase = true)) return "Arza for Android"
    val browser = browsers.firstOrNull { it.first in agent }?.second
    val system = systems.firstOrNull { it.first in agent }?.second
    return if (browser != null && system != null) "$browser on $system" else browser ?: system ?: agent.take(60)
}

@Composable
fun SettingsScreen(onBack: () -> Unit, onOpen: (Screen) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val session by app.session.state.collectAsState()
    val backup by app.backup.now.collectAsState()

    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(title = "Settings", onBack = onBack)
        HorizontalDivider(color = colors.border)
        Column(
            modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            ArzaCard {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(session.username, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(session.serverUrl, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                    }
                    SignOutButton()
                }
            }
            ArzaCard(padding = PaddingValues(0.dp)) {
                SettingsDoor(Icons.Default.CloudUpload, "Camera backup", backupLine(backup)) { onOpen(Screen.Backup) }
                HorizontalDivider(color = colors.border)
                SettingsDoor(Icons.Default.History, "Recent activity", "What was added, changed and deleted, with undo") {
                    onOpen(Screen.Activity)
                }
            }
            NotificationsOff()
            SectionLabel("Theme")
            SegmentedPills(
                options = themes.map { it.second },
                selectedIndex = themes.indexOfFirst { it.first == session.theme }.coerceAtLeast(0),
                onSelect = { app.session.setTheme(themes[it].first) },
            )
            SignedIn()
            Text(
                "Arza for Android ${BuildConfig.VERSION_NAME}",
                style = MaterialTheme.typography.labelSmall,
                color = colors.subtleText,
                modifier = Modifier.padding(vertical = 8.dp),
            )
        }
    }
}

@Composable
private fun SettingsDoor(icon: ImageVector, label: String, detail: String, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(icon, null, tint = colors.mutedText, modifier = Modifier.size(20.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.titleSmall)
            Text(detail, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        }
        Icon(Icons.Default.ChevronRight, null, tint = colors.subtleText, modifier = Modifier.size(18.dp))
    }
}

@Composable
private fun SignedIn() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    var sessions by remember { mutableStateOf<List<SessionInfo>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }
    var ending by remember { mutableStateOf<SessionInfo?>(null) }

    val changes by app.changes.collectAsState()
    LaunchedEffect(reloads, changes) {
        attempt { app.api.listSessions() }
            .onSuccess {
                sessions = it
                error = null
            }
            .onFailure { error = it.userMessage() }
    }

    SectionLabel("Signed in")
    error?.let { InlineNotice(it) { reloads++ } }
    val list = sessions ?: return
    ArzaCard(padding = PaddingValues(vertical = 4.dp)) {
        list.forEachIndexed { at, one ->
            if (at > 0) HorizontalDivider(color = colors.border, modifier = Modifier.padding(horizontal = 14.dp))
            Row(
                modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(start = 14.dp, end = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f).padding(vertical = 8.dp)) {
                    Text(
                        deviceName(one.userAgent),
                        style = MaterialTheme.typography.bodyMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        if (one.current) "This phone" else "Active ${formatRelativeTime(one.lastSeenAt)}",
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                    )
                }
                if (!one.current) TextButton(onClick = { ending = one }) { Text("Sign out") }
            }
        }
    }

    ending?.let { one ->
        AlertDialog(
            onDismissRequest = { ending = null },
            title = { Text("Sign out ${deviceName(one.userAgent)}?", style = MaterialTheme.typography.titleLarge) },
            confirmButton = {
                TextButton(
                    onClick = {
                        ending = null
                        scope.launch {
                            attempt { app.api.revokeSession(one.id) }.onFailure { app.notify(it.userMessage()) }
                            reloads++
                        }
                    }
                ) {
                    Text("Sign out", color = colors.rubric)
                }
            },
            dismissButton = { TextButton(onClick = { ending = null }) { Text("Cancel") } },
        )
    }
}
