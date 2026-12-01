package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.DriveFileMove
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.EntityDetail
import app.arza.data.EntityLinks
import app.arza.data.EntitySummary
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

@Composable
fun NotesTab(
    refreshSignal: Int,
    onOpenNote: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var folders by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var notes by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var selectedFolder by remember { mutableStateOf<String?>("ALL") }
    var query by remember { mutableStateOf("") }
    var loading by remember { mutableStateOf(true) }
    var showNewFolder by remember { mutableStateOf(false) }
    var newFolderName by remember { mutableStateOf("") }

    fun reload() {
        scope.launch {
            loading = true
            runCatching { app.api.listAll("folder") }.onSuccess { folders = it }
            runCatching { app.api.listAll("note") }.onSuccess { notes = it }
            loading = false
        }
    }

    LaunchedEffect(refreshSignal) { reload() }

    val folderNames = remember(folders) { folders.associate { it.id to it.title } }
    val filtered =
        remember(notes, selectedFolder, query) {
            notes.filter { n ->
                val folderOk =
                    when (selectedFolder) {
                        "ALL" -> true
                        "UNFILED" -> n.parentId == null
                        else -> n.parentId == selectedFolder
                    }
                val q = query.trim()
                val queryOk = q.isBlank() || n.title.contains(q, ignoreCase = true) || n.snippet.contains(q, ignoreCase = true)
                folderOk && queryOk
            }
        }
    val pinned = remember(filtered) { filtered.filter { it.properties.bool("pinned") } }
    val regular = remember(filtered) { filtered.filter { !it.properties.bool("pinned") } }

    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                placeholder = { Text("Filter notes") },
                singleLine = true,
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.weight(1f),
            )
            IconButton(onClick = { showNewFolder = true }) {
                Icon(Icons.Default.CreateNewFolder, contentDescription = "New folder", tint = colors.mutedText)
            }
            IconButton(
                onClick = {
                    scope.launch {
                        val parent = selectedFolder?.takeIf { it != "ALL" && it != "UNFILED" }
                        runCatching { app.api.createEntity("note", "Untitled note", "", parentId = parent) }
                            .onSuccess { created ->
                                reload()
                                onOpenNote(created.id)
                            }
                    }
                }
            ) {
                Icon(Icons.Default.Add, contentDescription = "New note", tint = colors.rubric)
            }
        }

        LazyRow(
            contentPadding = PaddingValues(horizontal = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            item { FilterChip(selected = selectedFolder == "ALL", onClick = { selectedFolder = "ALL" }, label = { Text("All") }) }
            item {
                FilterChip(selected = selectedFolder == "UNFILED", onClick = { selectedFolder = "UNFILED" }, label = { Text("Unfiled") })
            }
            items(folders, key = { it.id }) { f ->
                FilterChip(selected = selectedFolder == f.id, onClick = { selectedFolder = f.id }, label = { Text(f.title) })
            }
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 104.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (pinned.isNotEmpty()) {
                item(key = "hdr-pinned") { SectionLabel("Pinned", accent = colors.ochre) }
                items(pinned, key = { "pin-${it.id}" }) { n ->
                    NoteRow(note = n, folderName = n.parentId?.let { folderNames[it] }, pinned = true, onClick = { onOpenNote(n.id) })
                }
            }
            if (regular.isNotEmpty()) {
                if (pinned.isNotEmpty()) {
                    item(key = "hdr-all") { SectionLabel("Notes") }
                }
                items(regular, key = { it.id }) { n ->
                    NoteRow(note = n, folderName = n.parentId?.let { folderNames[it] }, pinned = false, onClick = { onOpenNote(n.id) })
                }
            }
            if (!loading && filtered.isEmpty()) {
                item(key = "empty") {
                    EmptyPlaceholder(
                        icon = Icons.Default.Description,
                        title = if (query.isNotBlank()) "No matching notes" else "No notes here yet",
                        subtitle =
                            if (query.isNotBlank()) "Try a different filter." else "Jot down an idea, journal entry, or context note.",
                        action = {
                            if (query.isBlank()) {
                                Button(
                                    onClick = {
                                        scope.launch {
                                            val parent = selectedFolder?.takeIf { it != "ALL" && it != "UNFILED" }
                                            runCatching { app.api.createEntity("note", "Untitled note", "", parentId = parent) }
                                                .onSuccess { created ->
                                                    reload()
                                                    onOpenNote(created.id)
                                                }
                                        }
                                    }
                                ) {
                                    Text("Write a note")
                                }
                            }
                        },
                    )
                }
            }
        }
    }

    if (showNewFolder) {
        AlertDialog(
            onDismissRequest = { showNewFolder = false },
            title = { Text("New folder", style = MaterialTheme.typography.titleLarge) },
            text = {
                OutlinedTextField(
                    value = newFolderName,
                    onValueChange = { newFolderName = it },
                    label = { Text("Folder name") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                Button(
                    enabled = newFolderName.isNotBlank(),
                    onClick = {
                        val name = newFolderName.trim()
                        newFolderName = ""
                        showNewFolder = false
                        scope.launch {
                            runCatching { app.api.createEntity("folder", name) }
                                .onSuccess {
                                    reload()
                                    selectedFolder = it.id
                                }
                        }
                    },
                ) {
                    Text("Create")
                }
            },
            dismissButton = { TextButton(onClick = { showNewFolder = false }) { Text("Cancel") } },
        )
    }
}

@Composable
private fun NoteRow(
    note: EntitySummary,
    folderName: String?,
    pinned: Boolean,
    onClick: () -> Unit,
) {
    val colors = LocalArzaColors.current
    ArzaCard(onClick = onClick) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (pinned) {
                Icon(Icons.Default.PushPin, null, tint = colors.ochre, modifier = Modifier.size(15.dp))
            }
            Text(
                note.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.titleLarge.copy(fontSize = 20.sp, lineHeight = 24.sp),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            val stamp = formatRelativeTime(note.updatedAt)
            if (stamp.isNotBlank()) {
                Text(stamp, style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
            }
        }
        if (note.snippet.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text(
                note.snippet.replace('\n', ' '),
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (!folderName.isNullOrBlank()) {
            Spacer(Modifier.height(6.dp))
            StatusPill(folderName, colors.slate)
        }
    }
}

@Composable
fun NoteDetailScreen(
    noteId: String,
    onBack: () -> Unit,
    onOpenEntityId: (String) -> Unit,
    onOpenEntitySummary: (EntitySummary) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var note by remember { mutableStateOf<EntityDetail?>(null) }
    var links by remember { mutableStateOf<EntityLinks?>(null) }
    var folders by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var title by remember { mutableStateOf("") }
    var body by remember { mutableStateOf("") }
    var pinned by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf(false) }
    var dirty by remember { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    var showMove by remember { mutableStateOf(false) }
    var showDelete by remember { mutableStateOf(false) }

    LaunchedEffect(noteId) {
        runCatching { app.api.getEntity(noteId) }
            .onSuccess { e ->
                note = e
                title = e.title
                body = e.body.orEmpty()
                pinned = e.properties.bool("pinned")
                editing = e.body.isNullOrBlank()
                dirty = false
            }
        runCatching { app.api.entityLinks(noteId) }.onSuccess { links = it }
        runCatching { app.api.listAll("folder") }.onSuccess { folders = it }
    }

    fun persist(then: (() -> Unit)? = null) {
        if (!dirty) {
            then?.invoke()
            return
        }
        saving = true
        scope.launch {
            runCatching { app.api.updateEntity(noteId, title = title.trim().ifBlank { "Untitled" }, body = body) }
                .onSuccess { updated ->
                    note = updated
                    dirty = false
                    runCatching { app.api.entityLinks(noteId) }.onSuccess { links = it }
                }
            saving = false
            then?.invoke()
        }
    }

    val folderLabel = folders.firstOrNull { it.id == note?.parentId }?.title.orEmpty()

    Column(modifier = Modifier.fillMaxSize().imePadding()) {
        DetailTopBar(
            title = if (editing) "Edit note" else title.ifBlank { "Note" },
            subtitle = folderLabel,
            onBack = { persist { onBack() } },
            actions = {
                IconButton(
                    onClick = {
                        val next = !pinned
                        pinned = next
                        scope.launch { runCatching { app.api.updateEntity(noteId, properties = buildJsonObject { put("pinned", next) }) } }
                    }
                ) {
                    Icon(
                        Icons.Default.PushPin,
                        contentDescription = if (pinned) "Unpin" else "Pin",
                        tint = if (pinned) colors.ochre else colors.mutedText,
                    )
                }
                IconButton(onClick = { showMove = true }) {
                    Icon(Icons.AutoMirrored.Filled.DriveFileMove, contentDescription = "Move folder", tint = colors.mutedText)
                }
                IconButton(
                    onClick = {
                        if (editing) {
                            persist { editing = false }
                        } else {
                            editing = true
                        }
                    }
                ) {
                    Icon(
                        if (editing) Icons.Default.Visibility else Icons.Default.Edit,
                        contentDescription = if (editing) "Preview" else "Edit",
                        tint = colors.azurite,
                    )
                }
                if (dirty) {
                    IconButton(enabled = !saving, onClick = { persist() }) {
                        Icon(Icons.Default.Check, contentDescription = "Save", tint = colors.earth)
                    }
                }
                IconButton(onClick = { showDelete = true }) {
                    Icon(Icons.Default.Delete, contentDescription = "Delete", tint = colors.rubric)
                }
            },
        )
        HorizontalDivider(color = colors.border)

        if (editing) {
            Column(
                modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                BasicTextField(
                    value = title,
                    onValueChange = {
                        title = it
                        dirty = true
                    },
                    textStyle = MaterialTheme.typography.headlineMedium.copy(color = MaterialTheme.colorScheme.onBackground),
                    cursorBrush = SolidColor(colors.rubric),
                    modifier = Modifier.fillMaxWidth(),
                    decorationBox = { inner ->
                        if (title.isEmpty()) Text("Title", style = MaterialTheme.typography.headlineMedium, color = colors.subtleText)
                        inner()
                    },
                )
                HorizontalDivider(color = colors.border)
                BasicTextField(
                    value = body,
                    onValueChange = {
                        body = it
                        dirty = true
                    },
                    textStyle = MaterialTheme.typography.bodyLarge.copy(color = MaterialTheme.colorScheme.onBackground, lineHeight = 26.sp),
                    cursorBrush = SolidColor(colors.rubric),
                    modifier = Modifier.fillMaxWidth().height(420.dp),
                    decorationBox = { inner ->
                        if (body.isEmpty())
                            Text("Write in Markdown...", style = MaterialTheme.typography.bodyLarge, color = colors.subtleText)
                        inner()
                    },
                )
            }
            Row(
                modifier =
                    Modifier.fillMaxWidth()
                        .background(colors.surfaceRaised)
                        .border(1.dp, colors.border)
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                listOf("H2" to "\n## ", "Bold" to "****", "Task" to "\n- [ ] ", "Quote" to "\n> ").forEach { (lbl, insert) ->
                    Box(
                        modifier =
                            Modifier.clip(RoundedCornerShape(8.dp))
                                .background(colors.surfaceCard)
                                .border(1.dp, colors.border, RoundedCornerShape(8.dp))
                                .clickable {
                                    body += insert
                                    dirty = true
                                }
                                .padding(horizontal = 10.dp, vertical = 6.dp)
                    ) {
                        Text(lbl, style = MaterialTheme.typography.labelMedium)
                    }
                }
                Spacer(Modifier.weight(1f))
                Text(
                    if (saving) "Saving..." else if (dirty) "Unsaved" else "Saved",
                    style = MaterialTheme.typography.labelSmall,
                    color = if (dirty) colors.ochre else colors.earth,
                )
            }
        } else {
            Column(
                modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(title.ifBlank { "Untitled" }, style = MaterialTheme.typography.headlineMedium)
                val blocks = remember(body) { MarkdownParser.parse(body) }
                if (blocks.isEmpty()) {
                    Text(
                        "Empty note. Tap the pencil icon to start writing.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = colors.mutedText,
                    )
                } else {
                    MarkdownDocument(
                        blocks = blocks,
                        onOpenArzaLink = onOpenEntityId,
                        onToggleCheck = { idx ->
                            val nextBody = MarkdownParser.toggleCheckLine(body, idx)
                            body = nextBody
                            scope.launch { runCatching { app.api.updateEntity(noteId, body = nextBody) } }
                        },
                    )
                }
                Spacer(Modifier.height(8.dp))
                EntityLinksCard(links = links, onOpenEntity = onOpenEntitySummary)
                Spacer(Modifier.height(48.dp))
            }
        }
    }

    if (showMove) {
        AlertDialog(
            onDismissRequest = { showMove = false },
            title = { Text("Move note", style = MaterialTheme.typography.titleLarge) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    OutlinedButton(
                        modifier = Modifier.fillMaxWidth(),
                        onClick = {
                            showMove = false
                            scope.launch { runCatching { app.api.updateEntity(noteId, clearParent = true) }.onSuccess { note = it } }
                        },
                    ) {
                        Text("Unfiled")
                    }
                    folders.forEach { f ->
                        OutlinedButton(
                            modifier = Modifier.fillMaxWidth(),
                            onClick = {
                                showMove = false
                                scope.launch { runCatching { app.api.updateEntity(noteId, moveTo = f.id) }.onSuccess { note = it } }
                            },
                        ) {
                            Text(f.title)
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(onClick = { showMove = false }) { Text("Close") } },
        )
    }

    if (showDelete) {
        AlertDialog(
            onDismissRequest = { showDelete = false },
            title = { Text("Delete note?", style = MaterialTheme.typography.titleLarge) },
            text = { Text("It can be restored from Trash if needed.") },
            confirmButton = {
                Button(
                    onClick = {
                        showDelete = false
                        scope.launch { runCatching { app.api.deleteEntity(noteId) }.onSuccess { onBack() } }
                    }
                ) {
                    Text("Delete")
                }
            },
            dismissButton = { TextButton(onClick = { showDelete = false }) { Text("Cancel") } },
        )
    }
}
