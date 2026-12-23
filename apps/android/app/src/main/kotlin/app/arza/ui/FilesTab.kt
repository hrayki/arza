package app.arza.ui

import androidx.activity.compose.rememberLauncherForActivityResult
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
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.FileEntity
import app.arza.data.NewFileFolder
import app.arza.data.attempt
import app.arza.data.userMessage
import coil3.compose.AsyncImage
import kotlinx.coroutines.launch

@Composable
fun FilesTab(folder: String?, onFolder: (String) -> Unit, onUp: (parent: String?) -> Unit, onOpenFile: (String) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val pages = remember(folder) { app.questions.files(folder) }
    val answer = rememberAnswer(pages.question)
    val now by answer.now.collectAsState()
    val foldersAnswer = rememberAnswer(app.questions.fileFolders)
    val foldersNow by foldersAnswer.now.collectAsState()
    val fileFolders = foldersNow.value
    val here = fileFolders?.firstOrNull { it.id == folder }
    val childFolders =
        remember(fileFolders, folder) {
            val known = fileFolders.orEmpty().mapTo(hashSetOf()) { it.id }
            fileFolders
                .orEmpty()
                .filter { if (folder == null) it.parentId !in known else it.parentId == folder }
                .sortedWith { a, b -> naturalCompare(a.title, b.title) }
        }
    var naming by remember { mutableStateOf(false) }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LoadMore(list, pages, answer)

    val pickFile =
        rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) {
            app.uploads.add(it, toPhotos = false, folder = folder)
        }

    fun upload() = pickFile.launch(arrayOf("*/*"))

    Adds(
        PageAct(UPLOAD_FILES, "Upload files", Lucide.Upload, colors.ochre, ::upload),
        PageAct("folder", "New folder", Lucide.FolderPlus, colors.ochre) { naming = true },
    )

    LazyColumn(
        state = list,
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        item(key = "files-toolbar") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (folder != null) {
                    BackIcon({ onUp(here?.parentId) }, "Up")
                }
                Text(
                    if (folder == null) "All files" else here?.title?.ifBlank { "Untitled" }.orEmpty(),
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.weight(1f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }

        if (fileFolders == null) {
            item(key = "waiting") { NotYet(foldersAnswer, foldersNow) }
            return@LazyColumn
        }
        val files = now.value
        if (files == null) {
            item(key = "waiting") { NotYet(answer, now) }
            return@LazyColumn
        }
        if (folder != null && here == null) {
            item(key = "gone") {
                Teach(
                    "This folder no longer exists",
                    "What was in it was deleted along with it.",
                    action = { OutlineButton(onClick = { onUp(null) }) { Text("All files") } },
                )
            }
            return@LazyColumn
        }
        if (now.problem != null) item(key = "old") { OutOfDate(answer, now) }
        val rows = files.items
        val total = files.total
        if (childFolders.isNotEmpty()) {
            item(key = "hdr-folders") { SectionTitle("Folders") }
            items(childFolders, key = { "fld-${it.id}" }) { child ->
                ArzaCard(
                    onClick = { onFolder(child.id) },
                    padding = PaddingValues(horizontal = 14.dp, vertical = 12.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        Box(
                            modifier = Modifier.size(36.dp).clip(RowShape).background(colors.ochre.copy(alpha = 0.14f)),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(Lucide.Folder, null, tint = colors.ochre, modifier = Modifier.size(20.dp))
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                child.title,
                                style = MaterialTheme.typography.bodyLarge,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (child.metadata.builtin != null) {
                                Text("Built-in", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                            }
                        }
                    }
                }
            }
        }

        if (rows.isNotEmpty()) {
            item(key = "hdr-files") { SectionTitle("Files", note = counted(total)) }
            items(rows, key = { it.id }) { f ->
                val mime = f.metadata.mime.orEmpty()
                val isImg = mime.startsWith("image/")
                ArzaCard(onClick = { onOpenFile(f.id) }, padding = PaddingValues(horizontal = 12.dp, vertical = 10.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        if (isImg) {
                            AsyncImage(
                                model = app.api.thumbUrl(f.id, f.version.toString()),
                                contentDescription = f.title,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.size(42.dp).clip(PictureShape),
                            )
                        } else {
                            Box(
                                modifier =
                                    Modifier.size(42.dp)
                                        .clip(PictureShape)
                                        .background(colors.muted)
                                        .border(1.dp, colors.border, PictureShape),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    Lucide.File,
                                    null,
                                    tint = colors.slate,
                                    modifier = Modifier.size(20.dp),
                                )
                            }
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                f.title,
                                style = MaterialTheme.typography.bodyMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            val details =
                                listOfNotNull(
                                    fileType(f.title, mime).ifEmpty { null },
                                    f.metadata.size?.takeIf { it > 0 }?.let(::formatBytes),
                                    moment(f.updatedAt).takeIf { it.isNotBlank() },
                                )
                            Text(
                                details.joinToString(" · "),
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.mutedText,
                            )
                        }
                        if (f.locked) {
                            Icon(
                                Lucide.Lock,
                                contentDescription = "Hidden from AI",
                                tint = colors.mutedText,
                                modifier = Modifier.size(16.dp),
                            )
                        }
                    }
                }
            }
        }

        if (childFolders.isEmpty() && rows.isEmpty()) {
            item(key = "empty-files") {
                Teach(
                    if (folder == null) "No files yet" else "This folder is empty",
                    "Upload anything from your phone.",
                    action = { TeachButton(Lucide.Upload, "Upload files", ::upload) },
                )
            }
        }
    }

    if (naming) {
        NameDialog(
            title = "New folder",
            initial = "",
            action = "Create",
            onDismiss = { naming = false },
            onDone = { name ->
                naming = false
                app.scope.launch { app.editing.create(NewFileFolder(title = name, parentId = folder)) }
            },
        )
    }
}

