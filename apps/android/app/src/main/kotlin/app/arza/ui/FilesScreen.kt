package app.arza.ui

import android.content.Context
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.FileEntity
import app.arza.data.FileFolderEntity
import app.arza.data.FileKind
import app.arza.data.FileSort
import app.arza.data.MOST_FOUND
import app.arza.data.NewFileFolder
import app.arza.data.picture
import app.arza.upload.Upload
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val SETTLES = 250L
private const val SHORTEST = 2
private val TILE = 140.dp
private val CELL = 160.dp

private fun settings(context: Context) = context.getSharedPreferences("library", Context.MODE_PRIVATE)

private val kinds =
    listOf(
        null to "All",
        FileKind.Image to "Photos",
        FileKind.Pdf to "PDFs",
        FileKind.Document to "Documents",
        FileKind.Text to "Text",
        FileKind.Video to "Videos",
        FileKind.Audio to "Audio",
        FileKind.Other to "Other",
    )

private val sorts = listOf(FileSort.Newest to "Newest first", FileSort.Name to "Name", FileSort.Largest to "Largest first")

private val ending = Regex("""\.([a-z0-9]{1,5})$""", RegexOption.IGNORE_CASE)

fun kindOf(file: FileEntity): String =
    ending.find(file.title)?.groupValues?.get(1)?.uppercase()
        ?: when (file.metadata.kind) {
            FileKind.Image -> "Photo"
            FileKind.Pdf -> "PDF"
            FileKind.Document -> "Document"
            FileKind.Text -> "Text"
            FileKind.Video -> "Video"
            FileKind.Audio -> "Audio"
            FileKind.Other,
            null -> "File"
        }

fun sizeOf(file: FileEntity): String? = file.metadata.size?.takeIf { it > 0 }?.let(::formatBytes)

private class Look(val asGrid: Boolean, val sort: FileSort)

@Composable
fun FilesScreen(folder: String?, onFolder: (String) -> Unit, onUp: (parent: String?) -> Unit, onOpen: (Entity) -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    val foldersAnswer = rememberAnswer(app.questions.fileFolders)
    val foldersNow by foldersAnswer.now.collectAsState()
    val folders = foldersNow.value.orEmpty()
    val here = folders.firstOrNull { it.id == folder }
    var naming by rememberSaveable { mutableStateOf<String?>(null) }
    var making by rememberSaveable { mutableStateOf<String?>(null) }
    var moving by rememberSaveable { mutableStateOf<String?>(null) }
    var picked by remember { mutableStateOf<Entity?>(null) }
    val pick =
        rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) {
            app.uploads.add(it, toPhotos = false, folder = folder)
        }

    fun upload() = pick.launch(arrayOf("*/*"))
    Adds(
        PageAct(UPLOAD_FILES, "Upload files", Lucide.Upload, colors.ochre, ::upload),
        PageAct("folder", "New folder", Lucide.FolderPlus, colors.ochre) { making = folder ?: TOP },
    )

    val menus =
        FileMenus(
            onRename = {
                picked = it
                naming = it.id
            },
            onMove = {
                picked = it
                moving = it.id
            },
            onNewFolder = { making = it.id },
        )
    if (folder != null && here == null && foldersNow.sure)
        return Column(Modifier.padding(horizontal = PageMargin)) {
            FolderHead(null, emptyList<FileFolderEntity>(), gone = true, { onUp(null) }, onOpen = {}) {}
            Teach("This folder no longer exists", "What was in it was deleted along with it.") {
                OutlineButton({ onUp(null) }) { Text("All files") }
            }
        }
    Contents(folder, here, folders, menus, { NotYet(foldersAnswer, foldersNow) }, ::upload, onFolder, { onUp(here?.parentId) }, onOpen)

    making?.let { parent ->
        NameDialog(
            "New folder",
            "",
            "Create",
            { making = null },
            { name ->
                making = null
                app.scope.launch { app.editing.create(NewFileFolder(title = name, parentId = parent.takeIf { it != TOP })) }
            },
        )
    }
    naming?.let {
        WithItem(it, picked, folders, { naming = null }) { item ->
            RenameDialog(item, if (item is FileEntity) "Rename file" else "Rename folder") { naming = null }
        }
    }
    moving?.let { WithItem(it, picked, folders, { moving = null }) { item -> MoveSheet(item, folders) { moving = null } } }
}

