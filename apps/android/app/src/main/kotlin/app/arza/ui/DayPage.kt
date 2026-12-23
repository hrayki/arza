package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.Entity
import app.arza.data.NewTask
import app.arza.data.PhotoItem
import app.arza.data.TitleEntity
import app.arza.data.guessed
import app.arza.data.holding
import java.time.LocalDate
import java.time.ZoneId

@Composable
fun DayPage(
    day: LocalDate,
    today: LocalDate,
    shown: Boolean,
    onSheet: (Sheet) -> Unit,
    onAdd: (NewTask) -> Unit,
    onOpen: (Entity) -> Unit,
    onPhotos: (List<PhotoItem>, Int) -> Unit,
) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.day(day))
    val now by answer.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val foldersNow by rememberAnswer(app.questions.folders).now.collectAsState()
    val minute = rememberNow()
    val zone = ZoneId.systemDefault()
    val data = remember(now.value, pending) { now.value?.holding(guessed(pending)) }
    val lines = remember(data, minute, zone) { data?.let { linesOf(it.schedule, zone, day, minute) } }
    val past = day < today
    val list = rememberLazyListState()
    if (shown) ToTop { list.animateScrollToItem(0) }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize().imePadding(), contentPadding = pagePadding(0)) {
            top {
                Column {
                    ZoneNotice()
                    OutOfDate(answer, now)
                }
            }
            if (data == null || lines == null) {
                item(key = "waiting") { NotYet(answer, now) }
                return@LazyColumn
            }
            val beside = data.photos.isNotEmpty() || data.notes.isNotEmpty() || data.finished.isNotEmpty()
            items(lines, key = { "line ${it.key}" }) { DayLine(it, onSheet = onSheet, onTick = app::complete) }
            if (lines.isEmpty() && (!past || !beside))
                item(key = "nothing") { Said("", if (past) "Nothing was planned." else "Nothing planned.") }
            if (!past)
                item(key = "add") {
                    val name = dayName(day).let { if (it.startsWith("To")) it.lowercase() else it }
                    QuickAddField(day, "Add to $name, like “Call Anna at 15:00”", onAdd, Modifier.padding(top = 8.dp))
                }
            if (data.done.isNotEmpty()) {
                item(key = "done") { SectionTitle("Also done", Modifier.padding(top = 20.dp), note = plural(data.done.size, "task")) }
                items(data.done, key = { "done ${it.id}" }) {
                    DayLine(Line(it.id, it, "", state = LineState.Over), onSheet = onSheet, onTick = app::complete)
                }
            }
            if (data.photos.isNotEmpty())
                item(key = "photos") {
                    val note = if (data.photos.size > 1) counted(data.photos.size) else ""
                    SectionTitle("Photos", Modifier.padding(top = 20.dp), note = note)
                    PhotoStrip(data.photos) { onPhotos(data.photos, it) }
                }
            if (data.finished.isNotEmpty())
                item(key = "finished") {
                    SectionTitle("Finished", Modifier.padding(top = 20.dp))
                    Finished(data.finished, onOpen)
                }
            if (data.notes.isNotEmpty()) {
                item(key = "notes") { SectionTitle("Notes begun", Modifier.padding(top = 20.dp)) }
                items(data.notes, key = { "note ${it.note.id}" }) { card ->
                    NoteLine(card, foldersNow.value.orEmpty(), onOpen = { onOpen(card.note) })
                }
            }
        }
    }
}

@Composable
private fun Finished(items: List<Entity>, onOpen: (Entity) -> Unit) {
    items.filterIsInstance<ArticleEntity>().forEach { LinkedRow(it, "Article") { onOpen(it) } }
    val titles = items.filterIsInstance<TitleEntity>().filter { it !is ArticleEntity }
    if (titles.isEmpty()) return
    FlowRow(
        Modifier.fillMaxWidth().padding(top = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        for (title in titles) {
            Column(Modifier.width(96.dp).clip(RowShape).clickable { onOpen(title) }, verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Poster(title)
                Text(title.title, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}
