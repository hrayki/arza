package app.arza.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.Flag
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.EventEntity
import app.arza.data.NewTask
import app.arza.data.Repeat
import app.arza.data.ScheduleItem
import app.arza.data.TaskEntity
import app.arza.data.attempt
import app.arza.data.userMessage
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.launch

private val en = Locale.ENGLISH
private const val PAGE = 100

@Composable
fun ScheduleTab(refreshSignal: Int, today: LocalDate, onSheet: (Sheet) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val weekDays = remember(today) { List(7) { today.plusDays(it.toLong()) } }
    val open =
        rememberShown("open tasks") { Pages<TaskEntity>(PAGE, { it.id }) { limit, offset -> tasksPage(app, done = false, limit, offset) } }
    val done =
        rememberShown("done tasks") { Pages<TaskEntity>(PAGE, { it.id }) { limit, offset -> tasksPage(app, done = true, limit, offset) } }

    var schedule by rememberShown("schedule") { mutableStateOf<List<ScheduleItem>>(emptyList()) }
    var scheduleError by remember { mutableStateOf<String?>(null) }
    var view by rememberSaveable { mutableStateOf("upcoming") }
    var picked by rememberSaveable { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }
    val unfinished by app.events.all.collectAsState()

    BackHandler(enabled = picked != null) { picked = null }

    LaunchedEffect(refreshSignal, reloads, today) {
        launch { open.refresh() }
        attempt {
            app.api.listSchedule(from = today.toString(), to = today.plusDays(30).toString(), tz = ZoneId.systemDefault().id)
        }
            .onSuccess {
                schedule = it
                scheduleError = null
            }
            .onFailure { scheduleError = it.userMessage() }
    }
    LaunchedEffect(refreshSignal, reloads, view) { if (view == "done") done.refresh() }

    val events = remember(schedule) { schedule.mapNotNull { at -> (at.item as? EventEntity)?.let { toCalEvent(it, at) } } }
    val dueSoon =
        remember(schedule) { schedule.mapNotNull { at -> (at.item as? TaskEntity)?.takeIf { !it.properties.done }?.let(::taskEvent) } }
    val openTasks = open.items.orEmpty()
    val groups =
        remember(open.items, open.more, events, today) {
            val until = openTasks.lastOrNull()?.properties?.dueDate?.takeIf { open.more }
            val loaded = if (until == null) events else events.filter { it.start.toLocalDate().toString() <= until }
            upcomingGroups(openTasks, loaded, today)
        }
    val pickedDay = picked?.let { runCatching { LocalDate.parse(it) }.getOrNull() }
    val dayItems =
        remember(events, dueSoon, pickedDay) {
            if (pickedDay == null) emptyList() else (events + dueSoon).filter { onDay(it, pickedDay) }.sortedWith(eventOrder)
        }
    val busyDays = remember(events, dueSoon, weekDays) { weekDays.associateWith { d -> (events + dueSoon).count { onDay(it, d) } } }
    val error = open.error ?: scheduleError

    fun toggle(t: TaskEntity, isDone: Boolean) {
        scope.launch {
            completeTaskAndTell(app, t.id, isDone, t.properties.dueDate)
            reloads++
        }
    }

    fun newEvent(day: LocalDate) = onSheet(Sheet.Event(EventTarget(blank = EventForm.blank(day))))

    val list = rememberLazyListState()
    if (pickedDay == null) LoadMore(list, if (view == "done") done else open)
    LazyColumn(
        state = list,
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 8.dp, bottom = 104.dp),
    ) {
        items(unfinished.toList(), key = { "left-${it.first}" }) { (key, left) ->
            NoticeBox(
                if (left.form.title.isBlank()) "An event wasn't saved" else "“${left.form.title}” wasn't saved",
                Modifier.padding(horizontal = 4.dp, vertical = 4.dp),
            ) {
                OutlinedButton(onClick = { app.events.drop(key) }) { Text("Drop it") }
                Button(onClick = { onSheet(Sheet.Event(EventTarget(id = left.event, key = key))) }) { Text("Open it") }
            }
        }
        item(key = "week") {
            Row(modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                weekDays.forEach { d ->
                    val selected = pickedDay == d
                    val isToday = d == today
                    Column(
                        modifier =
                            Modifier.weight(1f)
                                .clip(RoundedCornerShape(12.dp))
                                .background(if (selected) MaterialTheme.colorScheme.onBackground else Color.Transparent)
                                .clickable(onClickLabel = d.format(DateTimeFormatter.ofPattern("EEEE d MMMM", en))) {
                                    picked = if (selected) null else d.toString()
                                }
                                .padding(vertical = 8.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(3.dp),
                    ) {
                        Text(
                            d.format(DateTimeFormatter.ofPattern("EEEEE", en)),
                            style = MaterialTheme.typography.labelSmall,
                            color = if (selected) MaterialTheme.colorScheme.background else colors.mutedText,
                        )
                        Text(
                            d.dayOfMonth.toString(),
                            style =
                                MaterialTheme.typography.titleSmall.copy(fontWeight = if (isToday) FontWeight.Bold else FontWeight.Medium),
                            color =
                                when {
                                    selected -> MaterialTheme.colorScheme.background
                                    isToday -> colors.rubric
                                    else -> MaterialTheme.colorScheme.onBackground
                                },
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(2.dp), modifier = Modifier.height(4.dp)) {
                            repeat(minOf(busyDays[d] ?: 0, 3)) {
                                Box(
                                    Modifier.size(4.dp)
                                        .clip(CircleShape)
                                        .background(if (selected) MaterialTheme.colorScheme.background else colors.azurite)
                                )
                            }
                        }
                    }
                }
            }
            HorizontalDivider(color = colors.border, modifier = Modifier.padding(top = 8.dp))
        }

        if (open.items == null) {
            item(key = "state") { error?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState() }
        } else if (pickedDay != null) {
            item(key = "day-head") {
                Row(modifier = Modifier.fillMaxWidth().padding(start = 4.dp, top = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        if (pickedDay == today) "Today" else pickedDay.format(DateTimeFormatter.ofPattern("EEEE, MMMM d", en)),
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(onClick = { newEvent(pickedDay) }) {
                        Icon(Icons.Default.Add, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Add")
                    }
                }
            }
            if (dayItems.isEmpty()) {
                item(key = "day-empty") {
                    Text(
                        "Nothing planned.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = colors.mutedText,
                        modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
                        textAlign = TextAlign.Center,
                    )
                }
            }
            items(dayItems, key = { "d-${it.key}" }) { e ->
                DayRow(e, pickedDay, onOpen = { onSheet(if (e.task) Sheet.Task(e.id) else Sheet.Event(EventTarget(id = e.id))) })
            }
        } else {
            item(key = "tabs") {
                Row(modifier = Modifier.fillMaxWidth().padding(top = 10.dp, start = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    SegmentedPills(
                        options = listOf(if (open.total > 0) "Upcoming ${open.total}" else "Upcoming", "Done"),
                        selectedIndex = if (view == "done") 1 else 0,
                        onSelect = { view = if (it == 1) "done" else "upcoming" },
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(onClick = { newEvent(today) }) {
                        Icon(Icons.Default.Add, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Event")
                    }
                }
            }
            error?.let { item(key = "err") { InlineNotice(it) { reloads++ } } }
            if (view == "upcoming") {
                item(key = "quick") { QuickAddTask() }
                if (groups.isEmpty()) {
                    item(key = "empty") {
                        when {
                            open.items == null -> if (open.error == null) LoadingState()
                            open.more -> {}
                            else ->
                                EmptyPlaceholder(
                                    icon = Icons.Default.CalendarToday,
                                    title = "Nothing to do",
                                    subtitle = "Type a task above. A date, a time or “every monday” in it is understood.",
                                )
                        }
                    }
                }
                groups.forEach { (key, entries) ->
                    item(key = "g-$key") {
                        val (name, date) = groupTitle(key, today)
                        Row(
                            modifier = Modifier.padding(start = 8.dp, top = 18.dp, bottom = 2.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Text(
                                name,
                                style = MaterialTheme.typography.labelMedium,
                                color = if (key == "!") colors.rubric else MaterialTheme.colorScheme.onBackground,
                            )
                            if (date.isNotBlank())
                                Text(
                                    date,
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                                    color = colors.mutedText,
                                )
                        }
                    }
                    items(entries, key = { "e-$key-${it.task?.id ?: it.event?.key}" }) { entry ->
                        entry.task?.let { t ->
                            TaskRow(
                                task = t,
                                today = today,
                                showDue = key == "!",
                                onToggle = { toggle(t, true) },
                                onOpen = { onSheet(Sheet.Task(t.id)) },
                            )
                        }
                        entry.event?.let { e ->
                            EventRow(
                                e,
                                LocalDate.parse(if (key == "!" || key == "~") today.toString() else key),
                                onOpen = { onSheet(Sheet.Event(EventTarget(id = e.id))) },
                            )
                        }
                    }
                }
            } else {
                val doneTasks = done.items
                if (doneTasks == null)
                    item(key = "done-loading") { done.error?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState() }
                if (doneTasks?.isEmpty() == true) {
                    item(key = "done-empty") {
                        Text(
                            "Nothing completed yet.",
                            style = MaterialTheme.typography.bodySmall,
                            color = colors.mutedText,
                            modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
                            textAlign = TextAlign.Center,
                        )
                    }
                }
                item(key = "done-gap") { Spacer(Modifier.height(8.dp)) }
                items(doneTasks.orEmpty(), key = { "dn-${it.id}" }) { t ->
                    TaskRow(
                        task = t,
                        today = today,
                        showDue = true,
                        onToggle = { toggle(t, false) },
                        onOpen = { onSheet(Sheet.Task(t.id)) },
                    )
                }
            }
        }
    }
}

private suspend fun tasksPage(app: ArzaApp, done: Boolean, limit: Int, offset: Int): Page<TaskEntity> =
    app.api.listTasks(done = done, limit = limit, offset = offset).let { Page(it.tasks, it.total) }

fun readsMore(task: NewTask): Boolean = task.properties?.let { it.dueDate != null || it.priority != null || it.repeat != null } ?: false

@Composable
fun Understood(task: NewTask) {
    val p = task.properties ?: return
    p.dueDate?.let { Hint(Icons.Default.CalendarToday, dueLabel(it, p.dueTime)) }
    if (p.repeat != null) Hint(Icons.Default.Repeat, repeatLabel(p.repeat, p.repeatEvery))
    p.priority?.let { Hint(Icons.Default.Flag, it.name) }
}

@Composable
private fun QuickAddTask() {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    var text by rememberSaveable { mutableStateOf("") }
    val parsed = remember(text) { if (text.isBlank()) null else parseQuickAdd(text) }

    fun submit() {
        val p = parsed ?: return
        if (p.title.isBlank()) return
        text = ""
        app.scope.launch { if (app.editing.create(p) != null) app.touched() }
    }

    Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 8.dp)) {
        OutlinedTextField(
            value = text,
            onValueChange = { text = it },
            placeholder = { Text("Add a task, like “Pay rent tomorrow”") },
            leadingIcon = { Icon(Icons.Default.Add, null, tint = colors.mutedText) },
            singleLine = true,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { submit() }),
            modifier = Modifier.fillMaxWidth(),
        )
        if (parsed != null && readsMore(parsed)) {
            Row(
                modifier = Modifier.padding(top = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Understood(parsed)
                Text(
                    "→ “${parsed.title}”",
                    style = MaterialTheme.typography.labelSmall,
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun Hint(icon: androidx.compose.ui.graphics.vector.ImageVector, text: String) {
    val colors = LocalArzaColors.current
    Row(
        modifier = Modifier.clip(RoundedCornerShape(3.dp)).background(colors.surfaceRaised).padding(horizontal = 6.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(icon, null, tint = colors.mutedText, modifier = Modifier.size(12.dp))
        Text(text, style = MaterialTheme.typography.labelSmall, color = colors.mutedText)
    }
}

@Composable
private fun TaskRow(task: TaskEntity, today: LocalDate, showDue: Boolean, onToggle: () -> Unit, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val p = task.properties
    val done = p.done
    val overdue = !done && p.dueDate != null && p.dueDate < today.toString()
    Row(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).padding(end = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        TaskCheck(done = done, priority = p.priority, repeating = p.repeat != null, onToggle = onToggle)
        Column(modifier = Modifier.weight(1f).padding(vertical = 8.dp)) {
            Text(
                task.title.ifBlank { "Untitled task" },
                style =
                    MaterialTheme.typography.bodyMedium.copy(
                        textDecoration = if (done) TextDecoration.LineThrough else TextDecoration.None
                    ),
                color = if (done) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            val meta = buildList {
                if (showDue && p.dueDate != null) add(dueLabel(p.dueDate, p.dueTime, today) to overdue)
                if (!showDue && p.dueTime != null) add(p.dueTime to false)
                if (done && p.completedAt != null) add("Done ${dueLabel(localDay(p.completedAt), today = today)}" to false)
            }
            val repeat = repeatLabel(p.repeat, p.repeatEvery)
            if (meta.isNotEmpty() || repeat.isNotBlank()) {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                    meta.forEach { (t, red) ->
                        Text(
                            t,
                            style =
                                MaterialTheme.typography.labelMedium.copy(fontWeight = if (red) FontWeight.Medium else FontWeight.Normal),
                            color = if (red) colors.rubric else colors.mutedText,
                        )
                    }
                    if (repeat.isNotBlank()) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp)) {
                            Icon(Icons.Default.Repeat, null, tint = colors.mutedText, modifier = Modifier.size(12.dp))
                            Text(
                                repeat,
                                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                                color = colors.mutedText,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun EventRow(e: CalEvent, day: LocalDate, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val past = !e.allDay && e.end.isBefore(LocalDateTime.now())
    Row(
        modifier =
            Modifier.fillMaxWidth()
                .alpha(if (past) 0.5f else 1f)
                .clip(RoundedCornerShape(6.dp))
                .clickable(onClick = onOpen)
                .padding(end = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) {
            Box(Modifier.size(8.dp).clip(CircleShape).background(if (e.allDay) colors.azurite.copy(alpha = 0.4f) else colors.azurite))
        }
        Column(modifier = Modifier.weight(1f).padding(vertical = 8.dp)) {
            Text(
                e.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.bodyMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    eventWhen(e, day),
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                )
                if (e.recurring)
                    Icon(Icons.Default.Repeat, contentDescription = "Repeats", tint = colors.mutedText, modifier = Modifier.size(12.dp))
                if (e.location.isNotBlank()) {
                    Icon(Icons.Default.LocationOn, null, tint = colors.mutedText, modifier = Modifier.size(12.dp))
                    Text(
                        e.location,
                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                        color = colors.mutedText,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

@Composable
private fun DayRow(e: CalEvent, day: LocalDate, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        modifier =
            Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).padding(horizontal = 4.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(
            Modifier.width(4.dp)
                .height(36.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(if (e.allDay) colors.azurite.copy(alpha = 0.4f) else colors.azurite)
        )
        Text(
            if (e.allDay) "All day" else if (e.start.toLocalDate() == day) hhmm(e.start) else "…",
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
            color = colors.mutedText,
            modifier = Modifier.width(52.dp),
        )
        Column(modifier = Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (e.task) Box(Modifier.size(10.dp).clip(CircleShape).border(1.5.dp, colors.mutedText, CircleShape))
                Text(
                    e.title.ifBlank { "Untitled" },
                    style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                if (e.recurring)
                    Icon(Icons.Default.Repeat, contentDescription = "Repeats", tint = colors.subtleText, modifier = Modifier.size(12.dp))
            }
            if ((!e.allDay && !e.task) || e.location.isNotBlank()) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (!e.allDay && !e.task)
                        Text(
                            "until ${hhmm(e.end)}",
                            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                            color = colors.mutedText,
                        )
                    if (e.location.isNotBlank()) {
                        Icon(Icons.Default.LocationOn, null, tint = colors.mutedText, modifier = Modifier.size(12.dp))
                        Text(
                            e.location,
                            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                            color = colors.mutedText,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
    }
}
