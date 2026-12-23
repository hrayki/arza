package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.Entity
import app.arza.data.FileKind
import app.arza.data.Home
import app.arza.data.NewTask
import app.arza.data.PhotoItem
import app.arza.data.TaskEntity
import app.arza.data.TitleStatus
import app.arza.data.UpNextItem
import app.arza.data.after
import app.arza.data.finished
import coil3.compose.AsyncImage
import java.time.ZoneId

private const val MOST_LINES = 20
private const val MOST_OVERDUE = 5
private const val MOST_AT_FIRST = 2

private fun Home.toReadNow(): List<ArticleEntity> =
    toRead
        .filterNot { it.finished() }
        .sortedWith(compareBy<ArticleEntity> { it.properties.status != TitleStatus.InProgress }.thenByDescending { it.id })

@Composable
fun HomeScreen(
    onGo: (Screen) -> Unit,
    onOpen: (Entity) -> Unit,
    onSheet: (Sheet) -> Unit,
    onPhotos: (List<PhotoItem>, Int) -> Unit,
    onAdded: (NewTask, TaskEntity) -> Unit,
    onWriteNote: () -> Unit,
    onUpload: () -> Unit,
) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.home)
    val now by answer.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val minute = rememberNow()
    val today = rememberToday()
    val here = ZoneId.systemDefault()
    val home = remember(now.value, pending, here) { now.value?.after(pending)?.copy(timeZone = here.id) }
    val plan = remember(home, minute) { home?.let { dayPlan(it, minute) } }
    val upNext = steady(home?.upNext.orEmpty().filterNot { it.item.finished() }) { it.item.id }
    val day = plan?.day ?: today
    val elsewhere = now.value?.let { it.date != day.toString() || it.timeZone != here.id } == true
    LaunchedEffect(elsewhere, minute) { if (elsewhere && now.problem == null) answer.refresh() }

    fun add(task: NewTask) = app.add(task) { made -> if (made.properties.dueDate != day.toString()) onAdded(task, made) }

    var allLines by rememberSaveable { mutableStateOf(false) }
    val todo = remember { mutableSetOf<String>() }
    plan?.lines?.filter { it.item is TaskEntity && it.state != LineState.Over }?.mapTo(todo) { it.key }
    var allOverdue by rememberSaveable { mutableStateOf(false) }

    val list = key(day) { rememberLazyListState() }
    ToTop { list.animateScrollToItem(0) }

    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        LazyColumn(
            state = list,
            modifier = Modifier.widthIn(max = 640.dp).fillMaxSize().imePadding(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 32.dp),
        ) {
            if (home != null && home.empty && home.schedule.isEmpty()) {
                welcome(day, ::add, onWriteNote, onUpload, onSheet, onGo)
                return@LazyColumn
            }
            item(key = "masthead") {
                Masthead(weekday(day), fullDay(day)) {
                    val quiet = LocalArzaColors.current.mutedText
                    QuietButton({ onGo(Screen.Calendar()) }, color = quiet) { Text("Calendar") }
                    QuietButton({ onGo(Screen.Calendar(CalendarView.Tasks)) }, Modifier.offset(x = 12.dp), color = quiet) { Text("Tasks") }
                }
            }
            if (home == null || plan == null) {
                item(key = "waiting") { NotYet(answer, now) }
                return@LazyColumn
            }
            item(key = "zone") { ZoneNotice() }
            if (now.problem != null) item(key = "old") { OutOfDate(answer, now) }

            day(plan, allLines, todo, onAll = { allLines = true }, onSheet = onSheet, onTick = app::complete)
            item(key = "add") { QuickAddField(plan.day, "Add to today, like “Call Anna at 15:00”", ::add, Modifier.padding(top = 8.dp)) }
            overdue(plan, allOverdue, onAll = { allOverdue = true }, onSheet = onSheet, onTick = app::complete, onGo = onGo) {
                app.move(it, plan.day)
            }
            coming(plan.coming, onSheet, onGo)
            if (upNext.isNotEmpty()) {
                item(key = "up-next") { HomeTitle("Up next") { onGo(Screen.Media()) } }
                items(upNext, key = { "up ${it.item.id}" }) { UpNextLine(it) { onOpen(it.item) } }
            }
            val toRead = home.toReadNow()
            if (toRead.isNotEmpty()) {
                item(key = "to-read") { HomeTitle("To read") { onGo(Screen.Articles()) } }
                items(toRead, key = { "read ${it.id}" }) { article ->
                    ArticleLine(article, onOpen = { onGo(Screen.Read(article.id)) }) { app.finish(article) }
                }
            }
            if (home.notes.isNotEmpty()) {
                item(key = "notes") { HomeTitle("Notes") { onGo(Screen.Notes()) } }
                items(home.notes, key = { "note ${it.id}" }) {
                    ItemLine(typeIcon(it.type), typeColor(it.type), it.title, it.updatedAt) { onOpen(it) }
                }
            }
            if (home.files.isNotEmpty()) {
                item(key = "files") { HomeTitle("Files") { onGo(Screen.Files()) } }
                items(home.files, key = { "file ${it.id}" }) {
                    val kind = it.metadata.kind ?: FileKind.Other
                    ItemLine(fileIcon(kind), fileColor(kind), it.title, it.createdAt) { onOpen(it) }
                }
            }
            if (home.onThisDay.isNotEmpty()) {
                item(key = "on-this-day") {
                    HomeTitle("On this day") { onGo(Screen.Photos()) }
                    PhotosOfThisDay(home.onThisDay, plan.day.year, onPhotos)
                }
            }
        }
    }
}

