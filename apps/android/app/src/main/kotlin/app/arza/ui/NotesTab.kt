package app.arza.ui

import android.content.Context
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.DriveFileMove
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Edit
import app.arza.data.EntityDetail
import app.arza.data.EntityLinks
import app.arza.data.EntitySummary
import app.arza.data.SyncState
import app.arza.data.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private data class TreeRow(val item: EntitySummary, val depth: Int)

private val titleOrder =
    Comparator<EntitySummary> { a, b -> naturalCompare(a.title.ifBlank { "Untitled" }, b.title.ifBlank { "Untitled" }) }

fun naturalCompare(a: String, b: String): Int {
    val re = Regex("""\d+|\D+""")
    val x = re.findAll(a.lowercase()).map { it.value }.toList()
    val y = re.findAll(b.lowercase()).map { it.value }.toList()
    for (i in 0 until minOf(x.size, y.size)) {
        val p = x[i]
        val q = y[i]
        val c =
            if (p[0].isDigit() && q[0].isDigit()) {
                p.trimStart('0').length.compareTo(q.trimStart('0').length).takeIf { it != 0 }
                    ?: p.trimStart('0').compareTo(q.trimStart('0'))
            } else {
                p.compareTo(q)
            }
        if (c != 0) return c
    }
    return x.size.compareTo(y.size)
}

fun folderPath(id: String?, byId: Map<String, EntitySummary>): String {
    val out = mutableListOf<String>()
    var cur = id?.let { byId[it] }
    while (cur != null && out.size < 10) {
        out.add(0, cur.title.ifBlank { "Untitled" })
        cur = cur.parentId?.let { byId[it] }
    }
    return out.joinToString(" / ")
}

private fun expandedFolders(context: Context): Set<String> =
    context.getSharedPreferences("notes", Context.MODE_PRIVATE).getStringSet("expanded", emptySet()).orEmpty()

private fun saveExpanded(context: Context, ids: Set<String>) =
    context.getSharedPreferences("notes", Context.MODE_PRIVATE).edit { putStringSet("expanded", ids) }

suspend fun deleteWithUndo(app: ArzaApp, id: String, title: String, inside: Int = 0, onUndone: () -> Unit = {}): Boolean {
    val result = runCatching { app.api.deleteEntity(id) }
    result.onFailure { app.notify(it.userMessage()) }
    if (result.isFailure) return false
    val more = if (inside > 0) " and $inside more" else ""
    app.notify("Deleted “${title.ifBlank { "Untitled" }}”$more", "Undo") {
        runCatching { app.api.restoreDeleted(id) }.onSuccess { onUndone() }.onFailure { app.notify(it.userMessage()) }
    }
    return true
}