private const val TOP = "top"

@Composable
private fun WithItem(id: String, picked: Entity?, folders: List<Entity>, onNone: () -> Unit, content: @Composable (Entity) -> Unit) {
    val app = LocalContext.current.arza
    val own = picked?.takeIf { it.id == id } ?: folders.firstOrNull { it.id == id }
    val now by rememberAnswer(app.questions.item(id), asks = own == null).now.collectAsState()
    val item = own ?: now.value
    if (item != null) content(item)
    else
        now.problem?.let { problem ->
            LaunchedEffect(problem) {
                app.notify("It can't be loaded: ${problem.why}.")
                onNone()
            }
        }
}

class FileMenus(val onRename: (Entity) -> Unit, val onMove: (Entity) -> Unit, val onNewFolder: (Entity) -> Unit)

@Composable
fun MenuScope.FileItems(file: FileEntity, menus: FileMenus, onGone: () -> Unit = {}) {
    Item("Rename", Lucide.PenLine) { menus.onRename(file) }
    Item("Move to…", Lucide.FolderInput) { menus.onMove(file) }
    HideOrDelete(file, onGone = onGone)
}

@Composable
fun MenuScope.FolderItems(folder: FileFolderEntity, menus: FileMenus, onGone: () -> Unit = {}) {
    val app = LocalContext.current.arza
    val own = folder.metadata.builtin == null
    Item("New folder inside", Lucide.FolderPlus) { menus.onNewFolder(folder) }
    if (!own) return Item(if (folder.locked) "Show to AI" else "Hide folder from AI", Lucide.Bot) { app.hide(folder) }
    Item("Rename", Lucide.PenLine) { menus.onRename(folder) }
    Item("Move to…", Lucide.FolderInput) { menus.onMove(folder) }
    HideOrDelete(folder, "Hide folder from AI", onGone)
}