@Composable
fun Masthead(title: String, beside: String = "", actions: @Composable RowScope.() -> Unit = {}) {
    val colors = LocalArzaColors.current
    Column(Modifier.padding(bottom = 8.dp)) {
        FlowRow(
            modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            itemVerticalAlignment = Alignment.Bottom,
        ) {
            Column {
                Text(
                    title,
                    style = MaterialTheme.typography.displaySmall,
                    modifier = Modifier.semantics { heading() },
                )
                if (beside.isNotEmpty())
                    Text(
                        beside,
                        style = MaterialTheme.typography.titleLarge,
                        color = colors.mutedText,
                    )
            }
            Row(content = actions)
        }
        HorizontalDivider(color = colors.border)
    }
}

@Composable
private fun HomeTitle(
    title: String,
    color: Color = MaterialTheme.colorScheme.onBackground,
    action: (@Composable () -> Unit)? = null,
    onClick: () -> Unit,
) = SectionTitle(title, Modifier.padding(top = 20.dp), color = color, action = action, onClick = onClick)

private fun LazyListScope.day(
    plan: DayPlan,
    all: Boolean,
    todo: Set<String>,
    onAll: () -> Unit,
    onSheet: (Sheet) -> Unit,
    onTick: (TaskEntity) -> Unit,
) {
    val lines = plan.lines
    val left = lines.filter { it.state != LineState.Over || it.key in todo }.ifEmpty { lines }
    val folded = !all && lines.size > MOST_LINES
    val ticked = left.count { it.state == LineState.Over && it.key in todo }
    val shown = if (folded) left.take(MOST_LINES + ticked) else lines
    val first = lines.filter { it.state == LineState.Now || it.state == LineState.Next }.take(MOST_AT_FIRST)
    if (folded && left.size < lines.size)
        item(key = "earlier") { More("${counted(lines.size - left.size)} earlier today", onClick = onAll) }
    items(shown, key = { "line ${it.key}" }) { DayLine(it, it in first, onSheet, onTick) }
    if (folded && left.size > shown.size) item(key = "later") { More("Show ${counted(left.size - shown.size)} more", onClick = onAll) }
    if (lines.isEmpty()) item(key = "nothing") { Said("Nothing planned today.", if (plan.overdue.isEmpty()) "The day is yours." else "") }
    if (lines.isNotEmpty() && lines.all { it.state == LineState.Over } && plan.overdue.isEmpty())
        item(key = "finished") { Said("", "That’s everything for today.") }
}

private fun LazyListScope.overdue(
    plan: DayPlan,
    all: Boolean,
    onAll: () -> Unit,
    onSheet: (Sheet) -> Unit,
    onTick: (TaskEntity) -> Unit,
    onGo: (Screen) -> Unit,
    onMove: (List<TaskEntity>) -> Unit,
) {
    val late = plan.overdue
    if (late.isEmpty()) return
    item(key = "overdue") {
        HomeTitle(
            "Overdue",
            LocalArzaColors.current.rubric,
            action = { if (late.size > 1) QuietButton(onClick = { onMove(late.map { it.task }) }) { Text("Move all to today") } },
        ) {
            onGo(Screen.Calendar(CalendarView.Tasks))
        }
    }
    val shown = if (all) late else late.take(MOST_OVERDUE)
    items(shown, key = { "late ${it.task.id}" }) { (task, due) -> OverdueLine(task, due, onSheet, onTick) { onMove(listOf(it)) } }
    if (late.size > shown.size) item(key = "more-late") { More("Show ${counted(late.size - shown.size)} more", onClick = onAll) }
}

