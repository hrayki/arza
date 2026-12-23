package app.arza.ui

import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.EntityType
import app.arza.data.FolderEntity
import app.arza.data.NewFolder
import app.arza.data.NoteCard
import app.arza.data.NoteEntity
import app.arza.data.attempt
import app.arza.data.userMessage
import coil3.compose.AsyncImage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val SETTLES = 200L
private const val MOST_FOUND = 40
private const val INDENT = 16

private fun settings(context: Context) = context.getSharedPreferences("notes", Context.MODE_PRIVATE)

private data class Naming(val renames: Entity? = null, val parent: String? = null)

@Composable
fun NotesScreen(
    at: Screen.Notes,
    onTurn: (Screen.Notes) -> Unit,
    onShow: (Screen) -> Unit,
    onUp: () -> Unit,
    onNewNote: (parent: String?) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    val foldersNow by rememberAnswer(app.questions.folders).now.collectAsState()
    val folders = foldersNow.value.orEmpty()
    var naming by remember { mutableStateOf<Naming?>(null) }
    var moving by remember { mutableStateOf<Entity?>(null) }
    var unfolded by remember { mutableStateOf(settings(context).getStringSet("expanded", emptySet()).orEmpty()) }

    fun unfold(id: String, open: Boolean) {
        unfolded = if (open) unfolded + id else unfolded - id
        settings(context).edit { putStringSet("expanded", unfolded) }
    }

    Adds(
        PageAct(NEW_NOTE, "New note", Lucide.SquarePen, colors.tyrian) { onNewNote(at.folder) },
        PageAct("folder", "New folder", Lucide.FolderPlus, colors.tyrian) { naming = Naming(parent = at.folder) },
    )
    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
        if (at.folder == null)
            PageTabs(
                listOf(false to "Recent", true to "Folders"),
                at.folders,
                { onTurn(Screen.Notes(folders = it)) },
                Modifier.padding(top = 4.dp),
            )
        if (at.folders && at.folder == null)
            Tree(
                folders,
                unfolded,
                onUnfold = ::unfold,
                onOpen = { onShow(if (it is FolderEntity) Screen.Notes(folder = it.id) else Screen.Note(it.id)) },
                onNewNote = {
                    unfold(it, true)
                    onNewNote(it)
                },
                onNewFolder = { naming = Naming(parent = it) },
                onRename = { naming = Naming(renames = it) },
                onMove = { moving = it },
            )
        else
            Recent(
                at.folder,
                folders,
                loaded = foldersNow.value != null,
                onOpen = { onShow(if (it is FolderEntity) Screen.Notes(folder = it.id) else Screen.Note(it.id)) },
                onUp = onUp,
                onWrite = { onNewNote(at.folder) },
                onRename = { naming = Naming(renames = it) },
                onMove = { moving = it },
            )
    }

    moving?.let { item -> MoveSheet(item, folders) { moving = null } }
    naming?.let { (renames, parent) ->
        NameDialog(
            title = if (renames is FolderEntity) "Rename folder" else if (renames != null) "Rename note" else "New folder",
            initial = renames?.title.orEmpty(),
            action = if (renames != null) "Rename" else "Create",
            onDismiss = { naming = null },
            onDone = { name ->
                naming = null
                app.scope.launch {
                    if (renames != null) app.change(renames.id, EntityChange(title = name))
                    else app.editing.create(NewFolder(title = name, parentId = parent))
                }
                if (parent != null) unfold(parent, true)
            },
        )
    }
}