@Composable
fun FileDetailSheet(
    fileId: String,
    onClose: () -> Unit,
    onOpenEntity: (Entity) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    val answer = rememberAnswer(app.questions.item(fileId))
    val now by answer.now.collectAsState()
    val links by rememberAnswer(app.questions.links(fileId)).now.collectAsState()
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    val f = now.value as? FileEntity
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (f == null) {
            NotYet(answer, now, gone = "This file no longer exists.")
            return@Column
        }
        val mime = f.metadata.mime.orEmpty()
        val isImg = mime.startsWith("image/")
        Text(f.title, style = MaterialTheme.typography.titleLarge)
        Text(
            listOfNotNull(fileType(f.title, mime).ifEmpty { null }, f.metadata.size?.takeIf { it > 0 }?.let(::formatBytes))
                .joinToString(" · "),
            style = MaterialTheme.typography.bodySmall,
            color = colors.mutedText,
        )
        if (isImg) {
            AsyncImage(
                model = app.api.previewUrl(f.id, f.version.toString()),
                contentDescription = f.title,
                contentScale = ContentScale.Fit,
                modifier = Modifier.fillMaxWidth().height(220.dp).clip(RoundedCornerShape(12.dp)).background(colors.muted),
            )
        }
        if (error.isNotBlank()) {
            Text(error, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            MainButton(
                enabled = !busy,
                modifier = Modifier.weight(1f),
                onClick = {
                    busy = true
                    error = ""
                    scope.launch {
                        attempt {
                            downloadAndShareFile(context, app, f.id, f.title, mime, f.version.toString(), viewOnly = true)
                        }
                            .onFailure { error = it.userMessage() }
                        busy = false
                    }
                },
            ) {
                Icon(Lucide.ExternalLink, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Open")
            }
            OutlineButton(
                enabled = !busy,
                modifier = Modifier.weight(1f),
                onClick = {
                    busy = true
                    error = ""
                    scope.launch {
                        attempt {
                            downloadAndShareFile(context, app, f.id, f.title, mime, f.version.toString(), viewOnly = false)
                        }
                            .onFailure { error = it.userMessage() }
                        busy = false
                    }
                },
            ) {
                Icon(Lucide.Share2, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Share")
            }
            OutlineButton(
                enabled = !busy,
                onClick = {
                    busy = true
                    scope.launch {
                        if (remove(app, f.id, f.title)) onClose()
                        busy = false
                    }
                },
            ) {
                Icon(Lucide.Trash2, contentDescription = "Delete", tint = colors.rubric, modifier = Modifier.size(18.dp))
            }
        }
        EntityLinksCard(links = links.value, onOpenEntity = onOpenEntity)
    }
}
