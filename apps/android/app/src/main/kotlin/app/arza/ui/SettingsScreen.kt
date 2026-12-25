package app.arza.ui

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationManagerCompat
import androidx.lifecycle.compose.LifecycleResumeEffect
import app.arza.ArzaApp
import app.arza.BuildConfig
import app.arza.arza
import app.arza.data.LiveTopic
import app.arza.data.SessionInfo
import app.arza.data.Settings
import app.arza.data.SettingsChange
import app.arza.data.StorageMode
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.push.Push
import java.time.ZoneId
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val themes = listOf("light" to "Light", "dark" to "Dark", "system" to "Automatic")

private const val FEW = 4

private val LocalFound = compositionLocalOf<Set<SettingRow>> { SettingRow.entries.toSet() }

@Composable
fun SettingsScreen(screen: Screen.Settings, onOpenActivity: () -> Unit) {
    val at = screen.at
    val scroll = rememberScrollState()
    var words by rememberSaveable { mutableStateOf("") }
    val found = remember(words) { SettingRow.entries.filter { it.answers(words) }.toSet() }
    val places = remember { mutableStateMapOf<SettingRow, Int>() }
    var lit by remember(screen) { mutableStateOf(at) }
    var went by rememberSaveable { mutableLongStateOf(0L) }
    val whole = remember { arrayOfNulls<LayoutCoordinates>(1) }
    val asks = at != null && went != screen.asked
    val place = at?.let(places::get)
    val high = LocalWindowInfo.current.containerSize.height
    ToTop { scroll.animateScrollTo(0) }
    LaunchedEffect(screen) { if (asks) words = "" }
    LaunchedEffect(screen, place != null) {
        if (place == null || !asks) return@LaunchedEffect
        went = screen.asked
        scroll.scrollTo((place - high / 4).coerceAtLeast(0))
        delay(LIT)
        lit = null
    }
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(scroll),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Column(
            Modifier.onPlaced { whole[0] = it }
                .widthIn(max = PageWidth)
                .padding(horizontal = PageMargin)
                .padding(top = 14.dp, bottom = 32.dp)
        ) {
            FindField(words, { words = it }, "Find a setting", Modifier.fillMaxWidth())
            if (found.isEmpty()) Quiet("No setting by that name.")
            CompositionLocalProvider(
                LocalFound provides found,
                LocalLit provides lit,
                LocalRowPlaces provides { row, own -> whole[0]?.let { places[row] = it.localPositionOf(own, Offset.Zero).y.toInt() } },
            ) {
                Part(SettingPart.Phone) {
                    BackupRows()
                    NotificationsRow()
                    MusicRow()
                }
                Part(SettingPart.You) {
                    UsernameRow()
                    WebRow(SettingRow.Password, "To sign in here and on the web.")
                    WebRow(SettingRow.TwoFactor, "Signing in can also ask for a code from your phone.")
                    DevicesRow()
                }
                Part(SettingPart.Look) {
                    ThemeRow()
                    TimeZoneRow()
                }
                Part(SettingPart.Ai) {
                    WebRow(SettingRow.Connect, "Claude, ChatGPT and others can read your library, and change it if you allow it.") {
                        QuietButton(onOpenActivity, Modifier.offset(x = (-12).dp), color = LocalArzaColors.current.mutedText) {
                            Text("See what they did")
                        }
                    }
                    WebRow(SettingRow.Tokens, "For a script, or an app that can't send you to sign in.")
                }
                Part(SettingPart.Copies) {
                    WebRow(SettingRow.Copy, "Everything in Arza in one zip, which another Arza can import.")
                    WebRow(SettingRow.Readable, "Notes as Markdown, files under their own names, and calendar.ics.")
                    WebRow(SettingRow.Import, "The zip another Arza made. It adds to what's here, and replaces nothing.")
                }
                Part(SettingPart.Server) { ServerRows() }
            }
            if (words.isBlank())
                Text(
                    "Arza for Android ${BuildConfig.VERSION_NAME}",
                    style = MaterialTheme.typography.labelMedium,
                    color = LocalArzaColors.current.mutedText,
                    modifier = Modifier.padding(top = 24.dp),
                )
        }
    }
}

private const val LIT = 1_400L

private val LocalLit = compositionLocalOf<SettingRow?> { null }

private val LocalRowPlaces = compositionLocalOf<(SettingRow, LayoutCoordinates) -> Unit> { { _, _ -> } }

