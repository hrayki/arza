package app.arza.ui

import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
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
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Edits
import app.arza.data.Entity
import app.arza.data.FileEntity
import app.arza.data.FileFolderEntity
import app.arza.data.FileKind
import app.arza.data.Unreadable
import app.arza.data.attempt
import app.arza.data.userMessage
import kotlinx.coroutines.launch

private enum class Doing {
    Saving,
    Opening,
    Sharing,
}

@Composable
fun FileScreen(
    id: String,
    onBack: () -> Unit,
    onSearch: () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
    onGo: (Place) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val answer = rememberAnswer(app.questions.item(id))
    val there by answer.now.collectAsState()
    LaunchedEffect(there.value) { there.value?.let(edits::seen) }
    val folders by rememberAnswer(app.questions.fileFolders).now.collectAsState()
    val file = now.item as? FileEntity
    val gone = there.problem?.gone == true || (now.item != null && file == null)
    var doing by remember { mutableStateOf<Doing?>(null) }
    var naming by rememberSaveable { mutableStateOf(false) }
    var moving by rememberSaveable { mutableStateOf(false) }
    val menus = FileMenus(onRename = { naming = true }, onMove = { moving = true }, onNewFolder = {})

    fun act(what: Doing, work: suspend () -> Unit) {
        doing = what
        val run = if (what == Doing.Saving) app.scope else scope
        run.launch {
            attempt { work() }
                .onFailure {
                    app.notify(if (it is Unreadable) "${it.message}." else "“${file?.title}” couldn't be fetched: ${it.userMessage()}")
                }
            doing = null
        }
    }

    Column(Modifier.fillMaxSize().imePadding(), horizontalAlignment = Alignment.CenterHorizontally) {
        ThingBar(onBack) {
            if (file != null && !gone) {
                val mime = file.metadata.mime.orEmpty()
                val version = "${file.version}"
                SaveIndicator(now.state, Modifier.padding(end = 4.dp), quiet = true)
                Working(doing, Doing.Saving, Lucide.Download, "Save to this phone") { act(Doing.Saving) { app.saveToPhone(context, file) } }
                Working(doing, Doing.Opening, Lucide.ExternalLink, "Open in another app") {
                    act(Doing.Opening) { app.fetched.open(context, app.fetched.file(id, version, file.title), mime) }
                }
                Working(doing, Doing.Sharing, Lucide.Share2, "Share") {
                    act(Doing.Sharing) { app.fetched.share(context, listOf(app.fetched.file(id, version, file.title)), mime) }
                }
                MoreMenu("More") { FileItems(file, menus, onGone = onBack) }
            }
            BarIcon(Lucide.Search, "Search or add", onClick = onSearch)
        }
        when {
            gone -> Missing("file", Place.Files, onGo)
            file == null -> NotYet(answer, there)
            else ->
                FilePage(file, edits, folders.value.orEmpty(), { OutOfDate(answer, there) }, onOpen, onOpenId) {
                    act(Doing.Opening) {
                        app.fetched.open(context, app.fetched.file(id, "${file.version}", file.title), file.metadata.mime.orEmpty())
                    }
                }
        }
    }
    if (file != null && naming) RenameDialog(file, "Rename file") { naming = false }
    if (file != null && moving) MoveSheet(file, folders.value.orEmpty()) { moving = false }
}

suspend fun ArzaApp.saveToPhone(context: Context, file: FileEntity) =
    saveToPhone(context, file.id, "${file.version}", file.title, file.metadata.mime.orEmpty())

suspend fun ArzaApp.saveToPhone(context: Context, id: String, version: String, name: String, mime: String) {
    val saved = fetched.save(fetched.file(id, version, name), name, mime)
    notify("Saved “$name” to Downloads", "Open") {
        attempt { fetched.openSaved(context, saved, mime) }.onFailure { notify("${it.userMessage()}.") }
    }
}

@Composable
private fun Working(doing: Doing?, own: Doing, icon: ImageVector, label: String, onClick: () -> Unit) {
    if (doing != own) return BarIcon(icon, label, enabled = doing == null, onClick = onClick)
    Box(Modifier.size(48.dp).semantics { contentDescription = label }, contentAlignment = Alignment.Center) {
        CircularProgressIndicator(Modifier.size(18.dp), color = LocalArzaColors.current.mutedText, strokeWidth = 2.dp)
    }
}

@Composable
private fun factsOf(file: FileEntity): String {
    val zone = rememberOwnersZone()
    val m = file.metadata
    val taken = momentIn(m.takenAt, zone)
    val size = if (m.kind != FileKind.Audio && (m.width ?: 0) > 0) "${m.width} × ${m.height}" else null
    return listOfNotNull(
            kindOf(file),
            sizeOf(file),
            size,
            m.pages?.let { plural(it, "page") },
            m.duration?.let(::formatDuration),
            if (taken != null) "taken ${momentInWords(taken)}" else momentIn(file.createdAt)?.let { "added ${fullDay(it.toLocalDate())}" },
        )
        .joinToString(" · ")
}

@Composable
private fun FilePage(
    file: FileEntity,
    edits: Edits,
    folders: List<FileFolderEntity>,
    notice: @Composable () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
    onElsewhere: () -> Unit,
) {
    val app = LocalContext.current.arza
    val muted = LocalArzaColors.current.mutedText
    val small = MaterialTheme.typography.bodySmall
    val links by rememberAnswer(app.questions.links(file.id)).now.collectAsState()
    var linking by rememberSaveable { mutableStateOf(false) }
    val list = rememberLazyListState()
    val viewer = rememberViewer(file, list, onElsewhere)
    val folder = folders.firstOrNull { it.id == file.parentId }
    LazyColumn(
        Modifier.widthIn(max = if (viewer.wide) Dp.Unspecified else PageWidth).fillMaxSize(),
        list,
        contentPadding = pagePadding(10),
    ) {
        top { notice() }
        item(key = "head") {
            Column(Modifier.padding(bottom = 16.dp)) {
                SaveNotice(edits, onOpenId)
                TitleField(edits, MaterialTheme.typography.headlineSmall)
                Text(factsOf(file), style = small, color = muted, modifier = Modifier.padding(top = 2.dp))
                if (folder != null)
                    Row(
                        Modifier.clip(RowShape)
                            .clickable(onClickLabel = "open the folder") { onOpen(folder) }
                            .heightIn(min = 40.dp)
                            .padding(end = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Icon(Lucide.Folder, null, tint = muted, modifier = Modifier.size(14.dp))
                        Text(folder.title, style = small, color = muted)
                    }
                if (!file.metadata.indexed)
                    Row(
                        Modifier.padding(top = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        CircularProgressIndicator(Modifier.size(14.dp), color = muted, strokeWidth = 1.5.dp)
                        Text("Arza is reading it, so you can find it by what it says.", style = small, color = muted)
                    }
            }
        }
        viewer.draw(this)
        linked(links.value, file.id, onOpen) { linking = true }
    }
    if (linking) LinkSheet(file.id) { linking = false }
}
