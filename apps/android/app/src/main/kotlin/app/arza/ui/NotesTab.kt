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
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.edit
import androidx.lifecycle.compose.LifecycleStartEffect
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.BODY
import app.arza.data.Edit
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.EntityLinks
import app.arza.data.FolderEntity
import app.arza.data.NewFolder
import app.arza.data.NoteEntity
import app.arza.data.SaveState
import app.arza.data.TITLE
import app.arza.data.attempt
import app.arza.data.noteChange
import app.arza.data.userMessage
import app.arza.data.with
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

private const val DEEPEST = 10
private const val MARKED = 2_000L

private data class TreeRow(val item: Entity, val depth: Int)

private val titleOrder = Comparator<Entity> { a, b -> naturalCompare(a.title.ifBlank { "Untitled" }, b.title.ifBlank { "Untitled" }) }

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

fun folderPath(id: String?, byId: Map<String, Entity>): String {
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

@Composable
fun NotesTab(
    refreshSignal: Int,
    reveal: String?,
    onRevealed: () -> Unit,
    onOpenNote: (String) -> Unit,
    onNewNote: (parent: String?) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var items by rememberShown("notes") { mutableStateOf<List<Entity>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var query by rememberSaveable { mutableStateOf("") }
    var expanded by remember { mutableStateOf(expandedFolders(context)) }
    var naming by remember { mutableStateOf<Pair<String?, FolderEntity?>?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    LaunchedEffect(refreshSignal, reloads) {
        attempt { app.api.listAll<FolderEntity>() + app.api.listAll<NoteEntity>() }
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
        if (parentId != null) toggle(parentId, open = true)
        onNewNote(parentId)
    }

    val all = items.orEmpty()
    val byId = remember(all) { all.associateBy { it.id } }
    val rows =
        remember(all, expanded) {
            val children = all.groupBy { it.parentId?.takeIf { p -> byId[p] is FolderEntity } }
            val out = mutableListOf<TreeRow>()
            fun walk(parent: String?, depth: Int) {
                val kids = children[parent].orEmpty()
                val sorted =
                    kids.filter { it is FolderEntity }.sortedWith(titleOrder) + kids.filter { it !is FolderEntity }.sortedWith(titleOrder)
                for (k in sorted) {
                    out += TreeRow(k, depth)
                    if (k is FolderEntity && k.id in expanded) walk(k.id, depth + 1)
                }
            }
            walk(null, 0)
            out
        }
    val matches =
        remember(all, query) {
            val q = query.trim()
            if (q.isBlank()) emptyList()
            else all.filterIsInstance<NoteEntity>().filter { it.title.contains(q, ignoreCase = true) }.sortedWith(titleOrder)
        }

    val list = rememberLazyListState()
    LaunchedEffect(reveal, all) {
        val folder = reveal?.let { byId[it] } ?: return@LaunchedEffect
        query = ""
        generateSequence(folder) { it.parentId?.let(byId::get) }.take(DEEPEST).forEach { toggle(it.id, open = true) }
    }
    LaunchedEffect(reveal, rows) {
        val at = rows.indexOfFirst { it.item.id == reveal }
        if (at < 0) return@LaunchedEffect
        list.scrollToItem(at)
        delay(MARKED)
        onRevealed()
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
            items == null -> error?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
            else ->
                LazyColumn(
                    state = list,
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 8.dp, end = 8.dp, top = 2.dp, bottom = 104.dp),
                ) {
                    error?.let { why -> item(key = "error") { InlineNotice(why, Modifier.padding(horizontal = 8.dp)) { reloads++ } } }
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
                            val item = row.item
                            if (item is NoteEntity) {
                                NoteLine(note = item, depth = row.depth, path = "", onClick = { onOpenNote(item.id) })
                            } else if (item is FolderEntity) {
                                FolderLine(
                                    folder = item,
                                    depth = row.depth,
                                    open = item.id in expanded,
                                    marked = item.id == reveal,
                                    onToggle = { toggle(item.id) },
                                    onNewNote = { newNote(item.id) },
                                    onNewFolder = { naming = item.id to null },
                                    onRename = { naming = item.parentId to item },
                                    onMoveTop =
                                        if (item.parentId != null) {
                                            {
                                                scope.launch {
                                                    if (app.change(item.id, EntityChange(clearParent = true)) != null) reloads++
                                                }
                                            }
                                        } else null,
                                    onDelete = { scope.launch { remove(app, item.id, item.title) } },
                                )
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
                app.scope.launch {
                    val done =
                        if (renaming != null) app.change(renaming.id, EntityChange(title = name))
                        else app.editing.create(NewFolder(title = name, parentId = parentId))
                    if (done == null) return@launch
                    if (parentId != null) toggle(parentId, open = true)
                    app.touched()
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
    folder: FolderEntity,
    depth: Int,
    open: Boolean,
    marked: Boolean,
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
                .background(if (marked) colors.surfaceRaised else Color.Transparent)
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
            Icon(Icons.Default.Lock, contentDescription = "Hidden from AI", tint = colors.subtleText, modifier = Modifier.size(14.dp))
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
private fun NoteLine(note: NoteEntity, depth: Int, path: String, onClick: () -> Unit) {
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
        if (note.properties.pinned)
            Icon(Icons.Default.PushPin, contentDescription = "Pinned", tint = colors.subtleText, modifier = Modifier.size(14.dp))
        if (note.locked)
            Icon(Icons.Default.Lock, contentDescription = "Hidden from AI", tint = colors.subtleText, modifier = Modifier.size(14.dp))
    }
}

@Composable
fun NoteDetailScreen(
    noteId: String,
    isNew: Boolean,
    onBack: () -> Unit,
    onOpenId: (String) -> Unit,
    onOpenEntity: (Entity) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val edits = rememberEdits(noteId)
    val now by edits.now.collectAsState()
    val title = rememberWords(edits, TITLE)
    val body = rememberWords(edits, BODY)
    val note = now.item

    var links by remember { mutableStateOf<EntityLinks?>(null) }
    var folders by remember { mutableStateOf<List<FolderEntity>>(emptyList()) }
    var editing by rememberSaveable(noteId) { mutableStateOf(if (isNew) true else null) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var gone by remember { mutableStateOf(false) }
    var reloads by remember { mutableIntStateOf(0) }
    var showMove by remember { mutableStateOf(false) }
    var menu by remember { mutableStateOf(false) }
    val titleFocus = remember { FocusRequester() }
    val bodyFocus = remember { FocusRequester() }

    LaunchedEffect(noteId, reloads) {
        if (!now.isNew) {
            attempt { app.api.getItem(noteId) }
                .onSuccess {
                    edits.seen(it)
                    loadError = null
                }
                .onFailure { if (it is ApiException && it.code == 404) gone = true else loadError = it.userMessage() }
        }
        attempt { app.api.listAll<FolderEntity>() }.onSuccess { folders = it }
        if (!isNew) attempt { app.api.getEntityLinks(noteId) }.onSuccess { links = it }
    }
    LifecycleStartEffect(noteId) {
        if (edits.opened) reloads++
        onStopOrDispose {}
    }
    LaunchedEffect(note != null || now.unsaved) {
        if (note == null && !now.unsaved) return@LaunchedEffect
        if (editing == null) editing = now.body.isBlank()
        if (isNew || (now.title.isBlank() && now.body.isBlank())) runCatching { titleFocus.requestFocus() }
    }

    fun insert(prefix: String, suffix: String = "", lineStart: Boolean = false) {
        val text = body.text
        val sel = body.value.selection
        val atLineStart = sel.min == 0 || text[sel.min - 1] == '\n'
        val lead = if (lineStart && !atLineStart) "\n" else ""
        val chosen = text.substring(sel.min, sel.max)
        val next = text.substring(0, sel.min) + lead + prefix + chosen + suffix + text.substring(sel.max)
        val cursor = sel.min + lead.length + prefix.length + chosen.length
        body.type(TextFieldValue(next, TextRange(cursor)))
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
            val nothingYet = now.isNew && now.state == SaveState.Saved
            if ((note != null || now.unsaved) && !nothingYet) SaveIndicator(now.state, Modifier.padding(horizontal = 6.dp))
            if (note?.locked == true)
                Icon(Icons.Default.Lock, contentDescription = "Hidden from AI", tint = colors.subtleText, modifier = Modifier.size(14.dp))
            IconButton(onClick = { editing = !isEditing }) {
                Icon(
                    if (isEditing) Icons.Default.Visibility else Icons.Default.Edit,
                    contentDescription = if (isEditing) "Preview" else "Edit",
                )
            }
            IconButton(enabled = note != null && !now.isNew, onClick = { showMove = true }) {
                Icon(Icons.AutoMirrored.Filled.DriveFileMove, contentDescription = "Move to a folder")
            }
            Box {
                IconButton(enabled = note != null && !now.isNew, onClick = { menu = true }) {
                    Icon(Icons.Default.MoreVert, contentDescription = "More")
                }
                val n = note
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    if (n != null) {
                        val pinned = (n as? NoteEntity)?.with(now.properties)?.properties?.pinned ?: false
                        DropdownMenuItem(
                            text = { Text(if (pinned) "Unpin" else "Pin") },
                            leadingIcon = { Icon(Icons.Default.PushPin, null) },
                            onClick = {
                                menu = false
                                edits.edit(Edit(properties = noteChange { this.pinned = !pinned }))
                                edits.flush()
                            },
                        )
                        DropdownMenuItem(
                            text = { Text(if (n.locked) "Show to AI" else "Hide from AI") },
                            leadingIcon = { Icon(Icons.Default.Lock, null) },
                            onClick = {
                                menu = false
                                app.scope.launch { app.change(n.id, EntityChange(locked = !n.locked)) }
                            },
                        )
                        HorizontalDivider(color = colors.border)
                        DropdownMenuItem(
                            text = { Text("Delete", color = colors.rubric) },
                            onClick = {
                                menu = false
                                scope.launch { if (remove(app, n.id, title.text)) onBack() }
                            },
                        )
                    }
                }
            }
        }
        HorizontalDivider(color = colors.border)

        when {
            gone && !now.unsaved ->
                Text(
                    "This note doesn’t exist (or was deleted).",
                    style = MaterialTheme.typography.bodyMedium,
                    color = colors.mutedText,
                    modifier = Modifier.padding(24.dp),
                )
            note == null && !now.unsaved -> loadError?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
            else -> {
                SaveNotice(edits, onOpenId, Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
                Column(
                    modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    BasicTextField(
                        value = title.value,
                        onValueChange = {
                            if (isEditing && it.text.length == title.text.length + 1 && it.text.count { c -> c == '\n' } == 1)
                                runCatching { bodyFocus.requestFocus() }
                            else title.type(TextFieldValue(it.text.replace("\n", " "), it.selection, it.composition))
                        },
                        keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Next),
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
                            value = body.value,
                            onValueChange = { body.type(it) },
                            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
                            textStyle =
                                MaterialTheme.typography.bodyLarge.copy(color = MaterialTheme.colorScheme.onBackground, lineHeight = 26.sp),
                            cursorBrush = SolidColor(MaterialTheme.colorScheme.onBackground),
                            modifier = Modifier.fillMaxWidth().heightIn(min = 320.dp).focusRequester(bodyFocus),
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
                                onOpenArzaLink = onOpenId,
                                onToggleCheck = { idx -> body.type(MarkdownParser.toggleCheckLine(body.text, idx)) },
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        EntityLinksCard(links = links, onOpenEntity = onOpenEntity)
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
                                app.scope.launch {
                                    if (app.change(noteId, EntityChange(clearParent = true)) != null) app.notify("Moved to the top level")
                                }
                            }
                        }
                    }
                    items(options, key = { it.first }) { (id, path) ->
                        MoveOption(path, current == id) {
                            showMove = false
                            if (current != id) {
                                app.scope.launch { if (app.change(noteId, EntityChange(moveTo = id)) != null) app.notify("Moved to $path") }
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