private fun LazyListScope.coming(coming: List<Coming>, onSheet: (Sheet) -> Unit, onGo: (Screen) -> Unit) {
    if (coming.isEmpty()) return
    item(key = "coming") { HomeTitle("Coming up") { onGo(Screen.Calendar()) } }
    itemsIndexed(coming, key = { _, it -> "coming ${it.item.id}" }) { i, one ->
        val colors = LocalArzaColors.current
        PlanRow(
            time = one.day.takeIf { coming.getOrNull(i - 1)?.day != it }.orEmpty(),
            timeColor = colors.mutedText,
            mark = { EventDot(over = false, faint = one.time.isEmpty()) },
            title = { PlanTitle(one.item.title) },
            about = listOfNotNull(one.item.properties.location?.takeIf { it.isNotBlank() }),
            end = {
                Text(
                    one.time.ifEmpty { "All day" },
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    modifier = Modifier.padding(start = 10.dp).alignByBaseline(),
                )
            },
            onOpen = { onSheet(Sheet.Event(EventTarget(id = one.item.id))) },
        )
    }
}

@Composable
private fun UpNextLine(up: UpNextItem, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val told = told(up)
    Row(
        modifier = Modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onOpen).padding(vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Box(Modifier.width(46.dp)) { Poster(up.item) }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                told.name,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (told.book != null) BookPage(told.book)
            else
                Text(
                    told.about,
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            if (told.total > 0) ShelfProgressBar(told.done, told.total, Modifier.padding(top = 6.dp), colors.indigo.copy(alpha = 0.75f))
        }
        told.mark?.let { MarkButton(it.label, it.done, Modifier.offset(x = 7.dp), it.run) }
    }
}

@Composable
private fun ArticleLine(article: ArticleEntity, onOpen: () -> Unit, onRead: () -> Unit) {
    val about =
        listOfNotNull(
                "Reading".takeIf { article.begun && article.minutesLeft == 0 },
                article.metadata.site,
                sayLength(article),
            )
            .filter { it.isNotEmpty() }
    Row(
        modifier = Modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onOpen).padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                article.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (about.isNotEmpty())
                Text(
                    about.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalArzaColors.current.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
        }
        MarkButton("Mark ${article.title} read", done = false, Modifier.offset(x = 7.dp), onRead)
    }
}

@Composable
private fun ItemLine(icon: ImageVector, tint: Color, title: String, at: String, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        modifier = Modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onOpen).heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(icon, null, tint = tint, modifier = Modifier.size(18.dp))
        Text(
            title.ifBlank { "Untitled" },
            style = MaterialTheme.typography.bodyLarge,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Text(moment(at), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
    }
}

@Composable
private fun PhotosOfThisDay(photos: List<PhotoItem>, year: Int, onPhotos: (List<PhotoItem>, Int) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val zone = rememberOwnersZone()
    val years = remember(photos, zone) { photos.map { momentIn(it.takenAt, zone)?.year ?: year } }
    LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        itemsIndexed(photos, key = { _, it -> it.id }) { i, photo ->
            val label = if (years.getOrNull(i - 1) == years[i]) "" else yearsAgo(years[i], year)
            Column(modifier = Modifier.padding(start = if (i > 0 && label.isNotEmpty()) 12.dp else 0.dp)) {
                Text(
                    label,
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    modifier = Modifier.padding(bottom = 6.dp),
                )
                val shape = (photo.width ?: 1).toFloat() / (photo.height ?: 1).coerceAtLeast(1)
                AsyncImage(
                    model = app.api.thumbUrl(photo.id, photo.version),
                    contentDescription = photo.title,
                    contentScale = ContentScale.Crop,
                    modifier =
                        Modifier.height(124.dp)
                            .aspectRatio(shape.coerceIn(0.6f, 2f), matchHeightConstraintsFirst = true)
                            .clip(PictureShape)
                            .clickable { onPhotos(photos, i) },
                )
            }
        }
    }
}
