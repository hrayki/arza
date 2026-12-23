package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.Entity
import app.arza.data.EventEntity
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
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

private const val MOST_LINES = 20
private const val MOST_OVERDUE = 5
private const val MOST_AT_FIRST = 2

private val dayMonth = DateTimeFormatter.ofPattern("d MMMM", Locale.ENGLISH)
private val weekday = DateTimeFormatter.ofPattern("EEEE", Locale.ENGLISH)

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
                Masthead(day.format(weekday), day.format(dayMonth)) {
                    TextButton(onClick = { onGo(Screen.Calendar) }, modifier = Modifier.offset(x = 12.dp)) {
                        Icon(Icons.Default.CalendarMonth, null, modifier = Modifier.size(16.dp))
                        Text("Calendar", modifier = Modifier.padding(start = 6.dp))
                    }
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
                app.moveToToday(it, plan.day)
            }
            coming(plan.coming, onSheet, onGo)
            if (upNext.isNotEmpty()) {
                item(key = "up-next") { SectionHeading("Up next") { onGo(Screen.Media()) } }
                items(upNext, key = { "up ${it.item.id}" }) { UpNextLine(it) { onOpen(it.item) } }
            }
            val toRead = home.toReadNow()
            if (toRead.isNotEmpty()) {
                item(key = "to-read") { SectionHeading("To read") { onGo(Screen.Articles) } }
                items(toRead, key = { "read ${it.id}" }) { article ->
                    ArticleLine(article, onOpen = { onGo(Screen.Title(article.id, reading = true)) }) { app.finish(article) }
                }
            }
            if (home.notes.isNotEmpty()) {
                item(key = "notes") { SectionHeading("Notes") { onGo(Screen.Notes()) } }
                items(home.notes, key = { "note ${it.id}" }) {
                    ItemLine(typeIcon(it.type), typeColor(it.type), it.title, it.updatedAt) { onOpen(it) }
                }
            }
            if (home.files.isNotEmpty()) {
                item(key = "files") { SectionHeading("Files") { onGo(Screen.Files()) } }
                items(home.files, key = { "file ${it.id}" }) {
                    val kind = it.metadata.kind ?: FileKind.Other
                    ItemLine(fileIcon(kind), fileColor(kind), it.title, it.createdAt) { onOpen(it) }
                }
            }
            if (home.onThisDay.isNotEmpty()) {
                item(key = "on-this-day") {
                    SectionHeading("On this day") { onGo(Screen.Photos()) }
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
        Row(modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp), verticalAlignment = Alignment.Bottom) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    title,
                    style = MaterialTheme.typography.displaySmall.copy(fontSize = 42.sp, lineHeight = 46.sp),
                    modifier = Modifier.semantics { heading() },
                )
                if (beside.isNotEmpty())
                    Text(
                        beside,
                        style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp, lineHeight = 26.sp),
                        color = colors.mutedText,
                    )
            }
            actions()
        }
        HorizontalDivider(color = colors.border)
    }
}

@Composable
fun SectionHeading(
    title: String,
    color: Color = MaterialTheme.colorScheme.onBackground,
    action: @Composable () -> Unit = {},
    onClick: () -> Unit,
) {
    val colors = LocalArzaColors.current
    Row(modifier = Modifier.fillMaxWidth().padding(top = 26.dp, bottom = 2.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(
            modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClick = onClick).heightIn(min = 48.dp).padding(end = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                title,
                style = MaterialTheme.typography.titleLarge.copy(fontSize = 22.sp),
                color = color,
                modifier = Modifier.semantics { heading() },
            )
            Icon(Icons.Default.ChevronRight, null, tint = colors.subtleText, modifier = Modifier.padding(top = 3.dp).size(20.dp))
        }
        Box(Modifier.weight(1f))
        action()
    }
}

