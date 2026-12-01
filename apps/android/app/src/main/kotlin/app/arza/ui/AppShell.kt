package app.arza.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.CheckBox
import androidx.compose.material.icons.filled.CheckBoxOutlineBlank
import androidx.compose.material.icons.filled.CloudDone
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import androidx.health.connect.client.PermissionController
import app.arza.MainActivity
import app.arza.arza
import app.arza.data.ActivityEntry
import app.arza.data.EntitySummary
import app.arza.data.ScheduleItem
import app.arza.health.HealthSync
import app.arza.music.MusicMedia
import app.arza.push.Push
import coil3.compose.AsyncImage
import java.time.LocalDate
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

private enum class Tab(val label: String) {
    Search("Search"),
    Schedule("Schedule"),
    Notes("Notes"),
    Files("Files"),
    Library("Library"),
    Music("Music"),
    Settings("Settings"),
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AppShell(open: String? = null, onOpened: () -> Unit = {}) {
    var tab by remember { mutableStateOf(Tab.Schedule) }
    val context = LocalContext.current
    val app = context.arza
    val playing by app.music.player.now.collectAsState()
    val askNotifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}

    LaunchedEffect(open) {
        when (open) {
            MainActivity.OPEN_SCHEDULE -> tab = Tab.Schedule
            MainActivity.OPEN_MUSIC -> tab = Tab.Music
        }
        if (open != null) onOpened()
    }
    LaunchedEffect(Unit) {
        app.music.player.attach()
        if (Push.available && Build.VERSION.SDK_INT >= 33) {
            val prefs = context.getSharedPreferences("push", Context.MODE_PRIVATE)
            val granted =
                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
            if (!granted && !prefs.getBoolean("asked", false)) {
                prefs.edit { putBoolean("asked", true) }
                askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
        HealthSync.syncIfDue(app)
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(tab.label, style = MaterialTheme.typography.titleLarge) },
                actions = {
                    IconButton(onClick = { tab = Tab.Search }) { Icon(Icons.Default.Search, "Search") }
                    IconButton(onClick = { tab = Tab.Settings }) { Icon(Icons.Default.Settings, "Settings") }
                },
            )
        },
        bottomBar = {
            Column {
                playing?.let { tr ->
                    Card(modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(tr.title, modifier = Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                            IconButton(onClick = { app.music.player.previous() }) { Icon(Icons.Default.SkipPrevious, "Previous") }
                            IconButton(onClick = { app.music.player.toggle() }) {
                                Icon(if (tr.playing) Icons.Default.Pause else Icons.Default.PlayArrow, if (tr.playing) "Pause" else "Play")
                            }
                            IconButton(enabled = tr.hasNext, onClick = { app.music.player.next() }) { Icon(Icons.Default.SkipNext, "Next") }
                        }
                    }
                }
                NavigationBar {
                    NavigationBarItem(
                        selected = tab == Tab.Schedule,
                        onClick = { tab = Tab.Schedule },
                        icon = { Icon(Icons.Default.CalendarMonth, null) },
                        label = { Text("Schedule") },
                    )
                    NavigationBarItem(
                        selected = tab == Tab.Notes,
                        onClick = { tab = Tab.Notes },
                        icon = { Icon(Icons.Default.Description, null) },
                        label = { Text("Notes") },
                    )
                    NavigationBarItem(
                        selected = tab == Tab.Files,
                        onClick = { tab = Tab.Files },
                        icon = { Icon(Icons.Default.Folder, null) },
                        label = { Text("Files") },
                    )
                    NavigationBarItem(
                        selected = tab == Tab.Library,
                        onClick = { tab = Tab.Library },
                        icon = { Icon(Icons.AutoMirrored.Filled.LibraryBooks, null) },
                        label = { Text("Library") },
                    )
                    NavigationBarItem(
                        selected = tab == Tab.Music,
                        onClick = { tab = Tab.Music },
                        icon = { Icon(Icons.Default.MusicNote, null) },
                        label = { Text("Music") },
                    )
                }
            }
        },
    ) { pad ->
        Column(modifier = Modifier.fillMaxSize().padding(pad)) {
            when (tab) {
                Tab.Search -> SearchAndActivityScreen()
                Tab.Schedule -> ScheduleScreen()
                Tab.Notes -> NotesScreen()
                Tab.Files -> FilesScreen()
                Tab.Library -> LibraryScreen()
                Tab.Music -> MusicScreen()
                Tab.Settings -> SettingsScreen()
            }
        }
    }
}

