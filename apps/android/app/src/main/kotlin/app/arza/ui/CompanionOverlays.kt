package app.arza.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Devices
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.NotificationsNone
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.TaskAlt
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.health.connect.client.PermissionController
import app.arza.BuildConfig
import app.arza.arza
import app.arza.backup.PhotoBackup
import app.arza.data.ActivityEntry
import app.arza.data.AppNotification
import app.arza.data.EntitySummary
import app.arza.data.SessionInfo
import app.arza.data.SharedContent
import app.arza.health.HealthSync
import app.arza.push.Shade
import java.time.LocalDate
import java.time.ZoneId
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

@Composable
fun SearchAndActivityScreen(
    onBack: () -> Unit,
    onOpenEntitySummary: (EntitySummary) -> Unit,
    onOpenEntityId: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var query by remember { mutableStateOf("") }
    var typeFilter by remember { mutableStateOf<String?>(null) }
    var hits by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var activity by remember { mutableStateOf<List<ActivityEntry>>(emptyList()) }

    fun reloadActivity() {
        scope.launch { runCatching { app.api.activity() }.onSuccess { activity = it } }
    }

    LaunchedEffect(Unit) { reloadActivity() }

    LaunchedEffect(query, typeFilter) {
        val q = query.trim()
        if (q.length < 2) {
            hits = emptyList()
            return@LaunchedEffect
        }
        delay(220)
        runCatching { app.api.search(q, type = typeFilter) }.onSuccess { hits = it }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(title = "Search & Activity", onBack = onBack)
        HorizontalDivider(color = colors.border)
        Column(modifier = Modifier.fillMaxSize().padding(horizontal = 16.dp, vertical = 10.dp)) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                placeholder = { Text("Search notes, tasks, books, files...") },
                leadingIcon = { Icon(Icons.Default.Search, null, tint = colors.mutedText) },
                singleLine = true,
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(8.dp))
            if (query.isNotBlank()) {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf(
                            null to "All",
                            "note" to "Notes",
                            "task" to "Tasks",
                            "book" to "Books",
                            "movie" to "Movies",
                            "show" to "Shows",
                            "file" to "Files",
                        )
                        .forEach { (t, lbl) ->
                            item(key = lbl) { FilterChip(selected = typeFilter == t, onClick = { typeFilter = t }, label = { Text(lbl) }) }
                        }
                }
                Spacer(Modifier.height(8.dp))
            }

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = 84.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (query.trim().length >= 2) {
                    if (hits.isEmpty()) {
                        item {
                            EmptyPlaceholder(
                                icon = Icons.Default.Search,
                                title = "No results",
                                subtitle = "Nothing matched \"${query.trim()}\".",
                            )
                        }
                    } else {
                        items(hits, key = { it.id }) { h ->
                            ArzaCard(onClick = { onOpenEntitySummary(h) }) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            h.title.ifBlank { "Untitled" },
                                            style = MaterialTheme.typography.titleSmall,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        if (h.snippet.isNotBlank()) {
                                            Text(
                                                h.snippet.replace('\n', ' '),
                                                style = MaterialTheme.typography.bodySmall,
                                                color = colors.mutedText,
                                                maxLines = 2,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        }
                                    }
                                    Spacer(Modifier.width(8.dp))
                                    StatusPill(h.type.replace('_', ' '), colors.slate)
                                }
                            }
                        }
                    }
                } else {
                    item { SectionLabel("Recent activity") }
                    items(activity, key = { it.id }) { a ->
                        val title = a.changes["title"]?.jsonPrimitive?.contentOrNull.orEmpty()
                        val isAi = a.actorKind == "client" || a.actorKind == "token" || a.actorKind == "agent"
                        ArzaCard(
                            onClick = a.entityId?.let { id -> { onOpenEntityId(id) } },
                            padding = PaddingValues(horizontal = 14.dp, vertical = 11.dp),
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                    Text(
                                        listOf(a.action.replaceFirstChar { it.uppercase() }, title)
                                            .filter { it.isNotBlank() }
                                            .joinToString(" · "),
                                        style = MaterialTheme.typography.bodyMedium,
                                        maxLines = 2,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Row(
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        StatusPill(
                                            a.actorLabel.ifBlank { if (isAi) "AI client" else "You" },
                                            if (isAi) colors.azurite else colors.earth,
                                        )
                                        val stamp = formatRelativeTime(a.createdAt)
                                        if (stamp.isNotBlank()) {
                                            Text(stamp, style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
                                        }
                                    }
                                }
                                if (a.undoneAt == null) {
                                    OutlinedButton(
                                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                                        onClick = {
                                            scope.launch {
                                                runCatching { app.api.undoActivity(a.id) }
                                                reloadActivity()
                                            }
                                        },
                                    ) {
                                        Icon(Icons.AutoMirrored.Filled.Undo, null, modifier = Modifier.size(15.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("Undo", style = MaterialTheme.typography.labelMedium)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun NotificationsSheet(
    notifications: List<AppNotification>,
    onMarkAllRead: () -> Unit,
    onTapNotification: (AppNotification) -> Unit,
) {
    val colors = LocalArzaColors.current
    val unreadCount = notifications.count { it.readAt == null }
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("Notifications", style = MaterialTheme.typography.titleLarge)
            if (unreadCount > 0) {
                TextButton(onClick = onMarkAllRead) { Text("Mark all read") }
            }
        }
        if (notifications.isEmpty()) {
            EmptyPlaceholder(
                icon = Icons.Default.NotificationsNone,
                title = "All caught up",
                subtitle = "Task reminders and library updates appear here.",
            )
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxWidth().height(380.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                items(notifications, key = { it.id }) { n ->
                    val unread = n.readAt == null
                    ArzaCard(
                        onClick = { onTapNotification(n) },
                        containerColor = if (unread) colors.surfaceCard else colors.surfaceRaised.copy(alpha = 0.55f),
                    ) {
                        Row(verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            Box(
                                modifier =
                                    Modifier.padding(top = 6.dp)
                                        .size(8.dp)
                                        .clip(CircleShape)
                                        .background(if (unread) colors.rubric else Color.Transparent)
                            )
                            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(n.title.ifBlank { "Arza" }, style = MaterialTheme.typography.titleSmall)
                                if (n.body.isNotBlank()) {
                                    Text(n.body, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 3)
                                }
                                val stamp = formatRelativeTime(n.createdAt)
                                if (stamp.isNotBlank()) {
                                    Text(stamp, style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun QuickCaptureSheet(
    onCreatedNote: (String) -> Unit,
    onDone: () -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var mode by remember { mutableStateOf("menu") }
    var text by remember { mutableStateOf("") }
    var secondary by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    val pickPhoto =
        rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia(10)) { uris ->
            if (uris.isEmpty()) return@rememberLauncherForActivityResult
            busy = true
            scope.launch {
                val photosFolder = runCatching { app.api.photos(limit = 1).rootId }.getOrNull()?.takeIf { it.isNotBlank() }
                for (u in uris) runCatching { app.api.uploadUri(context, u, photosFolder) }
                busy = false
                onDone()
            }
        }

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        when (mode) {
            "menu" -> {
                Text("Quick capture", style = MaterialTheme.typography.titleLarge)
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    QuickTile(
                        icon = Icons.Default.Description,
                        label = "Note",
                        tint = colors.ochre,
                        modifier = Modifier.weight(1f),
                        onClick = { mode = "note" },
                    )
                    QuickTile(
                        icon = Icons.Default.TaskAlt,
                        label = "Task",
                        tint = colors.rubric,
                        modifier = Modifier.weight(1f),
                        onClick = { mode = "task" },
                    )
                }
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    QuickTile(
                        icon = Icons.Default.PhotoLibrary,
                        label = "Upload photo",
                        tint = colors.earth,
                        modifier = Modifier.weight(1f),
                        onClick = { pickPhoto.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo)) },
                    )
                    QuickTile(
                        icon = Icons.Default.Link,
                        label = "Save article",
                        tint = colors.azurite,
                        modifier = Modifier.weight(1f),
                        onClick = { mode = "article" },
                    )
                }
            }

            "note" -> {
                Text("Quick note", style = MaterialTheme.typography.titleLarge)
                OutlinedTextField(
                    value = text,
                    onValueChange = { text = it },
                    label = { Text("Title") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = secondary,
                    onValueChange = { secondary = it },
                    label = { Text("Body (optional)") },
                    minLines = 3,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (error.isNotBlank()) Text(error, color = colors.rubric, style = MaterialTheme.typography.bodySmall)
                Button(
                    enabled = !busy && (text.isNotBlank() || secondary.isNotBlank()),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching {
                                app.api.createEntity("note", text.trim().ifBlank { "Quick note" }, secondary)
                            }
                                .onSuccess { onCreatedNote(it.id) }
                                .onFailure { error = it.message ?: "Failed" }
                            busy = false
                        }
                    },
                ) {
                    Text(if (busy) "Saving..." else "Create note")
                }
            }

            "task" -> {
                Text("Quick task", style = MaterialTheme.typography.titleLarge)
                OutlinedTextField(
                    value = text,
                    onValueChange = { text = it },
                    label = { Text("What needs doing?") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = secondary,
                    onValueChange = { secondary = it },
                    label = { Text("Reminder time today (optional, HH:MM)") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (error.isNotBlank()) Text(error, color = colors.rubric, style = MaterialTheme.typography.bodySmall)
                Button(
                    enabled = !busy && text.isNotBlank(),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        busy = true
                        scope.launch {
                            val props = buildJsonObject {
                                put("due_date", LocalDate.now().toString())
                                if (secondary.isNotBlank()) put("due_time", secondary.trim())
                                put("time_zone", ZoneId.systemDefault().id)
                            }
                            runCatching { app.api.createEntity("task", text.trim(), properties = props) }
                                .onSuccess { onDone() }
                                .onFailure { error = it.message ?: "Failed" }
                            busy = false
                        }
                    },
                ) {
                    Text(if (busy) "Saving..." else "Add task for today")
                }
            }

            "article" -> {
                Text("Save article", style = MaterialTheme.typography.titleLarge)
                OutlinedTextField(
                    value = text,
                    onValueChange = { text = it },
                    label = { Text("URL (https://...)") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (error.isNotBlank()) Text(error, color = colors.rubric, style = MaterialTheme.typography.bodySmall)
                Button(
                    enabled = !busy && text.trim().startsWith("http"),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching { app.api.addTitle("article", text.trim()) }
                                .onSuccess { onDone() }
                                .onFailure { error = it.message ?: "Couldn't save article" }
                            busy = false
                        }
                    },
                ) {
                    Text(if (busy) "Saving..." else "Save to library")
                }
            }
        }
    }
}

@Composable
private fun QuickTile(
    icon: ImageVector,
    label: String,
    tint: Color,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    ArzaCard(onClick = onClick, modifier = modifier, padding = PaddingValues(16.dp)) {
        Icon(icon, null, tint = tint, modifier = Modifier.size(24.dp))
        Spacer(Modifier.height(8.dp))
        Text(label, style = MaterialTheme.typography.titleSmall)
    }
}

@Composable
fun ShareIntakeSheet(
    shared: SharedContent,
    onDone: () -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var title by remember(shared) { mutableStateOf(shared.subject.ifBlank { "Shared item" }) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("Save to Arza", style = MaterialTheme.typography.titleLarge)
        if (shared.uris.isNotEmpty()) {
            val isVisual = shared.mimeType.startsWith("image/") || shared.mimeType.startsWith("video/")
            Text(
                "${shared.uris.size} ${if (shared.uris.size == 1) "file" else "files"} ready to upload",
                style = MaterialTheme.typography.bodyMedium,
                color = colors.mutedText,
            )
            if (error.isNotBlank()) Text(error, color = colors.rubric, style = MaterialTheme.typography.bodySmall)
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                if (isVisual) {
                    Button(
                        enabled = !busy,
                        modifier = Modifier.weight(1f),
                        onClick = {
                            busy = true
                            scope.launch {
                                runCatching {
                                    val photosId = app.api.photos(limit = 1).rootId.takeIf { it.isNotBlank() }
                                    for (u in shared.uris) app.api.uploadUri(context, u, photosId)
                                }
                                    .onSuccess { onDone() }
                                    .onFailure { error = it.message ?: "Upload failed" }
                                busy = false
                            }
                        },
                    ) {
                        Text(if (busy) "Uploading..." else "Save to Photos")
                    }
                }
                OutlinedButton(
                    enabled = !busy,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching {
                                for (u in shared.uris) app.api.uploadUri(context, u, null)
                            }
                                .onSuccess { onDone() }
                                .onFailure { error = it.message ?: "Upload failed" }
                            busy = false
                        }
                    },
                ) {
                    Text(if (busy) "Uploading..." else "Save to Files")
                }
            }
        } else {
            OutlinedTextField(
                value = title,
                onValueChange = { title = it },
                label = { Text("Title") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            shared.url?.let { u ->
                Text(u, style = MaterialTheme.typography.bodySmall, color = colors.azurite, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            if (shared.text.isNotBlank()) {
                Text(
                    shared.text,
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    maxLines = 4,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (error.isNotBlank()) Text(error, color = colors.rubric, style = MaterialTheme.typography.bodySmall)
            if (shared.url != null) {
                Button(
                    enabled = !busy,
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching { app.api.addTitle("article", shared.url) }
                                .onSuccess { onDone() }
                                .onFailure { error = it.message ?: "Couldn't save article" }
                            busy = false
                        }
                    },
                ) {
                    Text(if (busy) "Saving..." else "Save as Article")
                }
            }
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedButton(
                    enabled = !busy,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        busy = true
                        scope.launch {
                            val body = listOfNotNull(shared.url, shared.text.takeIf { it.isNotBlank() }).joinToString("\n\n")
                            runCatching { app.api.createEntity("note", title.trim().ifBlank { "Note" }, body) }
                                .onSuccess { onDone() }
                                .onFailure { error = it.message ?: "Failed" }
                            busy = false
                        }
                    },
                ) {
                    Text("Save as Note")
                }
                OutlinedButton(
                    enabled = !busy,
                    modifier = Modifier.weight(1f),
                    onClick = {
                        busy = true
                        scope.launch {
                            val props = buildJsonObject {
                                put("due_date", LocalDate.now().toString())
                                put("time_zone", ZoneId.systemDefault().id)
                            }
                            runCatching {
                                app.api.createEntity("task", title.trim().ifBlank { "Task" }, shared.url, properties = props)
                            }
                                .onSuccess { onDone() }
                                .onFailure { error = it.message ?: "Failed" }
                            busy = false
                        }
                    },
                ) {
                    Text("Add as Task")
                }
            }
        }
    }
}

@Composable
fun SettingsScreen(onBack: () -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val sess by app.session.state.collectAsState()
    val backupStatus by PhotoBackup.status.collectAsState()

    var healthMsg by remember { mutableStateOf("") }
    var healthDays by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var latestWeight by remember { mutableStateOf<Double?>(null) }
    var sessions by remember { mutableStateOf<List<SessionInfo>>(emptyList()) }
    var backupMsg by remember { mutableStateOf("") }

    fun loadMeta() {
        scope.launch {
            runCatching { app.api.listEntities("health_day", limit = 14) }
                .onSuccess { list -> healthDays = list.sortedByDescending { it.properties.str("date") }.take(7) }
            runCatching { app.api.listEntities("measurement", limit = 10) }
                .onSuccess { ms ->
                    latestWeight =
                        ms.sortedByDescending { it.properties.str("measured_at") }
                            .firstNotNullOfOrNull { it.properties.doubleVal("weight").takeIf { w -> w > 0 } }
                }
            runCatching { app.api.listSessions() }.onSuccess { sessions = it }
        }
    }

    LaunchedEffect(Unit) { loadMeta() }

    fun syncHealth() {
        HealthSync.turnOn(context)
        healthMsg = "Syncing..."
        scope.launch {
            healthMsg = runCatching { HealthSync.sync(app) }.getOrElse { "Sync failed: ${it.message}" }
            loadMeta()
        }
    }

    val askHealth =
        rememberLauncherForActivityResult(PermissionController.createRequestPermissionResultContract()) { granted ->
            if (HealthSync.canRead(granted)) syncHealth() else healthMsg = "Arza needs permission to read Health Connect"
        }

    val askPhotoPerms =
        rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { res ->
            if (res.values.any { it }) {
                PhotoBackup.setEnabled(context, true)
                PhotoBackup.backupNow(context)
                backupMsg = "Camera roll backup enabled"
            } else {
                backupMsg = "Photo library permission is needed for backup"
            }
        }

    val avgSteps =
        remember(healthDays) {
            val s = healthDays.map { it.properties.intVal("steps") }.filter { it > 0 }
            if (s.isEmpty()) 0 else s.average().roundToInt()
        }
    val avgSleep =
        remember(healthDays) {
            val s = healthDays.map { it.properties.intVal("sleep_minutes") }.filter { it > 0 }
            if (s.isEmpty()) 0 else s.average().roundToInt()
        }
    val avgHr =
        remember(healthDays) {
            val s = healthDays.map { it.properties.intVal("resting_heart_rate") }.filter { it > 0 }
            if (s.isEmpty()) 0 else s.average().roundToInt()
        }

    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(title = "Settings", onBack = onBack)
        HorizontalDivider(color = colors.border)
        Column(
            modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            ArzaCard {
                Text(sess.username, style = MaterialTheme.typography.titleLarge)
                Text(sess.serverUrl, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                Spacer(Modifier.height(10.dp))
                OutlinedButton(onClick = { app.signOut() }) { Text("Sign out") }
            }

            SectionLabel("Appearance")
            val themes = listOf("system" to "System", "light" to "Paper", "dark" to "Dark")
            SegmentedPills(
                options = themes.map { it.second },
                selectedIndex = themes.indexOfFirst { it.first == sess.theme }.coerceAtLeast(0),
                onSelect = { app.session.setTheme(themes[it].first) },
            )

            SectionLabel("Camera roll backup")
            ArzaCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.weight(1f),
                    ) {
                        Icon(Icons.Default.CloudUpload, null, tint = if (backupStatus.enabled) colors.earth else colors.mutedText)
                        Column {
                            Text("Auto-backup photos & videos", style = MaterialTheme.typography.titleSmall)
                            Text(
                                "Uploads new DCIM camera roll items into Photos",
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.mutedText,
                            )
                        }
                    }
                    Switch(
                        checked = backupStatus.enabled,
                        onCheckedChange = { wantOn ->
                            if (!wantOn) {
                                PhotoBackup.setEnabled(context, false)
                                backupMsg = "Auto-backup paused"
                            } else if (PhotoBackup.hasPermission(context)) {
                                PhotoBackup.setEnabled(context, true)
                                PhotoBackup.backupNow(context)
                            } else {
                                askPhotoPerms.launch(PhotoBackup.requiredPermissions())
                            }
                        },
                    )
                }
                Spacer(Modifier.height(8.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("Wi-Fi only", style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = backupStatus.wifiOnly, onCheckedChange = { PhotoBackup.setWifiOnly(context, it) })
                }
                if (backupStatus.lastMessage.isNotBlank() || backupMsg.isNotBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        backupMsg.ifBlank { backupStatus.lastMessage },
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                    )
                }
                Spacer(Modifier.height(8.dp))
                OutlinedButton(
                    enabled = !backupStatus.running,
                    onClick = {
                        if (!PhotoBackup.hasPermission(context)) {
                            askPhotoPerms.launch(PhotoBackup.requiredPermissions())
                        } else {
                            backupMsg = "Checking camera roll..."
                            scope.launch {
                                backupMsg = runCatching { PhotoBackup.runOnce(app) }.getOrElse { "Backup failed: ${it.message}" }
                            }
                        }
                    },
                ) {
                    Text(if (backupStatus.running) "Backing up..." else "Back up now")
                }
            }

            SectionLabel("Health Connect")
            ArzaCard {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Icon(Icons.Default.Favorite, null, tint = colors.rubric)
                    Column(modifier = Modifier.weight(1f)) {
                        Text("Health & sleep sync", style = MaterialTheme.typography.titleSmall)
                        Text(
                            if (HealthSync.enabled(context)) "Syncing steps, sleep, resting HR and weight"
                            else "Bring Health Connect metrics into your library",
                            style = MaterialTheme.typography.bodySmall,
                            color = colors.mutedText,
                        )
                    }
                }
                if (avgSteps > 0 || avgSleep > 0 || avgHr > 0 || latestWeight != null) {
                    Spacer(Modifier.height(10.dp))
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        if (avgSteps > 0) {
                            StatChip("7d steps", "%,d".format(avgSteps), colors.earth, Modifier.weight(1f))
                        }
                        if (avgSleep > 0) {
                            StatChip("7d sleep", "${avgSleep / 60}h ${avgSleep % 60}m", colors.indigo, Modifier.weight(1f))
                        }
                        if (avgHr > 0) {
                            StatChip("Rest HR", "$avgHr bpm", colors.rubric, Modifier.weight(1f))
                        } else if (latestWeight != null) {
                            StatChip("Weight", "$latestWeight kg", colors.ochre, Modifier.weight(1f))
                        }
                    }
                }
                Spacer(Modifier.height(10.dp))
                Button(
                    onClick = {
                        if (!HealthSync.isAvailable(context)) {
                            healthMsg = "Health Connect is not installed"
                        } else {
                            scope.launch {
                                val granted = HealthSync.granted(context)
                                if (HealthSync.enabled(context) && HealthSync.canRead(granted)) syncHealth()
                                else askHealth.launch(HealthSync.permissions)
                            }
                        }
                    }
                ) {
                    Text(if (HealthSync.enabled(context)) "Sync now" else "Connect Health Connect")
                }
                if (healthMsg.isNotBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(healthMsg, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                }
            }

            if (sessions.isNotEmpty()) {
                SectionLabel("Active sessions · ${sessions.size}")
                ArzaCard(padding = PaddingValues(vertical = 4.dp)) {
                    sessions.forEachIndexed { idx, s ->
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Icon(
                                Icons.Default.Devices,
                                null,
                                tint = if (s.current) colors.earth else colors.mutedText,
                                modifier = Modifier.size(18.dp),
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    s.userAgent.ifBlank { "Device" },
                                    style = MaterialTheme.typography.bodyMedium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    if (s.current) "This phone" else "Seen ${formatRelativeTime(s.lastSeenAt)}",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = if (s.current) colors.earth else colors.mutedText,
                                )
                            }
                            if (s.current) {
                                Icon(Icons.Default.CheckCircle, null, tint = colors.earth, modifier = Modifier.size(18.dp))
                            } else {
                                TextButton(
                                    onClick = {
                                        scope.launch {
                                            runCatching { app.api.revokeSession(s.id) }
                                            loadMeta()
                                        }
                                    }
                                ) {
                                    Text("Revoke", color = colors.rubric)
                                }
                            }
                        }
                        if (idx < sessions.lastIndex) {
                            HorizontalDivider(color = colors.border, modifier = Modifier.padding(horizontal = 14.dp))
                        }
                    }
                }
            }

            Text(
                "Arza Android ${BuildConfig.VERSION_NAME}",
                style = MaterialTheme.typography.labelSmall,
                color = colors.subtleText,
                modifier = Modifier.padding(vertical = 8.dp),
            )
            Spacer(Modifier.height(64.dp))
        }
    }
}

@Composable
private fun StatChip(label: String, value: String, tint: Color, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    Column(
        modifier =
            modifier
                .clip(RoundedCornerShape(10.dp))
                .background(colors.surfaceRaised)
                .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                .padding(horizontal = 10.dp, vertical = 8.dp)
    ) {
        Text(label, style = MaterialTheme.typography.labelSmall, color = colors.mutedText)
        Text(value, style = MaterialTheme.typography.titleSmall.copy(fontSize = 14.sp), color = tint, maxLines = 1)
    }
}

suspend fun markAllReadAndSync(app: app.arza.ArzaApp) {
    runCatching { app.api.markNotificationsRead() }
    runCatching { Shade.sync(app, post = false) }
}
