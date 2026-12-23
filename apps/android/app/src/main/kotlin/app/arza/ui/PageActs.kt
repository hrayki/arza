package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import app.arza.data.TitleKind
import java.time.LocalDate

const val NEW_NOTE = "note"
const val NEW_TASK = "task"
const val NEW_EVENT = "event"
const val UPLOAD_FILES = "upload"
const val UPLOAD_PHOTOS = "photos"
const val ADD_TITLE = "title"
const val SAVE_ARTICLE = "article"

class PageAct(val key: String, val label: String, val icon: ImageVector, val color: Color, val run: () -> Unit)

class PageActs {
    private val offered = mutableMapOf<String, () -> List<PageAct>>()

    fun of(page: String): List<PageAct> = offered[page]?.invoke().orEmpty()

    fun offer(page: String, acts: () -> List<PageAct>): () -> Unit {
        offered[page] = acts
        return { offered.remove(page, acts) }
    }
}

val LocalPageActs = staticCompositionLocalOf { PageActs() }

val LocalPageKey = staticCompositionLocalOf { "" }

@Composable
fun Adds(vararg acts: PageAct) {
    val shelf = LocalPageActs.current
    val page = LocalPageKey.current
    val latest by rememberUpdatedState(acts.toList())
    DisposableEffect(shelf, page) {
        val withdraw = shelf.offer(page) { latest }
        onDispose { withdraw() }
    }
}

@Composable
fun waysToAdd(
    onNote: () -> Unit,
    onTask: () -> Unit,
    onSheet: (Sheet) -> Unit,
    onPickFiles: () -> Unit,
    onPickPhotos: () -> Unit,
): List<PageAct> {
    val colors = LocalArzaColors.current
    return listOf(
        PageAct(NEW_NOTE, "New note", Lucide.SquarePen, colors.tyrian, onNote),
        PageAct(NEW_TASK, "New task", Lucide.CircleCheckBig, colors.azurite, onTask),
        PageAct(NEW_EVENT, "New event", Lucide.CalendarPlus, colors.azurite) {
            onSheet(Sheet.Event(EventTarget(blank = EventForm.blank(LocalDate.now()))))
        },
        PageAct(UPLOAD_FILES, "Upload files", Lucide.Upload, colors.ochre, onPickFiles),
        PageAct(UPLOAD_PHOTOS, "Upload photos", Lucide.Images, colors.sap, onPickPhotos),
        PageAct(ADD_TITLE, "Add a movie, show, book…", Lucide.Clapperboard, colors.indigo) { onSheet(Sheet.LookUp(TitleKind.Movie)) },
        PageAct(SAVE_ARTICLE, "Save an article", Lucide.Newspaper, colors.slate) { onSheet(Sheet.LookUp(TitleKind.Article)) },
    )
}

@Composable
fun AddSheet(place: String, own: List<PageAct>, ways: List<PageAct>, onDone: (PageAct) -> Unit) {
    val others = ways.filter { way -> own.none { it.key == way.key } }
    val colors = LocalArzaColors.current
    Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 12.dp).padding(bottom = 20.dp)) {
        Text(
            if (own.isEmpty()) "Add" else "Add to $place",
            style = MaterialTheme.typography.titleLarge,
            modifier = Modifier.padding(horizontal = 8.dp).padding(bottom = 8.dp).semantics { heading() },
        )
        own.forEach { ActRow(it, onDone) }
        if (own.isNotEmpty()) {
            HorizontalDivider(Modifier.padding(top = 8.dp), color = colors.border)
            Text(
                "Or anything else",
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
                modifier = Modifier.padding(start = 8.dp, top = 12.dp, bottom = 4.dp),
            )
        }
        others.forEach { ActRow(it, onDone) }
    }
}

@Composable
private fun ActRow(act: PageAct, onDone: (PageAct) -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RowShape).clickable { onDone(act) }.heightIn(min = 52.dp).padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(act.icon, null, tint = act.color, modifier = Modifier.size(22.dp))
        Text(act.label, style = MaterialTheme.typography.bodyLarge)
    }
}