@Composable
fun NotesTab(
    refreshSignal: Int,
    onOpenNote: (String) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var items by remember { mutableStateOf<List<EntitySummary>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var query by rememberSaveable { mutableStateOf("") }
    var expanded by remember { mutableStateOf(expandedFolders(context)) }
    var naming by remember { mutableStateOf<Pair<String?, EntitySummary?>?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    LaunchedEffect(refreshSignal, reloads) {
        runCatching { app.api.listAll("folder") + app.api.listAll("note") }
            .onSuccess {
                items = it
                error = null
            }
            .onFailure { error = it.userMessage() }
    }

    fun toggle(id: String, open: Boolean? = null) {
        val next = if (open ?: (id !in expanded)) expanded + id else expanded - id
        expanded = next
        saveExpanded(context, next)
    }

    fun newNote(parentId: String?) {
        scope.launch {
            runCatching { app.api.createEntity("note", "", "", parentId = parentId) }
                .onSuccess { created ->
                    if (parentId != null) toggle(parentId, open = true)
                    onOpenNote(created.id)
                }
                .onFailure { app.notify(it.userMessage()) }
        }
    }

    val all = items.orEmpty()
    val byId = remember(all) { all.associateBy { it.id } }
    val rows =
        remember(all, expanded) {
            val children = all.groupBy { it.parentId?.takeIf { p -> byId[p]?.type == "folder" } }
            val out = mutableListOf<TreeRow>()
            fun walk(parent: String?, depth: Int) {
                val kids = children[parent].orEmpty()
                val sorted =
                    kids.filter { it.type == "folder" }.sortedWith(titleOrder) + kids.filter { it.type != "folder" }.sortedWith(titleOrder)
                for (k in sorted) {
                    out += TreeRow(k, depth)
                    if (k.type == "folder" && k.id in expanded) walk(k.id, depth + 1)
                }
            }
            walk(null, 0)
            out
        }
    val matches =
        remember(all, query) {
            val q = query.trim()
            if (q.isBlank()) emptyList()
            else
                all.filter { it.type == "note" && (it.title.contains(q, ignoreCase = true) || it.snippet.contains(q, ignoreCase = true)) }
                    .sortedWith(titleOrder)
        }

    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                placeholder = { Text("Filter notes") },
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            IconButton(onClick = { naming = null to null }) {
                Icon(Icons.Default.CreateNewFolder, contentDescription = "New folder", tint = colors.mutedText)
            }
            IconButton(onClick = { newNote(null) }) { Icon(Icons.Default.Add, contentDescription = "New note", tint = colors.mutedText) }
        }

        when {
            items == null && error != null -> ErrorState(error!!, onRetry = { reloads++ })
            items == null -> LoadingState()
            else ->
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 8.dp, end = 8.dp, top = 2.dp, bottom = 104.dp),
                ) {
                    if (error != null) item(key = "error") { InlineNotice(error!!, Modifier.padding(horizontal = 8.dp)) { reloads++ } }
                    if (query.isNotBlank()) {
                        if (matches.isEmpty()) {
                            item(key = "none") {
                                Text(
                                    "No notes match “${query.trim()}”.",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = colors.mutedText,
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 24.dp),
                                )
                            }
                        }
                        items(matches, key = { "m-${it.id}" }) { n ->
                            NoteLine(note = n, depth = 0, path = folderPath(n.parentId, byId), onClick = { onOpenNote(n.id) })
                        }
                    } else if (rows.isEmpty()) {
                        item(key = "empty") {
                            TextButton(onClick = { newNote(null) }, modifier = Modifier.padding(horizontal = 4.dp, vertical = 8.dp)) {
                                Text("Create your first note")
                            }
                        }
                    } else {
                        items(rows, key = { it.item.id }) { row ->
                            if (row.item.type == "folder") {
                                FolderLine(
                                    folder = row.item,
                                    depth = row.depth,
                                    open = row.item.id in expanded,
                                    onToggle = { toggle(row.item.id) },
                                    onNewNote = { newNote(row.item.id) },
                                    onNewFolder = { naming = row.item.id to null },
                                    onRename = { naming = row.item.parentId to row.item },
                                    onMoveTop =
                                        if (row.item.parentId != null) {
                                            { scope.launch { if (app.change(row.item.id, Edit(clearParent = true))) reloads++ } }
                                        } else null,
                                    onDelete = {
                                        scope.launch {
                                            fun within(id: String): Int = all.filter { it.parentId == id }.sumOf { 1 + within(it.id) }
                                            if (deleteWithUndo(app, row.item.id, row.item.title, within(row.item.id)) { reloads++ })
                                                reloads++
                                        }
                                    },
                                )
                            } else {
                                NoteLine(note = row.item, depth = row.depth, path = "", onClick = { onOpenNote(row.item.id) })
                            }
                        }
                    }
                }
        }
    }

    naming?.let { (parentId, renaming) ->
        NameDialog(
            title = if (renaming != null) "Rename folder" else "New folder",
            initial = renaming?.title.orEmpty(),
            action = if (renaming != null) "Rename" else "Create",
            onDismiss = { naming = null },
            onDone = { name ->
                naming = null
                scope.launch {
                    val ok =
                        if (renaming != null) app.change(renaming.id, Edit(title = name))
                        else
                            runCatching { app.api.createEntity("folder", name, parentId = parentId) }
                                .onFailure { app.notify(it.userMessage()) }
                                .isSuccess
                    if (ok) {
                        if (parentId != null) toggle(parentId, open = true)
                        reloads++
                    }
                }
            },
        )
    }
}