@Composable
private fun Recent(
    folder: String?,
    folders: List<FolderEntity>,
    loaded: Boolean,
    onOpen: (Entity) -> Unit,
    onUp: () -> Unit,
    onWrite: () -> Unit,
    onRename: (Entity) -> Unit,
    onMove: (Entity) -> Unit,
) {
    val app = LocalContext.current.arza
    val pages = remember(folder) { app.questions.noteCards(folder) }
    val answer = rememberAnswer(pages.question)
    val now by answer.now.collectAsState()
    val here = folder?.let { id -> folders.firstOrNull { it.id == id } }
    val inside =
        remember(folders, folder) { if (folder == null) emptyList() else folders.filter { it.parentId == folder }.sortedWith(byTitle) }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LoadMore(list, pages, answer)
    val cards = now.value?.items
    LazyColumn(
        state = list,
        modifier = Modifier.widthIn(max = PageWidth).fillMaxSize(),
        contentPadding = pagePadding(if (folder == null) 14 else 4),
    ) {
        if (folder != null)
            item(key = "head") {
                FolderHead(here, pathTo(folders, here?.parentId), gone = loaded && here == null, onUp, onOpen) {
                    if (here != null) {
                        Item("Rename", Lucide.PenLine) { onRename(here) }
                        NoteItems(here, onMove = { onMove(here) }, onGone = onUp)
                    }
                }
            }
        item(key = "write") { Blank(here?.title, onWrite) }
        if (now.problem != null) item(key = "old") { OutOfDate(answer, now) }
        if (inside.isNotEmpty())
            item(key = "folders") {
                Column(Modifier.padding(bottom = 12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    for (pair in inside.chunked(2)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            for (one in pair) FolderCell(one, Modifier.weight(1f), onOpen = { onOpen(one) }, onMove = { onMove(one) })
                            if (pair.size == 1) Spacer(Modifier.weight(1f))
                        }
                    }
                }
            }
        if (cards == null) item(key = "waiting") { NotYet(answer, now) }
        if (cards?.isEmpty() == true)
            item(key = "none") {
                Said(
                    "",
                    if (folder != null) "Nothing written here yet."
                    else "Plans, lists, meeting notes, journal pages. The first one starts above.",
                )
            }
        items(cards.orEmpty(), key = { it.note.id }) { card ->
            NoteLine(card, folders, inFolder = folder, onMove = { onMove(card.note) }, onOpen = { onOpen(card.note) })
        }
    }
}

@Composable
private fun FolderHead(
    here: FolderEntity?,
    above: List<FolderEntity>,
    gone: Boolean,
    onUp: () -> Unit,
    onOpen: (Entity) -> Unit,
    menu: @Composable MenuScope.() -> Unit,
) {
    val colors = LocalArzaColors.current
    Column(Modifier.padding(bottom = 14.dp)) {
        if (above.isNotEmpty())
            FlowRow(Modifier.padding(start = 36.dp), itemVerticalAlignment = Alignment.Bottom) {
                above.forEachIndexed { at, folder ->
                    if (at > 0)
                        Icon(
                            Lucide.ChevronRight,
                            null,
                            tint = colors.mutedText,
                            modifier = Modifier.padding(end = 6.dp, bottom = 3.dp).size(14.dp),
                        )
                    Text(
                        folder.title.ifBlank { "Untitled" },
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        modifier =
                            Modifier.clip(RowShape)
                                .clickable { onOpen(folder) }
                                .heightIn(min = 48.dp)
                                .wrapContentHeight(Alignment.Bottom)
                                .padding(end = 6.dp),
                    )
                }
            }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.bleedStart()) { BackIcon(onUp, "Up") }
            Text(
                if (gone) "This folder is gone" else here?.title?.ifBlank { "Untitled" }.orEmpty(),
                style = MaterialTheme.typography.headlineSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f).semantics { heading() },
            )
            if (here?.locked == true) Mark(Lucide.Lock, "Hidden from AI")
            if (here != null) MoreMenu("More for ${here.title}", items = menu)
        }
        HorizontalDivider(color = colors.border)
    }
}

private fun Modifier.bleedStart() = width(36.dp)

@Composable
private fun Mark(icon: ImageVector, says: String) =
    Icon(icon, contentDescription = says, tint = LocalArzaColors.current.mutedText, modifier = Modifier.size(14.dp))

