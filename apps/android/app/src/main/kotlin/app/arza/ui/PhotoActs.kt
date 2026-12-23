package app.arza.ui

import android.content.Context
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.FileKind
import app.arza.data.LiveTopic
import app.arza.data.NewFileFolder
import app.arza.data.PhotoItem
import app.arza.data.Wanted
import app.arza.data.attempt
import app.arza.data.fileChange
import app.arza.data.isGone
import app.arza.data.userMessage
import java.io.File
import kotlinx.coroutines.launch

private class Each(val done: List<PhotoItem>, val gone: List<PhotoItem>, val failed: Pair<PhotoItem, Throwable>?)

private suspend fun each(photos: List<PhotoItem>, act: suspend (PhotoItem) -> Unit): Each {
    val done = mutableListOf<PhotoItem>()
    val gone = mutableListOf<PhotoItem>()
    for (photo in photos) {
        val why = attempt { act(photo) }.exceptionOrNull()
        when {
            why == null -> done += photo
            why.isGone -> gone += photo
            else -> return Each(done, gone, photo to why)
        }
    }
    return Each(done, gone, null)
}

private fun ArzaApp.sayGone(photos: List<PhotoItem>) =
    notify(if (photos.size == 1) "“${photos[0].title}” isn't here any more" else "${plural(photos.size, "photo")} aren't here any more")

suspend fun ArzaApp.favourite(photos: List<PhotoItem>, on: Boolean): Boolean {
    val all = each(photos.filter { it.favourite != on }) { changed(it.id, EntityChange(properties = fileChange { favourite = on })) }
    if (all.gone.isNotEmpty()) answers.changed(LiveTopic.File)
    val (_, why) = all.failed ?: return true.also { if (all.gone.isNotEmpty()) sayGone(all.gone) }
    notify(why.userMessage())
    return false
}

suspend fun ArzaApp.moveToAlbum(
    photos: List<PhotoItem>,
    folder: String,
    name: String,
    root: String,
    onPut: (PhotoItem) -> Unit,
): Boolean {
    val all = each(photos.filter { (it.albumId ?: root) != folder }) { changed(it.id, EntityChange(moveTo = folder)) }
    val moved = all.done
    moved.forEach { onPut(it.copy(albumId = folder)) }
    val failed = all.failed?.let { (photo, why) -> "“${photo.title}” wasn't moved: ${why.userMessage()}" }
    if (moved.isEmpty() && failed != null) notify(failed)
    if (moved.isEmpty() && failed == null && all.gone.isNotEmpty()) sayGone(all.gone)
    if (moved.isNotEmpty())
        notify(
            listOfNotNull(if (moved.size == 1) "Moved to $name" else "Moved ${counted(moved.size)} to $name", failed).joinToString(". "),
            "Undo",
        ) {
            val back = each(moved) { changed(it.id, EntityChange(moveTo = it.albumId ?: root)) }
            back.done.forEach(onPut)
            back.failed?.let { (_, why) -> notify(why.userMessage()) }
            answers.changed(LiveTopic.File)
        }
    answers.changed(LiveTopic.File)
    return all.failed == null
}

suspend fun ArzaApp.deletePhotos(photos: List<PhotoItem>, onPut: (PhotoItem) -> Unit = {}): List<PhotoItem> {
    if (photos.size == 1) return photos.filter { remove(this, it.id, it.title) { onPut(it) } }
    val all = each(photos) { api.deleteEntity(it.id) }
    answers.changed(LiveTopic.File)
    suspend fun restore(left: List<PhotoItem>) {
        val back = each(left) { api.restoreDeleted(it.id) }
        if (back.gone.isNotEmpty() && back.failed == null) sayGone(back.gone)
        back.failed?.let { (first, why) ->
            val rest = left.dropWhile { it.id != first.id }
            failed("${plural(rest.size, "photo")} not restored: ${why.userMessage()}") { restore(rest) }
        }
        if (back.done.isNotEmpty()) answers.changed(LiveTopic.File)
    }
    val failed = all.failed?.let { (photo, why) -> "“${photo.title}” wasn't deleted: ${why.userMessage()}" }
    if (all.done.isNotEmpty())
        notify(listOfNotNull("Deleted ${plural(all.done.size, "photo")}", failed).joinToString(". "), "Undo") { restore(all.done) }
    else if (failed != null) notify(failed) else sayGone(all.gone)
    return all.done + all.gone
}