@Composable
fun NameDialog(title: String, initial: String, action: String, onDismiss: () -> Unit, onDone: (String) -> Unit, label: String = "Name") {
    var name by rememberSaveable { mutableStateOf(initial) }
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title, style = MaterialTheme.typography.titleLarge) },
        text = {
            OutlinedTextField(
                value = name,
                onValueChange = { name = it },
                label = { Text(label) },
                singleLine = true,
                modifier = Modifier.fillMaxWidth().focusRequester(focus),
            )
        },
        confirmButton = { Button(enabled = name.isNotBlank(), onClick = { onDone(name.trim()) }) { Text(action) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

@Composable
private fun FolderLine(
    folder: EntitySummary,
    depth: Int,
    open: Boolean,
    onToggle: () -> Unit,
    onNewNote: () -> Unit,
    onNewFolder: () -> Unit,
    onRename: () -> Unit,
    onMoveTop: (() -> Unit)?,
    onDelete: () -> Unit,
) {
    val colors = LocalArzaColors.current
    var menu by remember { mutableStateOf(false) }
    Row(
        modifier =
            Modifier.fillMaxWidth()
                .heightIn(min = 44.dp)
                .clip(RoundedCornerShape(6.dp))
                .clickable(onClick = onToggle)
                .padding(start = (6 + depth * 14).dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(
            if (open) Icons.Default.ExpandMore else Icons.Default.ChevronRight,
            null,
            tint = colors.subtleText,
            modifier = Modifier.size(16.dp),
        )
        Icon(if (open) Icons.Default.FolderOpen else Icons.Default.Folder, null, tint = colors.mutedText, modifier = Modifier.size(18.dp))
        Text(
            folder.title.ifBlank { "Untitled" },
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        if (folder.locked)
            Icon(Icons.Default.Lock, contentDescription = "Hidden from Arza", tint = colors.subtleText, modifier = Modifier.size(14.dp))
        IconButton(onClick = onNewNote) {
            Icon(Icons.Default.Add, contentDescription = "New note in ${folder.title}", tint = colors.subtleText)
        }
        Box {
            IconButton(onClick = { menu = true }) {
                Icon(Icons.Default.MoreVert, contentDescription = "More for ${folder.title}", tint = colors.subtleText)
            }
            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                DropdownMenuItem(
                    text = { Text("New note") },
                    onClick = {
                        menu = false
                        onNewNote()
                    },
                )
                DropdownMenuItem(
                    text = { Text("New folder") },
                    onClick = {
                        menu = false
                        onNewFolder()
                    },
                )
                DropdownMenuItem(
                    text = { Text("Rename") },
                    onClick = {
                        menu = false
                        onRename()
                    },
                )
                if (onMoveTop != null)
                    DropdownMenuItem(
                        text = { Text("Move to top level") },
                        onClick = {
                            menu = false
                            onMoveTop()
                        },
                    )
                HorizontalDivider(color = colors.border)
                DropdownMenuItem(
                    text = { Text("Delete", color = colors.rubric) },
                    onClick = {
                        menu = false
                        onDelete()
                    },
                )
            }
        }
    }
}

@Composable
private fun NoteLine(note: EntitySummary, depth: Int, path: String, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        modifier =
            Modifier.fillMaxWidth()
                .heightIn(min = 44.dp)
                .clip(RoundedCornerShape(6.dp))
                .clickable(onClick = onClick)
                .padding(start = (6 + depth * 14 + 22).dp, end = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(Icons.Default.Description, null, tint = colors.subtleText, modifier = Modifier.size(16.dp))
        Column(modifier = Modifier.weight(1f).padding(vertical = 6.dp)) {
            Text(
                note.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.bodyMedium,
                color = if (note.title.isBlank()) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (path.isNotBlank()) Text(path, style = MaterialTheme.typography.labelSmall, color = colors.subtleText, maxLines = 1)
        }
        if (note.properties.bool("pinned"))
            Icon(Icons.Default.PushPin, contentDescription = "Pinned", tint = colors.subtleText, modifier = Modifier.size(14.dp))
        if (note.locked)
            Icon(Icons.Default.Lock, contentDescription = "Hidden from Arza", tint = colors.subtleText, modifier = Modifier.size(14.dp))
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
    val sync = remember(noteId) { app.sync(noteId) }
    val state by sync.state.collectAsState()
    val note by sync.entity.collectAsState()

    var links by remember { mutableStateOf<EntityLinks?>(null) }
    var folders by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var title by rememberSaveable(noteId, stateSaver = TextFieldValue.Saver) { mutableStateOf(TextFieldValue("")) }
    var body by remember(noteId) { mutableStateOf(TextFieldValue(sync.latest()?.body ?: sync.entity.value?.body.orEmpty())) }
    var editing by rememberSaveable(noteId) { mutableStateOf<Boolean?>(null) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var gone by remember { mutableStateOf(false) }
    var reloads by remember { mutableIntStateOf(0) }
    var showMove by remember { mutableStateOf(false) }
    var menu by remember { mutableStateOf(false) }
    val titleFocus = remember { FocusRequester() }

    fun show(e: EntityDetail) {
        val p = sync.pending
        val t = p?.title ?: e.title
        val b = p?.body ?: e.body.orEmpty()
        if (title.text != t) title = TextFieldValue(t, TextRange(t.length))
        if (body.text != b) body = TextFieldValue(b, TextRange(b.length))
        if (editing == null) editing = b.isBlank()
    }

    LaunchedEffect(noteId, reloads) {
        runCatching { app.api.getEntity(noteId) }
            .onSuccess { e ->
                sync.open(e)
                show(e)
                loadError = null
                if (e.title.isBlank() && e.body.isNullOrBlank() && sync.pending == null) runCatching { titleFocus.requestFocus() }
            }
            .onFailure {
                if (it is app.arza.data.ApiException && it.code == 404) gone = true else loadError = it.userMessage()
                sync.entity.value?.let(::show)
            }
        runCatching { app.api.entityLinks(noteId) }.onSuccess { links = it }
        runCatching { app.api.listAll("folder") }.onSuccess { folders = it }
    }

    LaunchedEffect(state, title.text, body.text) {
        when (state) {
            SyncState.Pending -> {
                delay(600)
                app.scope.launch { sync.flush() }
            }
            is SyncState.Failed -> {
                delay(5000)
                app.scope.launch { sync.flush() }
            }
            else -> {}
        }
    }

    DisposableEffect(noteId) {
        onDispose {
            if (sync.unsaved && sync.state.value !is SyncState.Conflict) {
                app.scope.launch { if (!sync.flush()) app.notify("Your last note edit couldn't be saved. Open the note again to save it.") }
            }
        }
    }

    fun change(t: TextFieldValue? = null, b: TextFieldValue? = null) {
        if (t != null) {
            val changed = t.text != title.text
            title = t
            if (changed) sync.edit(Edit(title = t.text))
        }
        if (b != null) {
            val changed = b.text != body.text
            body = b
            if (changed) sync.edit(Edit(body = b.text))
        }
    }

    fun insert(prefix: String, suffix: String = "", lineStart: Boolean = false) {
        val text = body.text
        val sel = body.selection
        val atLineStart = sel.min == 0 || text[sel.min - 1] == '\n'
        val lead = if (lineStart && !atLineStart) "\n" else ""
        val chosen = text.substring(sel.min, sel.max)
        val next = text.substring(0, sel.min) + lead + prefix + chosen + suffix + text.substring(sel.max)
        val cursor = sel.min + lead.length + prefix.length + chosen.length
        change(b = TextFieldValue(next, TextRange(cursor)))
    }

    val byId = remember(folders) { folders.associateBy { it.id } }
    val crumb = listOf("Notes", folderPath(note?.parentId, byId)).filter { it.isNotBlank() }.joinToString(" › ")
    val isEditing = editing == true

    Column(modifier = Modifier.fillMaxSize().imePadding()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
            Text(
                crumb,
                style = MaterialTheme.typography.labelMedium,
                color = colors.mutedText,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            SaveIndicator(state, Modifier.padding(horizontal = 6.dp))
            if (note?.locked == true)
                Icon(Icons.Default.Lock, contentDescription = "Hidden from Arza", tint = colors.subtleText, modifier = Modifier.size(14.dp))
            IconButton(onClick = { editing = !isEditing }) {
                Icon(
                    if (isEditing) Icons.Default.Visibility else Icons.Default.Edit,
                    contentDescription = if (isEditing) "Preview" else "Edit",
                )
            }
            IconButton(enabled = note != null, onClick = { showMove = true }) {
                Icon(Icons.AutoMirrored.Filled.DriveFileMove, contentDescription = "Move to a folder")
            }
            Box {
                IconButton(enabled = note != null, onClick = { menu = true }) { Icon(Icons.Default.MoreVert, contentDescription = "More") }
                val n = note
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    if (n != null) {
                        val pinned =
                            sync.pending?.properties?.get("pinned")?.let {
                                (it as? kotlinx.serialization.json.JsonPrimitive)?.content == "true"
                            } ?: n.properties.bool("pinned")
                        DropdownMenuItem(
                            text = { Text(if (pinned) "Unpin" else "Pin") },
                            leadingIcon = { Icon(Icons.Default.PushPin, null) },
                            onClick = {
                                menu = false
                                sync.edit(Edit(properties = buildJsonObject { put("pinned", !pinned) }))
                                app.scope.launch { sync.flush() }
                            },
                        )
                        DropdownMenuItem(
                            text = { Text(if (n.locked) "Show to Arza" else "Hide from Arza") },
                            leadingIcon = { Icon(Icons.Default.Lock, null) },
                            onClick = {
                                menu = false
                                sync.edit(Edit(locked = !n.locked))
                                app.scope.launch { sync.flush() }
                            },
                        )
                        HorizontalDivider(color = colors.border)
                        DropdownMenuItem(
                            text = { Text("Delete", color = colors.rubric) },
                            onClick = {
                                menu = false
                                scope.launch {
                                    if (deleteWithUndo(app, n.id, title.text)) {
                                        sync.useTheirs(n)
                                        onBack()
                                    }
                                }
                            },
                        )
                    }
                }
            }
        }
        HorizontalDivider(color = colors.border)

        when {
            gone ->
                Text(
                    "This note doesn’t exist (or was deleted).",
                    style = MaterialTheme.typography.bodyMedium,
                    color = colors.mutedText,
                    modifier = Modifier.padding(24.dp),
                )
            note == null && loadError != null -> ErrorState(loadError!!, onRetry = { reloads++ })
            note == null -> LoadingState()
            else -> {
                (state as? SyncState.Conflict)?.let { c ->
                    ConflictBanner(
                        "This note was changed somewhere else while you were editing.",
                        onUseTheirs = {
                            sync.useTheirs(c.theirs)
                            show(c.theirs)
                        },
                        onKeepMine = { app.scope.launch { sync.keepMine(c.theirs) } },
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                    )
                }
                (state as? SyncState.Failed)?.let { f ->
                    InlineNotice("Not saved: ${f.message}", Modifier.padding(horizontal = 20.dp)) { app.scope.launch { sync.flush() } }
                }
                Column(
                    modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    BasicTextField(
                        value = title,
                        onValueChange = { change(t = TextFieldValue(it.text.replace("\n", " "), it.selection, it.composition)) },
                        textStyle = MaterialTheme.typography.headlineMedium.copy(color = MaterialTheme.colorScheme.onBackground),
                        cursorBrush = SolidColor(MaterialTheme.colorScheme.onBackground),
                        modifier = Modifier.fillMaxWidth().focusRequester(titleFocus),
                        decorationBox = { inner ->
                            if (title.text.isEmpty())
                                Text("Untitled", style = MaterialTheme.typography.headlineMedium, color = colors.subtleText)
                            inner()
                        },
                    )
                    if (isEditing) {
                        BasicTextField(
                            value = body,
                            onValueChange = { change(b = it) },
                            textStyle =
                                MaterialTheme.typography.bodyLarge.copy(color = MaterialTheme.colorScheme.onBackground, lineHeight = 26.sp),
                            cursorBrush = SolidColor(MaterialTheme.colorScheme.onBackground),
                            modifier = Modifier.fillMaxWidth().heightIn(min = 320.dp),
                            decorationBox = { inner ->
                                if (body.text.isEmpty())
                                    Text("Write in Markdown…", style = MaterialTheme.typography.bodyLarge, color = colors.subtleText)
                                inner()
                            },
                        )
                    } else {
                        val blocks = remember(body.text) { MarkdownParser.parse(body.text) }
                        if (blocks.isEmpty()) {
                            Text(
                                "Empty note. Tap the pencil to write.",
                                style = MaterialTheme.typography.bodyMedium,
                                color = colors.mutedText,
                                modifier = Modifier.clickable { editing = true },
                            )
                        } else {
                            MarkdownDocument(
                                blocks = blocks,
                                onOpenArzaLink = onOpenEntityId,
                                onToggleCheck = { idx ->
                                    val next = MarkdownParser.toggleCheckLine(body.text, idx)
                                    change(b = TextFieldValue(next, TextRange(next.length)))
                                },
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        EntityLinksCard(links = links, onOpenEntity = onOpenEntitySummary)
                        Spacer(Modifier.height(48.dp))
                    }
                }
                if (isEditing) {
                    Row(
                        modifier =
                            Modifier.fillMaxWidth()
                                .background(colors.surfaceRaised)
                                .border(1.dp, colors.border)
                                .padding(horizontal = 12.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        listOf<Pair<String, () -> Unit>>(
                                "H2" to { insert("## ", lineStart = true) },
                                "Bold" to { insert("**", "**") },
                                "Task" to { insert("- [ ] ", lineStart = true) },
                                "Quote" to { insert("> ", lineStart = true) },
                            )
                            .forEach { (lbl, act) ->
                                Box(
                                    modifier =
                                        Modifier.heightIn(min = 36.dp)
                                            .clip(RoundedCornerShape(6.dp))
                                            .background(colors.surfaceCard)
                                            .border(1.dp, colors.border, RoundedCornerShape(6.dp))
                                            .clickable(onClick = act)
                                            .padding(horizontal = 12.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(lbl, style = MaterialTheme.typography.labelMedium)
                                }
                            }
                    }
                }
            }
        }
    }

    if (showMove) {
        val n = note
        val current = n?.parentId
        val options =
            remember(folders) { folders.map { it.id to folderPath(it.id, byId) }.sortedWith { a, b -> naturalCompare(a.second, b.second) } }
        AlertDialog(
            onDismissRequest = { showMove = false },
            title = { Text("Move to", style = MaterialTheme.typography.titleLarge) },
            text = {
                LazyColumn(modifier = Modifier.heightIn(max = 360.dp)) {
                    item(key = "top") {
                        MoveOption("Top level", current == null) {
                            showMove = false
                            if (current != null) {
                                sync.edit(Edit(clearParent = true))
                                app.scope.launch { if (sync.flush()) app.notify("Moved to the top level") }
                            }
                        }
                    }
                    items(options, key = { it.first }) { (id, path) ->
                        MoveOption(path, current == id) {
                            showMove = false
                            if (current != id) {
                                sync.edit(Edit(moveTo = id))
                                app.scope.launch { if (sync.flush()) app.notify("Moved to $path") }
                            }
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(onClick = { showMove = false }) { Text("Cancel") } },
        )
    }
}

@Composable
private fun MoveOption(label: String, selected: Boolean, onClick: () -> Unit) {
    Row(
        modifier =
            Modifier.fillMaxWidth()
                .heightIn(min = 44.dp)
                .clip(RoundedCornerShape(6.dp))
                .clickable(onClick = onClick)
                .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            label,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.weight(1f),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (selected) Icon(Icons.Default.Check, contentDescription = "Current", modifier = Modifier.size(16.dp).width(16.dp))
    }
}