@Composable
private fun Blank(folder: String?, onWrite: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        Modifier.padding(bottom = 12.dp)
            .fillMaxWidth()
            .clip(CardShape)
            .background(colors.card)
            .border(1.dp, colors.border, CardShape)
            .clickable(onClick = onWrite)
            .heightIn(min = 56.dp)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(Lucide.PenLine, null, tint = colors.mutedText, modifier = Modifier.size(19.dp))
        Text(
            if (folder.isNullOrBlank()) "Write something…" else "Write in $folder…",
            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Normal),
            color = colors.mutedText,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun FolderCell(folder: FolderEntity, modifier: Modifier, onOpen: () -> Unit, onMove: () -> Unit) {
    val colors = LocalArzaColors.current
    Held(
        onOpen,
        folder.title,
        modifier.clip(CardShape).background(colors.card).border(1.dp, colors.border, CardShape),
        menu = { NoteItems(folder, onMove) },
    ) {
        Row(
            Modifier.heightIn(min = 52.dp).padding(start = 12.dp, end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Icon(Lucide.Folder, null, tint = colors.tyrian, modifier = Modifier.size(19.dp))
            Text(
                folder.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.labelLarge,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if (folder.locked) Mark(Lucide.Lock, "Hidden from AI")
        }
    }
}

@Composable
fun NoteLine(card: NoteCard, folders: List<FolderEntity>, inFolder: String? = null, onMove: (() -> Unit)? = null, onOpen: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val note = card.note
    val words = card.words.orEmpty().replace('\n', ' ')
    val folder = if (inFolder == null) folders.firstOrNull { it.id == note.parentId }?.title else null
    val row: @Composable () -> Unit = {
        Column {
            Row(Modifier.padding(vertical = 12.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Column(Modifier.weight(1f)) {
                    Text(
                        note.title.ifBlank { "Untitled" },
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = nameLines(),
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (words.isNotEmpty())
                        Text(
                            words,
                            style = MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.Normal),
                            color = colors.mutedText,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    Row(
                        Modifier.fillMaxWidth().padding(top = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        val small = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal)
                        Row(
                            Modifier.weight(1f),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            if (note.properties.pinned) Mark(Lucide.Pin, "Pinned")
                            if (note.locked) Mark(Lucide.Lock, "Hidden from AI")
                            if (folder != null) {
                                Icon(Lucide.Folder, null, tint = colors.mutedText, modifier = Modifier.size(13.dp))
                                Text(
                                    folder.ifBlank { "Untitled" },
                                    style = small,
                                    color = colors.mutedText,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                            }
                        }
                        Text(moment(note.updatedAt), style = small, color = colors.mutedText)
                    }
                }
                card.picture?.let {
                    AsyncImage(
                        model = app.api.thumbUrl(it.id, it.version.toString()),
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.padding(top = 4.dp).size(68.dp).clip(RowShape).background(colors.muted),
                    )
                }
            }
            HorizontalDivider(color = colors.border)
        }
    }
    if (onMove == null) Box(Modifier.fillMaxWidth().clickable(onClick = onOpen)) { row() }
    else Held(onOpen, note.title.ifBlank { "Untitled" }, Modifier.fillMaxWidth(), menu = { NoteItems(note, onMove) }) { row() }
}

@Composable
private fun Tree(
    folders: List<FolderEntity>,
    unfolded: Set<String>,
    onUnfold: (String, Boolean) -> Unit,
    onOpen: (Entity) -> Unit,
    onNewNote: (String) -> Unit,
    onNewFolder: (String) -> Unit,
    onRename: (Entity) -> Unit,
    onMove: (Entity) -> Unit,
) {
    val app = LocalContext.current.arza
    val top = rememberAnswer(app.questions.notesDirectlyIn(null))
    val topNow by top.now.collectAsState()
    val inside = remember { mutableStateMapOf<String, List<NoteEntity>>() }
    for (folder in folders) if (folder.id in unfolded)
        key(folder.id) {
            val now by rememberAnswer(app.questions.notesDirectlyIn(folder.id)).now.collectAsState()
            LaunchedEffect(now.value) { now.value?.let { inside[folder.id] = it } }
        }
    val branches = remember(folders, unfolded, topNow.value, inside.toMap()) { treeOf(folders, unfolded, topNow.value.orEmpty(), inside) }
    var words by rememberSaveable { mutableStateOf("") }
    var found by remember { mutableStateOf<List<Entity>?>(null) }
    var problem by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(words, folders) {
        val asked = words.trim()
        problem = null
        if (asked.isEmpty()) {
            found = null
            return@LaunchedEffect
        }
        delay(SETTLES)
        val named = folders.filter { it.title.contains(asked, ignoreCase = true) }.sortedWith(byTitle)
        attempt { app.api.searchEntities(q = asked, type = listOf(EntityType.Note), limit = MOST_FOUND) }
            .onSuccess { found = named + it }
            .onFailure {
                found = named
                problem = it.userMessage()
            }
    }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize().imePadding(), contentPadding = pagePadding(14)) {
        item(key = "find") { FindField(words, { words = it }, "Find a folder or note", Modifier.fillMaxWidth().padding(bottom = 8.dp)) }
        val shown = found
        if (words.isNotBlank()) {
            problem?.let { item(key = "problem") { InlineNotice("$it.") } }
            if (shown?.isEmpty() == true && problem == null) item(key = "nothing") { Quiet("Nothing by that name.") }
            items(shown.orEmpty(), key = { "found ${it.id}" }) { item -> FoundRow(item, pathName(folders, item.parentId)) { onOpen(item) } }
            return@LazyColumn
        }
        if (topNow.problem != null) item(key = "old") { OutOfDate(top, topNow) }
        if (topNow.value == null) item(key = "waiting") { NotYet(top, topNow) }
        else if (branches.isEmpty()) item(key = "none") { Quiet("Folders and notes show here.") }
        items(branches, key = { it.item.id }) { branch ->
            val item = branch.item
            TreeRow(branch, open = item.id in unfolded, onUnfold = { onUnfold(item.id, item.id !in unfolded) }, onOpen = { onOpen(item) }) {
                if (item is FolderEntity) {
                    Item("New note", Lucide.SquarePen) { onNewNote(item.id) }
                    Item("New folder", Lucide.FolderPlus) { onNewFolder(item.id) }
                }
                Item("Rename", Lucide.PenLine) { onRename(item) }
                NoteItems(item, onMove = { onMove(item) })
            }
        }
    }
}

@Composable
private fun TreeRow(branch: Branch, open: Boolean, onUnfold: () -> Unit, onOpen: () -> Unit, menu: @Composable MenuScope.() -> Unit) {
    val colors = LocalArzaColors.current
    val item = branch.item
    val folder = item is FolderEntity
    val name = item.title.ifBlank { "Untitled" }
    Row(
        Modifier.fillMaxWidth().padding(start = (branch.depth * INDENT).dp).heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (folder)
            IconButton(onClick = onUnfold, modifier = Modifier.width(36.dp)) {
                Icon(
                    if (open) Lucide.ChevronDown else Lucide.ChevronRight,
                    contentDescription = if (open) "Fold $name" else "Unfold $name",
                    tint = colors.mutedText,
                    modifier = Modifier.size(17.dp),
                )
            }
        else Spacer(Modifier.width(36.dp))
        Row(
            Modifier.weight(1f).clip(RowShape).clickable(onClick = onOpen).heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                if (!folder) Lucide.FileText else if (open) Lucide.FolderOpen else Lucide.Folder,
                null,
                tint = if (folder) colors.tyrian else colors.mutedText,
                modifier = Modifier.size(18.dp),
            )
            Text(
                name,
                style = MaterialTheme.typography.bodyMedium,
                color = if (item.title.isBlank()) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                maxLines = nameLines(),
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if ((item as? NoteEntity)?.properties?.pinned == true) Mark(Lucide.Pin, "Pinned")
            if (item.locked) Mark(Lucide.Lock, "Hidden from AI")
        }
        MoreMenu("More for $name", items = menu)
    }
}

@Composable
private fun FoundRow(item: Entity, path: String, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        Modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onOpen).heightIn(min = 52.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        val folder = item is FolderEntity
        Icon(
            if (folder) Lucide.Folder else Lucide.FileText,
            null,
            tint = if (folder) colors.tyrian else colors.mutedText,
            modifier = Modifier.size(18.dp),
        )
        Column {
            Text(
                item.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.bodyMedium,
                maxLines = nameLines(),
                overflow = TextOverflow.Ellipsis,
            )
            if (path.isNotEmpty())
                Text(
                    path,
                    style = MaterialTheme.typography.labelMedium,
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
        }
    }
}