@Composable
private fun PlanRow(
    time: String,
    timeColor: Color,
    mark: @Composable () -> Unit,
    title: @Composable () -> Unit,
    about: String = "",
    end: @Composable () -> Unit = {},
    onOpen: (() -> Unit)?,
) {
    val colors = LocalArzaColors.current
    Row(
        modifier =
            Modifier.fillMaxWidth()
                .clip(RoundedCornerShape(6.dp))
                .let { if (onOpen == null) it else it.clickable(onClick = onOpen) }
                .heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val above = timeAbove()
        if (!above) Text(time, style = MaterialTheme.typography.bodySmall, color = timeColor, modifier = Modifier.width(timeWidth()))
        Box(Modifier.width(MARK_WIDTH), contentAlignment = Alignment.Center) { mark() }
        Column(modifier = Modifier.weight(1f).padding(vertical = 6.dp)) {
            if (above && time.isNotEmpty()) Text(time, style = MaterialTheme.typography.bodySmall, color = timeColor)
            title()
            if (about.isNotEmpty()) Text(about, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        }
        end()
    }
}

@Composable
private fun EventDot(over: Boolean, faint: Boolean) {
    val azurite = LocalArzaColors.current.azurite
    Dot(if (faint) azurite.copy(alpha = 0.4f) else azurite, over)
}

@Composable
private fun DayLine(line: Line, first: Boolean, onSheet: (Sheet) -> Unit, onTick: (TaskEntity) -> Unit) {
    val colors = LocalArzaColors.current
    val task = line.item as? TaskEntity
    val event = line.item as? EventEntity
    val over = line.state == LineState.Over
    val about =
        if (over) ""
        else
            listOf(
                    line.until,
                    event?.properties?.location.orEmpty(),
                    task?.properties?.let { repeatLabel(it.repeat, it.repeatEvery) }.orEmpty(),
                )
                .filter { it.isNotEmpty() }
                .joinToString(" · ")
    PlanRow(
        time = line.time,
        timeColor =
            when {
                line.state == LineState.Late -> colors.rubric
                first -> MaterialTheme.colorScheme.onBackground
                else -> colors.mutedText
            },
        mark = {
            if (task != null)
                TaskCheck(task.properties.done, task.properties.priority, task.properties.repeat != null, task.title) { onTick(task) }
            else EventDot(over, faint = line.time == "All day")
        },
        title = { PlanTitle(line.item.title, first, over, struck = over && task != null) },
        about = about,
        end = {
            if (line.hint.isNotEmpty())
                Text(
                    line.hint,
                    style = MaterialTheme.typography.bodySmall,
                    color = if (line.state == LineState.Now) colors.azurite else colors.mutedText,
                    modifier = Modifier.padding(start = 10.dp),
                )
        },
        onOpen =
            when {
                task != null && task.version == 0 -> null
                task != null -> ({ onSheet(Sheet.Task(task.id)) })
                else -> ({ onSheet(Sheet.Event(EventTarget(id = line.item.id))) })
            },
    )
}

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
    if (folded && left.size < lines.size) item(key = "earlier") { More("${lines.size - left.size} earlier today", onAll) }
    items(shown, key = { "line ${it.key}" }) { DayLine(it, it in first, onSheet, onTick) }
    if (folded && left.size > shown.size) item(key = "later") { More("Show ${left.size - shown.size} more", onAll) }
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
        SectionHeading(
            "Overdue",
            LocalArzaColors.current.rubric,
            action = {
                if (late.size > 1)
                    TextButton(onClick = { onMove(late.map { it.task }) }, modifier = Modifier.offset(x = 12.dp)) {
                        Text("Move all to today")
                    }
            },
        ) {
            onGo(Screen.Calendar)
        }
    }
    val shown = if (all) late else late.take(MOST_OVERDUE)
    items(shown, key = { "late ${it.task.id}" }) { (task, due) ->
        PlanRow(
            time = due,
            timeColor = LocalArzaColors.current.rubric,
            mark = { TaskCheck(false, task.properties.priority, task.properties.repeat != null, task.title) { onTick(task) } },
            title = { PlanTitle(task.title) },
            about = repeatLabel(task.properties.repeat, task.properties.repeatEvery),
            end = { QuietButton("Today") { onMove(listOf(task)) } },
            onOpen = { onSheet(Sheet.Task(task.id)) },
        )
    }
    if (late.size > shown.size) item(key = "more-late") { More("Show ${late.size - shown.size} more", onAll) }
}

private fun LazyListScope.coming(coming: List<Coming>, onSheet: (Sheet) -> Unit, onGo: (Screen) -> Unit) {
    if (coming.isEmpty()) return
    item(key = "coming") { SectionHeading("Coming up") { onGo(Screen.Calendar) } }
    itemsIndexed(coming, key = { _, it -> "coming ${it.item.id}" }) { i, one ->
        val colors = LocalArzaColors.current
        PlanRow(
            time = one.day.takeIf { coming.getOrNull(i - 1)?.day != it }.orEmpty(),
            timeColor = colors.mutedText,
            mark = { EventDot(over = false, faint = one.time.isEmpty()) },
            title = { PlanTitle(one.item.title) },
            about = one.item.properties.location.orEmpty(),
            end = {
                Text(
                    one.time.ifEmpty { "All day" },
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    modifier = Modifier.padding(start = 10.dp),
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
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).padding(vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Box(Modifier.width(46.dp)) { Poster(up.item) }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                told.name,
                style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium, lineHeight = 21.sp),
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
            "Reading".takeIf { article.properties.status == TitleStatus.InProgress },
            article.metadata.site,
            article.metadata.readingMinutes?.let { "$it min" },
        )
    Row(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                article.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium, lineHeight = 21.sp),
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
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).heightIn(min = 48.dp),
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
        Text(shortSince(at), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
    }
}

@Composable
private fun PhotosOfThisDay(photos: List<PhotoItem>, year: Int, onPhotos: (List<PhotoItem>, Int) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val zone = rememberOwnersZone()
    val years = remember(photos, zone) { photos.map { localDay(it.takenAt, zone).take(4).toIntOrNull() ?: year } }
    LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        itemsIndexed(photos, key = { _, it -> it.id }) { i, photo ->
            val ago = year - years[i]
            val label = if (years.getOrNull(i - 1) == years[i]) "" else if (ago == 1) "A year ago" else "$ago years ago"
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
                            .clip(RoundedCornerShape(3.dp))
                            .clickable { onPhotos(photos, i) },
                )
            }
        }
    }
}

private fun shortSince(iso: String): String {
    val today = LocalDate.now()
    val at = runCatching { OffsetDateTime.parse(iso).atZoneSameInstant(ZoneId.systemDefault()).toLocalDateTime() }.getOrNull() ?: return ""
    val day = at.toLocalDate()
    return when {
        day == today -> hhmm(at)
        day == today.minusDays(1) -> "Yesterday"
        day.year == today.year -> day.format(DateTimeFormatter.ofPattern("d MMM", Locale.ENGLISH))
        else -> day.format(DateTimeFormatter.ofPattern("d MMM yyyy", Locale.ENGLISH))
    }
}
