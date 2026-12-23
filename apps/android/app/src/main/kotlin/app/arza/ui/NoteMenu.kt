package app.arza.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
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
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.FileEntity
import app.arza.data.FileFolderEntity
import app.arza.data.FolderEntity
import app.arza.data.NoteEntity
import app.arza.data.noteChange
import kotlinx.coroutines.launch

fun ArzaApp.pin(note: NoteEntity) {
    val pins = !note.properties.pinned
    scope.launch {
        val now = change(note.id, EntityChange(properties = noteChange { pinned = pins })) ?: return@launch
        val reads = if (pins && !now.locked) ". An AI you connect reads pinned notes first." else ""
        notify((if (pins) "Pinned to the top" else "Unpinned") + reads)
    }
}

private fun into(folder: String?) = if (folder == null) EntityChange(clearParent = true) else EntityChange(moveTo = folder)

fun ArzaApp.moveInto(item: Entity, folder: String?, name: String) {
    val from = item.parentId
    if (from == folder || item.id == folder) return
    scope.launch {
        change(item.id, into(folder)) ?: return@launch
        notify(if (folder == null) "Moved out of its folder" else "Moved to $name", "Undo") { change(item.id, into(from)) }
    }
}

fun ArzaApp.hide(item: Entity) = scope.launch { change(item.id, EntityChange(locked = !item.locked)) }

@Composable
fun MenuScope.HideOrDelete(item: Entity, words: String = "Hide from AI", onGone: () -> Unit = {}) {
    val app = LocalContext.current.arza
    Item(if (item.locked) "Show to AI" else words, Lucide.Bot) { app.hide(item) }
    Rule()
    Item("Delete", Lucide.Trash2, danger = true) { app.scope.launch { if (remove(app, item.id, item.title)) onGone() } }
}

@Composable
fun MenuScope.NoteItems(item: Entity, onMove: () -> Unit, onGone: () -> Unit = {}) {
    val app = LocalContext.current.arza
    if (item is NoteEntity) Item(if (item.properties.pinned) "Unpin" else "Pin to the top", Lucide.Pin) { app.pin(item) }
    Item("Move to…", Lucide.FolderInput, onClick = onMove)
    HideOrDelete(item, if (item is FolderEntity) "Hide folder from AI" else "Hide from AI", onGone)
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Held(
    onClick: () -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    menu: @Composable MenuScope.() -> Unit,
    content: @Composable BoxScope.() -> Unit,
) {
    var open by remember { mutableStateOf(false) }
    val haptics = LocalHapticFeedback.current
    Box(
        modifier.combinedClickable(
            onLongClickLabel = "More for $label",
            onLongClick = {
                haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                open = true
            },
            onClick = onClick,
        )
    ) {
        content()
        Menu(open, onClose = { open = false }, menu)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MoveSheet(item: Entity, folders: List<Entity>, onClose: () -> Unit) {
    val ofFiles = item is FileEntity || item is FileFolderEntity
    val app = LocalContext.current.arza
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    val places = remember(folders, item) { foldersToMoveTo(folders, item) }

    fun choose(folder: String?, name: String) {
        app.moveInto(item, folder, name)
        scope.launch { state.hide() }.invokeOnCompletion { onClose() }
    }

    val tint = typeColor(item.type)
    BottomSheet(onClose, state) {
        LazyColumn(contentPadding = PaddingValues(start = 12.dp, end = 12.dp, bottom = 20.dp)) {
            item {
                Text(
                    "Move to",
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.padding(horizontal = 8.dp).padding(bottom = 8.dp).semantics { heading() },
                )
            }
            if (item.parentId != null)
                item {
                    PlaceRow(
                        if (ofFiles) Lucide.FolderOpen else Lucide.NotebookPen,
                        if (ofFiles) "Files, in no folder" else "No folder",
                        tint,
                    ) {
                        choose(null, "")
                    }
                }
            else if (places.isEmpty())
                item {
                    Text(
                        "No folders yet",
                        style = MaterialTheme.typography.bodyMedium,
                        color = LocalArzaColors.current.mutedText,
                        modifier = Modifier.padding(8.dp),
                    )
                }
            items(places, key = { it.first }) { (id, path) ->
                PlaceRow(Lucide.Folder, path, tint) { choose(id, path.substringAfterLast(" / ")) }
            }
        }
    }
}

@Composable
private fun PlaceRow(icon: ImageVector, label: String, tint: Color, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onClick).heightIn(min = 52.dp).padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, tint = tint, modifier = Modifier.padding(end = 14.dp).size(20.dp))
        Text(label, style = MaterialTheme.typography.bodyLarge)
    }
}