suspend fun ArzaApp.sharePhotos(context: Context, photos: List<PhotoItem>) {
    val files = fetched.files(photos.map { Wanted(it.id, it.version.orEmpty(), it.title) })
    val kinds = photos.map { it.kind }.toSet()
    fetched.share(
        context,
        files,
        if (kinds == setOf(FileKind.Image)) "image/*" else if (kinds == setOf(FileKind.Video)) "video/*" else "*/*",
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AlbumSheet(photos: List<PhotoItem>, onClose: () -> Unit, onPut: (PhotoItem) -> Unit = {}, onMoved: () -> Unit = {}) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.albums)
    val now by answer.now.collectAsState()
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var naming by rememberSaveable { mutableStateOf(false) }
    val root = now.value?.rootId.orEmpty()
    val here = photos.map { it.albumId ?: root }.toSet().singleOrNull()

    fun move(folder: String, name: String) {
        app.scope.launch { if (app.moveToAlbum(photos, folder, name, root, onPut)) onMoved() }
    }

    fun hide() {
        scope.launch { state.hide() }.invokeOnCompletion { onClose() }
    }

    fun choose(folder: String, name: String) {
        move(folder, name)
        hide()
    }
    BottomSheet(onClose, state) {
        LazyColumn(contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp)) {
            item(key = "title") { SheetHeading("Move to an album") }
            val albums = now.value?.albums ?: return@LazyColumn item(key = "waiting") { NotYet(answer, now) }
            items(albums.filter { it.id != here }, key = { it.id }) { album ->
                Row(
                    Modifier.fillMaxWidth().clip(RowShape).clickable { choose(album.id, album.title) }.heightIn(min = 60.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    AlbumPicture(album.coverId, album.coverVersion, Modifier.size(44.dp), RowShape)
                    Text(album.title.ifBlank { "Untitled" }, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
                    Text(counted(album.count), style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                }
            }
            item(key = "others") {
                FlowRow(Modifier.padding(top = 10.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlineButton({ naming = true }) {
                        ButtonIcon(Lucide.FolderPlus)
                        Text("New album")
                    }
                    if (here != root) QuietButton({ choose(root, "no album") }) { Text("Out of its album") }
                }
            }
        }
    }
    if (naming) NewAlbumDialog({ naming = false }, then = { move(it.id, it.title) }) { hide() }
}

@Composable
fun NewAlbumDialog(onClose: () -> Unit, inside: String? = null, then: (Entity) -> Unit = {}, onMade: (Entity) -> Unit) {
    val app = LocalContext.current.arza
    val now by rememberAnswer(app.questions.albums).now.collectAsState()
    MakeDialog(
        "New album",
        "",
        "Create",
        onClose,
        { name ->
            val root =
                now.value?.rootId ?: attempt { app.api.listPhotos(limit = 1).rootId }.onFailure { app.notify(it.userMessage()) }.getOrNull()
            root?.let { app.editing.create(NewFileFolder(title = name, parentId = inside ?: it))?.also(then) }
        },
        onMade,
    )
}

@Composable
fun AlbumPicture(cover: String?, version: String?, modifier: Modifier, shape: Shape = CardShape) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    Box(modifier.clip(shape)) {
        Picture(cover?.let { app.api.thumbUrl(it, version) }, Modifier.fillMaxSize()) {
            Box(Modifier.fillMaxSize().background(colors.muted), contentAlignment = Alignment.Center) {
                Icon(Lucide.Images, null, tint = colors.mutedText, modifier = Modifier.fillMaxSize(0.25f))
            }
        }
    }
}