@Composable
private fun Contents(
    folder: String?,
    here: FileFolderEntity?,
    folders: List<FileFolderEntity>,
    menus: FileMenus,
    noFolders: @Composable () -> Unit,
    onUpload: () -> Unit,
    onFolder: (String) -> Unit,
    onUp: () -> Unit,
    onOpen: (Entity) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    var words by rememberSaveable { mutableStateOf("") }
    var kind by rememberSaveable { mutableStateOf<FileKind?>(null) }
    var look by remember {
        val kept = settings(context)
        val sort = FileSort.entries.find { it.value == kept.getString("sort.files", null) } ?: FileSort.Newest
        mutableStateOf(Look(kept.getBoolean("files.grid", false), sort))
    }

    fun keep(next: Look) {
        look = next
        settings(context).edit {
            putBoolean("files.grid", next.asGrid)
            putString("sort.files", next.sort.value)
        }
    }
    val asked = words.trim()
    var looked by rememberSaveable { mutableStateOf("") }
    LaunchedEffect(asked) {
        if (asked.length >= SHORTEST) delay(SETTLES)
        looked = asked.takeIf { it.length >= SHORTEST }.orEmpty()
    }
    val finding = looked.isNotEmpty()
    val browsing = !finding && kind == null
    val pages = remember(folder, kind, look.sort) { app.questions.files(folder, kind, look.sort) }
    val answer = rememberAnswer(pages.question, asks = !finding)
    val now by answer.now.collectAsState()
    val foundAnswer = rememberAnswer(app.questions.foundFiles(looked, kind), asks = finding)
    val found by foundAnswer.now.collectAsState()
    val inside by rememberAnswer(app.questions.foldersIn(folder), asks = browsing).now.collectAsState()
    val filesIn = remember(inside.value) { inside.value?.associate { it.id to it.files } }
    val within =
        remember(folders, folder) {
            val known = folders.mapTo(hashSetOf()) { it.id }
            folders.filter { if (folder == null) it.parentId !in known else it.parentId == folder }.sortedWith(byTitle)
        }
    val files = if (finding) found.value else now.value?.items
    val total = if (finding) files?.size else now.value?.total
    val grid = rememberLazyGridState()
    ToTop { grid.animateScrollToItem(0) }
    if (!finding) LoadMore(pages, answer) { grid.layoutInfo.let { it.totalItemsCount - (it.visibleItemsInfo.lastOrNull()?.index ?: 0) } }

    LazyVerticalGrid(
        GridCells.Adaptive(if (look.asGrid) TILE else CELL),
        Modifier.fillMaxSize().imePadding(),
        grid,
        contentPadding = pagePadding(6),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        fun whole(key: String, content: @Composable () -> Unit) = item(key = key, span = { GridItemSpan(maxLineSpan) }) { content() }
        if (folder != null)
            whole("head") {
                FolderHead(here, pathTo(folders, here?.parentId), gone = false, onUp, onOpen = { onFolder(it.id) }) {
                    if (here != null) FolderItems(here, menus, onGone = onUp)
                }
            }
        else top {}
        whole("find") {
            FindField(words, { words = it }, "Find a file, or words inside", Modifier.padding(top = if (folder == null) 4.dp else 0.dp))
        }
        whole("tools") {
            PageTools(
                Modifier.bleed(PageMargin).padding(top = 6.dp),
                right = {
                    if (!finding) SortBy(sorts, look.sort) { keep(Look(look.asGrid, it)) }
                    BarIcon(if (look.asGrid) Lucide.List else Lucide.LayoutGrid, if (look.asGrid) "Show as a list" else "Show as a grid") {
                        keep(Look(!look.asGrid, look.sort))
                    }
                },
            ) {
                FilterChips(kinds.map { (id, label) -> Chip(id, label) }, kind, { kind = it })
            }
        }
        if (finding) whole("old") { OutOfDate(foundAnswer, found) } else whole("old") { OutOfDate(answer, now) }
        if (browsing) {
            items(within, key = { "folder ${it.id}" }, span = { GridItemSpan(maxOf(1, maxLineSpan / 2)) }) { one ->
                val count = filesIn?.get(one.id)?.plus(folders.count { it.parentId == one.id })?.takeIf { it > 0 }
                FolderCell(one, Modifier.padding(vertical = 4.dp), count, menu = { FolderItems(one, menus) }) { onFolder(one.id) }
            }
            if (folders.isEmpty() && files != null) whole("no folders") { noFolders() }
        }
        if (files == null || total == null)
            return@LazyVerticalGrid whole("waiting") { if (finding) NotYet(foundAnswer, found) else NotYet(answer, now) }
        if (total == 0) {
            when {
                finding -> whole("none") { Quiet("No file is called that, or says “$looked”.") }
                kind != null -> whole("none") { Quiet("No files of this kind.") }
                within.isEmpty() || (folder == null && filesIn != null && within.all { filesIn[it.id] == 0 }) ->
                    whole("empty") {
                        Teach(
                            if (folder == null) "No files yet" else "Nothing in this folder yet",
                            "Upload photos, PDFs and documents. Arza reads the words in documents and pictures, so you can find a file by what it says.",
                        ) {
                            TeachButton(Lucide.Upload, "Upload files", onUpload)
                        }
                    }
            }
            return@LazyVerticalGrid
        }
        whole("count") {
            Text(
                if (finding && total == MOST_FOUND) "The $MOST_FOUND best matches" else plural(total, "file"),
                style = MaterialTheme.typography.bodySmall,
                color = LocalArzaColors.current.mutedText,
                modifier = Modifier.padding(top = 16.dp, bottom = 6.dp),
            )
        }
        items(
            files,
            key = { "file ${it.id}" },
            span = { if (look.asGrid) GridItemSpan(1) else GridItemSpan(maxLineSpan) },
            contentType = { look.asGrid },
        ) { file ->
            val place = if (browsing) null else pathTo(folders, file.parentId).lastOrNull()?.title
            if (look.asGrid) FileTile(file, menus) { onOpen(file) } else FileRow(file, place, menus) { onOpen(file) }
        }
        if (!finding) item(key = "rest", span = { GridItemSpan(maxLineSpan) }) { NoMore(pages, answer, now) }
    }
}

