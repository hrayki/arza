package app.arza.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Direction
import app.arza.data.Entity
import app.arza.data.EntityLinks
import app.arza.data.LinkEntitiesRequest
import app.arza.data.LinkedItem
import app.arza.data.LiveEvent
import app.arza.data.NoteEntity
import app.arza.data.SaveState
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.data.with
import app.arza.page.Crumb
import app.arza.page.FromPage
import app.arza.page.LinkRow
import app.arza.page.PageMark
import app.arza.page.Part
import app.arza.page.ToPage
import app.arza.page.openOutside
import kotlinx.coroutines.launch

fun hex(color: Color) = "#%06x".format(color.toArgb() and 0xFFFFFF)

private fun rowOf(item: Entity, about: String, own: Boolean, tint: (Entity) -> Color) =
    LinkRow(item.id, item.title.ifBlank { "Untitled" }, about, typeIcon(item.type).name, hex(tint(item)), own)

fun EntityLinks.rows(tint: (Entity) -> Color): Pair<List<LinkRow>, List<LinkRow>> =
    relations.map { rowOf(it.item, it.label ?: typeName(it.item.type), true, tint) } to
        backlinks.map { rowOf(it, typeName(it.type), false, tint) }

private fun LinkedItem.between(id: String) = if (direction == Direction.In) item.id to id else id to item.id

suspend fun unlink(app: ArzaApp, id: String, linked: LinkedItem) {
    val (source, target) = linked.between(id)
    val again = { app.answers.changed(LiveEvent(id = id)) }
    attempt { app.api.unlinkEntities(source, target) }
        .onSuccess {
            again()
            app.notify("Unlinked", "Undo") {
                attempt { app.api.linkEntities(LinkEntitiesRequest(label = linked.label, sourceId = source, targetId = target)) }
                    .onFailure { app.notify(it.userMessage()) }
                again()
            }
        }
        .onFailure { app.notify(it.userMessage()) }
}

@Composable
fun NoteScreen(
    id: String,
    isNew: Boolean,
    onBack: () -> Unit,
    onSearch: () -> Unit,
    onOpenId: (String) -> Unit,
    onOpenFolder: (String) -> Unit,
    onGo: (Place) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val haptics = LocalHapticFeedback.current
    val tints = typeColors()
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val note = (now.item as? NoteEntity)?.with(now.properties)
    val answer = rememberAnswer(app.questions.item(id), asks = !now.isNew)
    val there by answer.now.collectAsState()
    val foldersNow by rememberAnswer(app.questions.folders).now.collectAsState()
    val folders = foldersNow.value.orEmpty()
    val linksNow by rememberAnswer(app.questions.links(id), asks = !now.isNew).now.collectAsState()
    val links = linksNow.value
    var moving by remember { mutableStateOf(false) }
    var linking by remember { mutableStateOf(false) }
    LaunchedEffect(there.value) { there.value?.let(edits::seen) }

    val session =
        rememberPageSession(edits, article = false) { message ->
            when (message) {
                is FromPage.OpenItem -> onOpenId(message.id)
                is FromPage.OpenFolder -> onOpenFolder(message.id)
                is FromPage.OpenAddress -> openOutside(context, app, message.address)
                is FromPage.Link -> linking = true
                is FromPage.Unlink ->
                    links?.relations?.firstOrNull { it.item.id == message.id }?.let { app.scope.launch { unlink(app, id, it) } }
                FromPage.Ticked -> haptics.performHapticFeedback(HapticFeedbackType.ToggleOn)
                else -> {}
            }
        }

    val gone = there.problem?.gone == true && !now.unsaved
    val ready = note != null || now.unsaved
    Column(Modifier.fillMaxSize()) {
        ThingBar(onBack) {
            val nothingYet = now.isNew && now.state == SaveState.Saved
            if (ready && !nothingYet && !gone) SaveIndicator(now.state, Modifier.padding(end = 4.dp))
            if (note != null && !now.isNew && !gone) MoreMenu("More") { NoteItems(note, onMove = { moving = true }, onGone = onBack) }
            BarIcon(Lucide.Search, "Search or add", onClick = onSearch)
        }
        SaveNotice(edits, onOpenId, Modifier.padding(horizontal = PageMargin, vertical = 8.dp))
        when {
            gone -> Missing("note", Place.Notes, onGo)
            !ready -> NotYet(answer, there)
            !app.pages.works -> NoEditor()
            else -> {
                val path = pathTo(folders, note?.parentId)
                val marks =
                    listOfNotNull(
                        PageMark("Pin", "Pinned").takeIf { note?.properties?.pinned == true },
                        PageMark("Lock", "Hidden from AI").takeIf { note?.locked == true },
                    )
                val focus by rememberSaveable { mutableStateOf(if (!isNew) null else if (now.title.isBlank()) Part.Title else Part.Body) }
                PageHost(
                    session,
                    focus,
                    article = null,
                    aboutKey = listOf(path, marks, links, tints(null)),
                    about = { doc ->
                        val (linked, mentions) = links?.rows { tints(it.type) } ?: (emptyList<LinkRow>() to emptyList())
                        ToPage.About(
                            doc,
                            folders = path.map { Crumb(it.id, it.title.ifBlank { "Untitled" }) },
                            marks = marks,
                            linked = linked,
                            mentions = mentions,
                        )
                    },
                )
            }
        }
    }
    if (moving && note != null) MoveSheet(note, folders) { moving = false }
    if (linking) LinkSheet(id) { linking = false }
}