@Composable
private fun Part(part: SettingPart, content: @Composable ColumnScope.() -> Unit) {
    if (LocalFound.current.none { it.part == part }) return
    SectionTitle(part.title, Modifier.padding(top = 20.dp))
    Column(content = content)
}

@Composable
fun SettingLine(
    row: SettingRow,
    about: String,
    label: String = row.label,
    on: Boolean? = null,
    onTurn: (Boolean) -> Unit = {},
    action: (@Composable () -> Unit)? = null,
    below: (@Composable ColumnScope.() -> Unit)? = null,
) {
    if (row !in LocalFound.current) return
    val colors = LocalArzaColors.current
    val place = LocalRowPlaces.current
    val light by
        animateColorAsState(if (LocalLit.current == row) colors.accent else colors.accent.copy(alpha = 0f), tween(500), label = "lit")
    Column(
        Modifier.onPlaced { place(row, it) }
            .drawBehind {
                val out = 10.dp.toPx()
                drawRoundRect(light, Offset(-out, 0f), Size(size.width + 2 * out, size.height), CornerRadius(8.dp.toPx()))
            }
            .fillMaxWidth()
            .padding(vertical = 10.dp)
    ) {
        FlowRow(
            if (on == null) Modifier.fillMaxWidth()
            else Modifier.clip(RowShape).toggleable(on, role = Role.Switch, onValueChange = onTurn).fillMaxWidth().heightIn(min = 48.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            itemVerticalAlignment = Alignment.CenterVertically,
            maxItemsInEachRow = if (textIsLarge()) 1 else 2,
        ) {
            Column(if (textIsLarge()) Modifier.fillMaxWidth() else Modifier.weight(1f).padding(end = 12.dp)) {
                if (label.isNotEmpty()) Text(label, style = MaterialTheme.typography.bodyMedium)
                if (about.isNotEmpty()) Text(about, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
            }
            if (on != null) OnOff(on, onChange = null)
            action?.invoke()
        }
        if (below != null) below()
    }
    HorizontalDivider(color = colors.border)
}

@Composable
private fun WebRow(row: SettingRow, about: String, below: (@Composable ColumnScope.() -> Unit)? = null) {
    val app = LocalContext.current.arza
    val uri = LocalUriHandler.current
    SettingLine(
        row,
        about,
        action = {
            SmallButton("On the web", Modifier.semantics { contentDescription = "${row.label}, on the web" }, Lucide.ExternalLink) {
                runCatching { uri.openUri("${app.api.server}/settings?at=${row.web}") }
                    .onFailure { app.notify("No app on this phone opens web pages.") }
            }
        },
        below = below,
    )
}

@Composable
private fun NotificationsRow() {
    val context = LocalContext.current
    val registered by Push.registered.collectAsState()
    var on by remember { mutableStateOf(true) }
    LifecycleResumeEffect(Unit) {
        on = NotificationManagerCompat.from(context).areNotificationsEnabled()
        onPauseOrDispose {}
    }
    SettingLine(
        SettingRow.Notifications,
        when {
            !on -> "Off. Reminders only show up in Arza."
            registered -> "On. Tasks and events remind you on this phone."
            else -> "On while Arza is open. With it closed, reminders don't arrive yet: setting this phone up with Google hasn't worked."
        },
        action = { SmallButton(if (on) "Change" else "Turn on") { openNotificationSettings(context) } },
    )
}

@Composable
private fun MusicRow() {
    val app = LocalContext.current.arza
    val music by app.music.store.state.collectAsState()
    val bytes by produceState(0L, music.downloaded) { value = withContext(Dispatchers.IO) { app.music.store.bytes() } }
    val kept = if (music.here.isEmpty()) "No song is kept here yet" else "${plural(music.here.size, "song")}, ${formatBytes(bytes)}"
    SettingLine(SettingRow.Music, listOfNotNull("$kept.", missingInWords(music)).joinToString(" ")) {
        SwitchRow("Keep every song", "They play without a connection.", music.keepAll) { app.music.store.setKeepAll(it) }
    }
}

@Composable
private fun UsernameRow() {
    val app = LocalContext.current.arza
    val session by app.session.state.collectAsState()
    SettingLine(SettingRow.Username, "${session.username} on ${session.serverUrl.substringAfter("://")}", action = { SignOutButton() })
}

@Composable
private fun ThemeRow() {
    val app = LocalContext.current.arza
    val session by app.session.state.collectAsState()
    SettingLine(SettingRow.Theme, "On this phone. Automatic follows your phone.") {
        Segments(
            themes,
            session.theme.takeIf { it in themes.map { (id) -> id } } ?: "system",
            app.session::setTheme,
            Modifier.padding(top = 10.dp, bottom = 4.dp),
        )
    }
}

private fun zoneName(zone: String) = zone.replace('_', ' ').replace("/", " / ")

@Composable
private fun TimeZoneRow() {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.settings)
    val now by answer.now.collectAsState()
    val zone = now.value?.timeZone
    val here = ZoneId.systemDefault().id
    var picking by rememberSaveable { mutableStateOf(false) }

    fun set(to: String) {
        if (to == zone) return
        app.changeSettings(SettingsChange(timeZone = to))
    }
    val elsewhere = zone != null && zone != here
    SettingLine(
        SettingRow.TimeZone,
        if (elsewhere) "Reminders come at their time here. This phone is in ${zoneName(here)}." else "Reminders come at their time here.",
        action = { Picker(zone?.let(::zoneName) ?: if (now.looking || now.asking) "…" else "Not set", "Time zone") { picking = true } },
        below = if (elsewhere) ({ SmallButton("Use ${zoneName(here)}", Modifier.padding(top = 8.dp)) { set(here) } }) else null,
    )
    if (picking) ZoneSheet(zone, onClose = { picking = false }, onChoose = ::set)
}

fun ArzaApp.changeSettings(change: SettingsChange) = scope.launch {
    attempt { api.updateSettings(change) }
        .onSuccess { answers.changed(LiveTopic.Settings) }
        .onFailure { notify("The setting wasn't changed: ${it.userMessage()}") }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ZoneSheet(chosen: String?, onClose: () -> Unit, onChoose: (String) -> Unit) {
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var words by rememberSaveable { mutableStateOf("") }
    val here = ZoneId.systemDefault().id
    val zones =
        remember(words, chosen) {
            val asked = words.trim().lowercase()
            val all = ZoneId.getAvailableZoneIds().filter { '/' in it && !it.startsWith("Etc/") && !it.startsWith("SystemV/") }.sorted()
            (listOfNotNull(chosen, here, "UTC") + all).distinct().filter { asked in zoneName(it).lowercase() }
        }
    BottomSheet(onClose, state) {
        LazyColumn(
            Modifier.imePadding().heightIn(min = 420.dp),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp),
        ) {
            item(key = "ask") {
                SheetHeading("Time zone")
                FindField(words, { words = it }, "Find a city", Modifier.fillMaxWidth().padding(bottom = 6.dp))
            }
            if (zones.isEmpty()) item(key = "none") { Quiet("No time zone by that name.") }
            items(zones.size, key = { zones[it] }) { at ->
                val zone = zones[at]
                Row(
                    Modifier.fillMaxWidth()
                        .clip(RowShape)
                        .selectable(zone == chosen) {
                            onChoose(zone)
                            scope.launch { state.hide() }.invokeOnCompletion { onClose() }
                        }
                        .heightIn(min = 48.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(zoneName(zone), style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    if (zone == here)
                        Text("This phone", style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                    if (zone == chosen) Icon(Lucide.Check, "Chosen", modifier = Modifier.padding(start = 10.dp).size(18.dp))
                }
            }
        }
    }
}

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
private fun DevicesRow() {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.sessions)
    val now by answer.now.collectAsState()
    var all by rememberSaveable { mutableStateOf(false) }
    var ending by remember { mutableStateOf<SessionInfo?>(null) }
    var endingAll by remember { mutableStateOf(false) }
    val list = now.value?.sortedByDescending { it.current }
    val muted = LocalArzaColors.current.mutedText

    fun end(failed: String, ask: suspend () -> Unit) {
        app.scope.launch {
            attempt { ask() }.onFailure { app.notify("$failed: ${it.userMessage()}") }
            answer.refresh()
        }
    }
    SettingLine(SettingRow.Devices, "") {
        if (list == null) return@SettingLine NotYet(answer, now)
        OutOfDate(answer, now)
        for (one in if (all) list else list.take(FEW)) {
            val name = deviceName(one.userAgent)
            Row(Modifier.fillMaxWidth().heightIn(min = 48.dp), verticalAlignment = Alignment.CenterVertically) {
                val phone = "Android" in name || "iOS" in name
                Icon(if (phone) Lucide.Smartphone else Lucide.Laptop, null, tint = muted, modifier = Modifier.size(17.dp))
                Column(Modifier.weight(1f).padding(start = 12.dp, top = 4.dp, bottom = 4.dp)) {
                    Text(name, style = MaterialTheme.typography.bodySmall)
                    Text(
                        if (one.current) "This phone" else momentInWords(one.lastSeenAt),
                        style = MaterialTheme.typography.bodySmall,
                        color = muted,
                    )
                }
                if (!one.current)
                    QuietButton({ ending = one }, Modifier.offset(x = 12.dp).semantics { contentDescription = "Sign out $name" }) {
                        Text("Sign out")
                    }
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), itemVerticalAlignment = Alignment.CenterVertically) {
            if (list.any { !it.current }) SmallButton("Sign out everywhere else") { endingAll = true }
            if (!all && list.size > FEW) QuietButton({ all = true }, color = muted) { Text("Show ${counted(list.size - FEW)} more") }
        }
    }
    ending?.let { one ->
        val name = deviceName(one.userAgent)
        Asking("Sign out $name?", "", "Sign out", { ending = null }) { end("$name wasn't signed out") { app.api.revokeSession(one.id) } }
    }
    if (endingAll)
        Asking("Sign out everywhere else?", "Every other browser and phone has to sign in again.", "Sign out", { endingAll = false }) {
            end("The others weren't signed out") { app.api.revokeOtherSessions() }
        }
}

@Composable
fun Asking(title: String, about: String, action: String, onClose: () -> Unit, onYes: () -> Unit) =
    AlertDialog(
        onDismissRequest = onClose,
        shape = CardShape,
        containerColor = LocalArzaColors.current.popover,
        title = { Text(title, style = MaterialTheme.typography.titleLarge) },
        text = if (about.isEmpty()) null else ({ Text(about, style = MaterialTheme.typography.bodyMedium) }),
        confirmButton = {
            QuietButton({
                onClose()
                onYes()
            }) {
                Text(action, color = LocalArzaColors.current.rubric)
            }
        },
        dismissButton = { QuietButton(onClick = onClose) { Text("Cancel") } },
    )

@Composable
private fun ServerRows() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val answer = rememberAnswer(app.questions.update)
    val now by answer.now.collectAsState()
    val settings by rememberAnswer(app.questions.settings).now.collectAsState()
    var checking by remember { mutableStateOf(false) }
    var failed by remember { mutableStateOf("") }
    var checked by remember { mutableStateOf(false) }
    val info = now.value
    val latest = info?.latestVersion?.let { "${it.removePrefix("v")} is the latest." }.orEmpty()
    val says =
        when {
            failed.isNotEmpty() -> "Couldn't check for updates: $failed."
            info == null -> now.problem?.let { "Which version it runs can't be loaded: ${it.why}." } ?: "…"
            !info.checkError.isNullOrEmpty() -> "Couldn't check for updates: ${info.checkError}"
            info.updateAvailable -> "${info.latestVersion} is out. Update on the web."
            info.latestVersion != null -> "Up to date. $latest"
            checked -> "Couldn't find the latest release."
            else -> ""
        }
    val uri = LocalUriHandler.current
    SettingLine(
        SettingRow.Updates,
        says,
        label = info?.let { "Version ${it.currentVersion.removePrefix("v")}" } ?: SettingRow.Updates.label,
        action = {
            if (info?.updateAvailable == true)
                SmallButton("On the web", icon = Lucide.ExternalLink) {
                    runCatching { uri.openUri("${app.api.server}/settings?at=updates") }
                }
            else
                SmallButton(if (checking) "Checking…" else "Check for updates", enabled = !checking) {
                    checking = true
                    failed = ""
                    scope.launch {
                        attempt { app.api.checkUpdate(refresh = true) }
                            .onSuccess {
                                answer.saved(it)
                                checked = true
                            }
                            .onFailure { failed = it.userMessage() }
                        checking = false
                    }
                }
        },
    )
    val held = settings.value
    if (info?.managed == true && held != null)
        SettingLine(
            SettingRow.AiUpdates,
            "",
            label = "",
            below = {
                SwitchRow(
                    SettingRow.AiUpdates.label,
                    "An app connected to Arza may install a new release and restart the server. Only you can change this.",
                    held.allowAiUpdates,
                ) {
                    app.changeSettings(SettingsChange(allowAiUpdates = it))
                }
            },
        )
    if (held?.storageMode != null)
        SettingLine(
            SettingRow.Storage,
            if (held.storageMode == StorageMode.S3) "In an S3 bucket, set in the server's configuration."
            else "On the server's own disk, next to its database.",
        )
}