@Composable
private fun FileFace(file: FileEntity, modifier: Modifier, icon: Dp) {
    val app = LocalContext.current.arza
    val kind = file.metadata.kind ?: FileKind.Other
    Box(modifier) {
        Picture(app.api.thumbUrl(file.id, file.picture).takeIf { file.metadata.thumb != null }, Modifier.fillMaxSize()) {
            val color = fileColor(kind)
            Box(
                Modifier.fillMaxSize().background(color.copy(alpha = 0.12f).compositeOver(LocalArzaColors.current.muted)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(fileIcon(kind), null, tint = color, modifier = Modifier.size(icon))
            }
        }
    }
}

@Composable
private fun Reading() =
    CircularProgressIndicator(
        Modifier.size(12.dp).semantics { contentDescription = "Reading the file" },
        color = LocalArzaColors.current.mutedText,
        strokeWidth = 1.5.dp,
    )

@Composable
private fun FileRow(file: FileEntity, place: String?, menus: FileMenus, onOpen: () -> Unit) {
    val muted = LocalArzaColors.current.mutedText
    val facts = listOfNotNull(kindOf(file), sizeOf(file), moment(file.createdAt), place).filter { it.isNotEmpty() }
    Row(verticalAlignment = Alignment.CenterVertically) {
        Row(
            Modifier.weight(1f).clip(RowShape).clickable(onClick = onOpen).heightIn(min = 60.dp).padding(vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            FileFace(file, Modifier.size(44.dp).clip(RowShape), 20.dp)
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        file.title.ifBlank { "Untitled" },
                        style = MaterialTheme.typography.bodyMedium,
                        maxLines = nameLines(),
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (file.locked) SmallMark(Lucide.Lock, "Hidden from AI")
                    if (!file.metadata.indexed) Reading()
                }
                Text(facts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = muted)
                file.snippet
                    ?.let(::snippetText)
                    ?.takeIf { it.isNotEmpty() }
                    ?.let {
                        Text(it, style = MaterialTheme.typography.bodySmall, color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
            }
        }
        MoreMenu("More for ${file.title}", Modifier.offset(x = 12.dp)) { FileItems(file, menus) }
    }
}

@Composable
private fun FileTile(file: FileEntity, menus: FileMenus, onOpen: () -> Unit) {
    val muted = LocalArzaColors.current.mutedText
    Column(Modifier.clip(CardShape).clickable(onClick = onOpen).padding(bottom = 10.dp)) {
        Box {
            FileFace(file, Modifier.fillMaxWidth().aspectRatio(1f).clip(CardShape).edged(CardShape), 34.dp)
            file.metadata.duration?.let {
                Text(
                    formatDuration(it),
                    style = MaterialTheme.typography.labelSmall,
                    color = Color.White,
                    modifier =
                        Modifier.align(Alignment.BottomEnd)
                            .padding(8.dp)
                            .clip(PictureShape)
                            .background(Color.Black.copy(alpha = 0.7f))
                            .padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }
        }
        Row {
            Column(Modifier.weight(1f).padding(top = 6.dp)) {
                Text(
                    file.title.ifBlank { "Untitled" },
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = nameLines(),
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    listOfNotNull(kindOf(file), sizeOf(file)).joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = muted,
                )
            }
            Box(Modifier.offset(x = 10.dp)) { MoreMenu("More for ${file.title}") { FileItems(file, menus) } }
        }
    }
}