@Composable
private fun SearchAndActivityScreen() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    var q by remember { mutableStateOf("") }
    var hits by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var activity by remember { mutableStateOf<List<ActivityEntry>>(emptyList()) }

    LaunchedEffect(Unit) { runCatching { app.api.activity() }.onSuccess { activity = it } }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
        OutlinedTextField(
            value = q,
            onValueChange = {
                q = it
                if (it.trim().length >= 2) {
                    scope.launch { runCatching { app.api.search(it.trim()) }.onSuccess { hits = it } }
                } else {
                    hits = emptyList()
                }
            },
            label = { Text("Search library") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(12.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (q.isNotBlank()) {
                items(hits) { h ->
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(12.dp)) {
                            Text(h.title.ifBlank { "Untitled" }, style = MaterialTheme.typography.bodyMedium)
                            Text(h.type, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                        }
                    }
                }
            } else {
                items(activity) { a ->
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Row(modifier = Modifier.fillMaxWidth().padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    "${a.action} ${a.changes["title"]?.jsonPrimitive?.contentOrNull ?: ""}",
                                    style = MaterialTheme.typography.bodyMedium,
                                )
                                Text(
                                    a.actorLabel.ifBlank { a.actorKind },
                                    style = MaterialTheme.typography.bodySmall,
                                    color = LocalArzaColors.current.mutedText,
                                )
                            }
                            if (a.undoneAt == null) {
                                OutlinedButton(
                                    onClick = {
                                        scope.launch {
                                            runCatching { app.api.undoActivity(a.id) }
                                            runCatching { app.api.activity() }.onSuccess { activity = it }
                                        }
                                    }
                                ) {
                                    Text("Undo")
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
private fun ScheduleScreen() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val today = remember { LocalDate.now() }
    var items by remember { mutableStateOf<List<ScheduleItem>>(emptyList()) }
    var newTask by remember { mutableStateOf("") }

    fun reload() {
        scope.launch {
            runCatching { app.api.schedule(today.minusDays(7).toString(), today.plusDays(30).toString()) }.onSuccess { items = it }
        }
    }

    LaunchedEffect(Unit) { reload() }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = newTask,
                onValueChange = { newTask = it },
                label = { Text("Add task") },
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            IconButton(
                onClick = {
                    if (newTask.isNotBlank()) {
                        val title = newTask.trim()
                        newTask = ""
                        scope.launch {
                            runCatching {
                                app.api.createEntity(
                                    type = "task",
                                    title = title,
                                    properties = buildJsonObject { put("due_date", today.toString()) },
                                )
                            }
                            reload()
                        }
                    }
                }
            ) {
                Icon(Icons.Default.Add, "Add")
            }
        }
        Spacer(Modifier.height(12.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(items) { it ->
                Card(modifier = Modifier.fillMaxWidth()) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        if (it.kind == "task") {
                            IconButton(
                                onClick = {
                                    scope.launch {
                                        runCatching { app.api.completeTask(it.id, !it.done) }
                                        reload()
                                    }
                                }
                            ) {
                                Icon(
                                    if (it.done) Icons.Default.CheckBox else Icons.Default.CheckBoxOutlineBlank,
                                    contentDescription = "Toggle",
                                    tint = LocalArzaColors.current.azurite,
                                )
                            }
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            Text(it.title, style = MaterialTheme.typography.bodyMedium)
                            val sub = listOfNotNull(it.date.ifBlank { null }, it.dueTime.ifBlank { null }).joinToString(" · ")
                            if (sub.isNotBlank())
                                Text(sub, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun NotesScreen() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    var notes by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var selectedId by remember { mutableStateOf<String?>(null) }
    var title by remember { mutableStateOf("") }
    var body by remember { mutableStateOf("") }

    fun loadList() {
        scope.launch {
            runCatching { app.api.listEntities("note") }
                .onSuccess { list ->
                    notes = list
                    if (selectedId == null && list.isNotEmpty()) {
                        selectedId = list.first().id
                    }
                }
        }
    }

    LaunchedEffect(Unit) { loadList() }
    LaunchedEffect(selectedId) {
        selectedId?.let { id ->
            runCatching { app.api.getEntity(id) }
                .onSuccess { e ->
                    title = e.title
                    body = e.body.orEmpty()
                }
        }
    }

    Column(modifier = Modifier.fillMaxSize().imePadding().padding(16.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(
                onClick = {
                    scope.launch {
                        runCatching { app.api.createEntity("note", "Untitled note", "") }
                            .onSuccess { created ->
                                selectedId = created.id
                                title = created.title
                                body = ""
                                loadList()
                            }
                    }
                }
            ) {
                Text("New note")
            }
            if (selectedId != null) {
                OutlinedButton(
                    onClick = {
                        val id = selectedId ?: return@OutlinedButton
                        scope.launch {
                            runCatching { app.api.updateEntity(id, title = title, body = body) }
                            loadList()
                        }
                    }
                ) {
                    Text("Save")
                }
            }
        }
        Spacer(Modifier.height(10.dp))
        if (selectedId != null) {
            OutlinedTextField(
                value = title,
                onValueChange = { title = it },
                label = { Text("Title") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(8.dp))
            OutlinedTextField(
                value = body,
                onValueChange = { body = it },
                label = { Text("Write note...") },
                modifier = Modifier.fillMaxWidth().weight(1f),
            )
        }
    }
}

@Composable
private fun FilesScreen() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    var folders by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var files by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var currentFolder by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(currentFolder) {
        scope.launch {
            runCatching { app.api.listEntities("file_folder") }.onSuccess { folders = it }
            runCatching { app.api.listEntities("file", parentId = currentFolder, rootOnly = currentFolder == null) }
                .onSuccess { files = it }
        }
    }

    val childFolders = folders.filter { it.parentId == currentFolder }
    val curObj = folders.find { it.id == currentFolder }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
        if (curObj != null) {
            OutlinedButton(onClick = { currentFolder = curObj.parentId }) { Text("Up from ${curObj.title}") }
            Spacer(Modifier.height(8.dp))
        }
        if (childFolders.isNotEmpty()) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                childFolders.take(4).forEach { f ->
                    FilterChip(selected = false, onClick = { currentFolder = f.id }, label = { Text(f.title) })
                }
            }
            Spacer(Modifier.height(8.dp))
        }
        if (curObj?.builtin == "photos") {
            LazyVerticalGrid(
                columns = GridCells.Fixed(3),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                items(files) { f ->
                    AsyncImage(
                        model = app.api.url("/api/v1/files/${f.id}/thumb"),
                        contentDescription = f.title,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxWidth().aspectRatio(1f),
                    )
                }
            }
        } else {
            LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                items(files) { f ->
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(12.dp)) {
                            Text(f.title, style = MaterialTheme.typography.bodyMedium)
                            if (f.locked) Text("Locked", style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.rubric)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun LibraryScreen() {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val kinds = listOf("book", "movie", "show", "game", "podcast", "article")
    var kind by remember { mutableStateOf("book") }
    var items by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }

    fun reload() {
        scope.launch { runCatching { app.api.listEntities(kind) }.onSuccess { items = it } }
    }

    LaunchedEffect(kind) { reload() }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            kinds.forEach { k ->
                FilterChip(selected = kind == k, onClick = { kind = k }, label = { Text(k.replaceFirstChar { it.uppercase() }) })
            }
        }
        Spacer(Modifier.height(10.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(items) { it ->
                val curStatus = it.properties["status"]?.jsonPrimitive?.contentOrNull ?: "want"
                val nextStatus = if (curStatus == "done") "want" else "done"
                Card(
                    modifier =
                        Modifier.fillMaxWidth().clickable {
                            scope.launch {
                                runCatching { app.api.updateEntity(it.id, properties = buildJsonObject { put("status", nextStatus) }) }
                                reload()
                            }
                        }
                ) {
                    Row(modifier = Modifier.fillMaxWidth().padding(12.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(it.title, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                        Text(curStatus, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.earth)
                    }
                }
            }
        }
    }
}

@Composable
private fun MusicScreen() {
    val app = LocalContext.current.arza
    val music by app.music.store.state.collectAsState()
    var error by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        runCatching { app.music.store.refresh() }
            .onSuccess { app.music.store.downloadMissing() }
            .onFailure { if (music.tracks.isEmpty()) error = "Couldn't reach your server" }
    }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            val kept = music.tracks.filter { music.kept(it) }
            val offline = kept.count { music.isOffline(it) }
            Button(enabled = music.tracks.isNotEmpty(), onClick = { app.music.store.setKeepAll(!music.keepAll) }) {
                Text(if (music.keepAll) "Keeping all on this phone ($offline/${kept.size})" else "Keep all on this phone")
            }
            if (music.downloading)
                Text("Downloading...", style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
        }
        if (error.isNotBlank()) Text(error, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
        Spacer(Modifier.height(12.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(music.tracks, key = { it.id }) { tr ->
                val offline = music.isOffline(tr)
                val kept = music.kept(tr)
                Card(
                    modifier =
                        Modifier.fillMaxWidth().clickable { app.music.player.play(music.tracks, start = tr.id, parent = MusicMedia.SONGS) }
                ) {
                    Row(modifier = Modifier.fillMaxWidth().padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(tr.title, style = MaterialTheme.typography.bodyMedium)
                            if (tr.artist.isNotBlank())
                                Text(tr.artist, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                        }
                        IconButton(enabled = !music.keepAll, onClick = { app.music.store.setKept(tr, !kept) }) {
                            Icon(
                                if (offline) Icons.Default.CloudDone else Icons.Default.CloudDownload,
                                contentDescription = if (offline) "On this phone" else if (kept) "Downloading" else "Keep on this phone",
                                tint = if (offline || kept) LocalArzaColors.current.earth else LocalArzaColors.current.mutedText,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SettingsScreen() {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val sess by app.session.state.collectAsState()
    var healthMsg by remember { mutableStateOf("") }

    fun syncHealth() {
        HealthSync.turnOn(context)
        healthMsg = "Syncing..."
        scope.launch { healthMsg = runCatching { HealthSync.sync(app) }.getOrElse { "Sync failed: ${it.message}" } }
    }

    val askHealth =
        rememberLauncherForActivityResult(PermissionController.createRequestPermissionResultContract()) { granted ->
            if (HealthSync.canRead(granted)) syncHealth() else healthMsg = "Arza needs permission to read Health Connect"
        }

    Column(modifier = Modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("Signed in as ${sess.username}", style = MaterialTheme.typography.titleMedium)
        Text(sess.serverUrl, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)

        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("system", "light", "dark").forEach { t ->
                FilterChip(selected = sess.theme == t, onClick = { app.session.setTheme(t) }, label = { Text(t) })
            }
        }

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
            Text("Sync Health Connect")
        }
        if (healthMsg.isNotBlank()) Text(healthMsg, style = MaterialTheme.typography.bodySmall)

        OutlinedButton(onClick = { app.signOut() }) { Text("Sign out") }
    }
}
