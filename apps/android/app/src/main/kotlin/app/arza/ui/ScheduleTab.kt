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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Flag
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SheetValue
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.Edit
import app.arza.data.EntityDetail
import app.arza.data.EntitySummary
import app.arza.data.SyncState
import app.arza.data.userMessage
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private val en = Locale.ENGLISH

suspend fun completeTaskAndTell(app: ArzaApp, id: String, done: Boolean): EntityDetail? = runCatching {
    app.api.completeTask(id, done)
}
    .onSuccess { e ->
        val next = e.properties.str("due_date")
        if (done && !e.properties.bool("done") && next.isNotBlank()) app.notify("Done. Next: ${dueLabel(next)}")
    }
    .onFailure { app.notify(it.userMessage()) }
    .getOrNull()

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ScheduleTab(refreshSignal: Int) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val today = remember(refreshSignal) { LocalDate.now() }
    val weekDays = remember(today) { List(7) { today.plusDays(it.toLong()) } }

    var tasks by remember { mutableStateOf<List<EntitySummary>?>(null) }
    var events by remember { mutableStateOf<List<CalEvent>>(emptyList()) }
    var error by remember { mutableStateOf<String?>(null) }
    var view by rememberSaveable { mutableStateOf("upcoming") }
    var picked by rememberSaveable { mutableStateOf<String?>(null) }
    var open by rememberSaveable { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    BackHandler(enabled = picked != null) { picked = null }

    LaunchedEffect(refreshSignal, reloads) {
        val tz = ZoneId.systemDefault()
        runCatching {
            val t = app.api.listAll("task")
            val s = app.api.schedule(today.toString(), today.plusDays(30).toString(), tz.id)
            t to s.filter { it.kind == "event" }.mapNotNull { toCalEvent(it, tz) }
        }
            .onSuccess { (t, e) ->
                tasks = t
                events = e
                error = null
            }
            .onFailure { error = it.userMessage() }
    }

    val all = tasks.orEmpty()
    val openTasks = remember(all) { openTasksInOrder(all) }
    val doneTasks = remember(all) { doneTasksInOrder(all) }
    val groups = remember(openTasks, events, today) { upcomingGroups(openTasks, events, today) }
    val pickedDay = picked?.let { runCatching { LocalDate.parse(it) }.getOrNull() }
    val dayItems =
        remember(openTasks, events, pickedDay) {
            if (pickedDay == null) emptyList()
            else
                (events.filter { onDay(it, pickedDay) } + openTasks.mapNotNull(::taskEvent).filter { onDay(it, pickedDay) }).sortedWith(
                    eventOrder
                )
        }
    val busyDays =
        remember(openTasks, events, weekDays) {
            weekDays.associateWith { d -> events.count { onDay(it, d) } + openTasks.mapNotNull(::taskEvent).count { onDay(it, d) } }
        }

    fun toggle(id: String, done: Boolean) {
        scope.launch {
            completeTaskAndTell(app, id, done)
            reloads++
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 8.dp, bottom = 104.dp),
    ) {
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

        if (tasks == null) {
            item(key = "state") { if (error != null) ErrorState(error!!, onRetry = { reloads++ }) else LoadingState() }
        } else if (pickedDay != null) {
            item(key = "day-head") {
                Row(modifier = Modifier.fillMaxWidth().padding(start = 4.dp, top = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        if (pickedDay == today) "Today" else pickedDay.format(DateTimeFormatter.ofPattern("EEEE, MMMM d", en)),
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(onClick = { open = "new-event:$pickedDay" }) {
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
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                }
            }
            items(dayItems, key = { "d-${it.key}" }) { e ->
                DayRow(e, pickedDay, onOpen = { open = if (e.task) "task:${e.id}" else "event:${e.id}" })
            }
        } else {
            item(key = "tabs") {
                Row(modifier = Modifier.fillMaxWidth().padding(top = 10.dp, start = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    SegmentedPills(
                        options = listOf(if (openTasks.isNotEmpty()) "Upcoming ${openTasks.size}" else "Upcoming", "Done"),
                        selectedIndex = if (view == "done") 1 else 0,
                        onSelect = { view = if (it == 1) "done" else "upcoming" },
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(onClick = { open = "new-event:$today" }) {
                        Icon(Icons.Default.Add, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Event")
                    }
                }
            }
            if (error != null) item(key = "err") { InlineNotice(error!!) { reloads++ } }
            if (view == "upcoming") {
                item(key = "quick") { QuickAddTask(onAdded = { reloads++ }) }
                if (groups.isEmpty()) {
                    item(key = "empty") {
                        if (all.isEmpty()) {
                            EmptyPlaceholder(icon = Icons.Default.CalendarToday, title = "No tasks yet", subtitle = "Type one above.")
                        } else {
                            Text(
                                "Nothing to do. Add something above.",
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.mutedText,
                                modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
                                textAlign = androidx.compose.ui.text.style.TextAlign.Center,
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
                                onToggle = { toggle(t.id, true) },
                                onOpen = { open = "task:${t.id}" },
                            )
                        }
                        entry.event?.let { e ->
                            EventRow(
                                e,
                                LocalDate.parse(if (key == "!" || key == "~") today.toString() else key),
                                onOpen = { open = "event:${e.id}" },
                            )
                        }
                    }
                }
            } else {
                if (doneTasks.isEmpty()) {
                    item(key = "done-empty") {
                        Text(
                            "Nothing completed yet.",
                            style = MaterialTheme.typography.bodySmall,
                            color = colors.mutedText,
                            modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
                            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                        )
                    }
                }
                item(key = "done-gap") { Spacer(Modifier.height(8.dp)) }
                items(doneTasks, key = { "dn-${it.id}" }) { t ->
                    TaskRow(task = t, today = today, showDue = true, onToggle = { toggle(t.id, false) }, onOpen = { open = "task:${t.id}" })
                }
            }
        }
    }

    open?.let { target ->
        var dirty by remember(target) { mutableStateOf(false) }
        var askDiscard by remember(target) { mutableStateOf(false) }
        val sheetState =
            rememberModalBottomSheetState(
                skipPartiallyExpanded = true,
                confirmValueChange = { v ->
                    if (v == SheetValue.Hidden && dirty) {
                        askDiscard = true
                        false
                    } else true
                },
            )
        val close: () -> Unit = {
            open = null
            reloads++
        }
        ModalBottomSheet(onDismissRequest = close, sheetState = sheetState, containerColor = MaterialTheme.colorScheme.background) {
            BackHandler(enabled = dirty) { askDiscard = true }
            when {
                target.startsWith("task:") -> TaskSheet(id = target.removePrefix("task:"), onClose = close)
                target.startsWith("event:") ->
                    EventSheet(id = target.removePrefix("event:"), day = today, onDirty = { dirty = it }, onClose = close)
                else ->
                    EventSheet(
                        id = null,
                        day = runCatching { LocalDate.parse(target.substringAfter(":")) }.getOrDefault(today),
                        onDirty = { dirty = it },
                        onClose = close,
                    )
            }
        }
        if (askDiscard) {
            AlertDialog(
                onDismissRequest = { askDiscard = false },
                title = { Text("Discard your changes?", style = MaterialTheme.typography.titleLarge) },
                confirmButton = {
                    TextButton(
                        onClick = {
                            askDiscard = false
                            dirty = false
                            close()
                        }
                    ) {
                        Text("Discard", color = colors.rubric)
                    }
                },
                dismissButton = { TextButton(onClick = { askDiscard = false }) { Text("Keep editing") } },
            )
        }
    }
}

@Composable
private fun QuickAddTask(onAdded: () -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    var text by rememberSaveable { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    val parsed = remember(text) { if (text.isBlank()) null else parseQuickAdd(text) }

    fun submit() {
        val p = parsed ?: return
        if (p.title.isBlank() || busy) return
        busy = true
        scope.launch {
            val props =
                JsonObject(
                    p.properties +
                        if (p.properties.str("due_time").isNotBlank()) buildJsonObject { put("time_zone", ZoneId.systemDefault().id) }
                        else JsonObject(emptyMap())
                )
            runCatching { app.api.createEntity("task", p.title, properties = props) }
                .onSuccess {
                    text = ""
                    onAdded()
                }
                .onFailure { app.notify(it.userMessage()) }
            busy = false
        }
    }

    Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 8.dp)) {
        OutlinedTextField(
            value = text,
            onValueChange = { text = it },
            placeholder = { Text("Add a task, like “Pay rent tomorrow”") },
            leadingIcon = { Icon(Icons.Default.Add, null, tint = colors.mutedText) },
            singleLine = true,
            enabled = !busy,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { submit() }),
            modifier = Modifier.fillMaxWidth(),
        )
        val p = parsed?.properties
        if (
            parsed != null &&
                p != null &&
                (p.str("due_date").isNotBlank() || p.str("priority").isNotBlank() || p.str("repeat").isNotBlank())
        ) {
            Row(
                modifier = Modifier.padding(top = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (p.str("due_date").isNotBlank()) Hint(Icons.Default.CalendarToday, dueLabel(p.str("due_date"), p.str("due_time")))
                if (p.str("priority").isNotBlank()) Hint(Icons.Default.Flag, p.str("priority"))
                if (p.str("repeat").isNotBlank()) Hint(Icons.Default.Repeat, repeatLabel(p))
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
fun TaskCheck(done: Boolean, priority: String, repeating: Boolean, onToggle: () -> Unit) {
    val colors = LocalArzaColors.current
    val ring =
        when {
            done -> colors.mutedText
            priority == "high" -> colors.rubric
            priority == "medium" -> colors.ochre
            priority == "low" -> colors.azurite
            else -> colors.mutedText
        }
    Box(
        modifier =
            Modifier.size(40.dp)
                .clip(CircleShape)
                .clickable(
                    onClickLabel = if (done) "Mark not done" else if (repeating) "Complete (moves to next date)" else "Complete",
                    onClick = onToggle,
                ),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier =
                Modifier.size(20.dp).clip(CircleShape).background(if (done) ring else Color.Transparent).border(1.5.dp, ring, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (done) Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.background, modifier = Modifier.size(13.dp))
        }
    }
}

@Composable
private fun TaskRow(task: EntitySummary, today: LocalDate, showDue: Boolean, onToggle: () -> Unit, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val p = task.properties
    val done = p.bool("done")
    val due = p.str("due_date")
    val overdue = !done && due.isNotBlank() && due < today.toString()
    Row(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).padding(end = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        TaskCheck(done = done, priority = p.str("priority"), repeating = p.str("repeat").isNotBlank(), onToggle = onToggle)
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
                if (showDue && due.isNotBlank()) add(dueLabel(due, p.str("due_time"), today) to overdue)
                if (!showDue && p.str("due_time").isNotBlank()) add(p.str("due_time") to false)
                if (done && p.str("completed_at").isNotBlank())
                    add("Done ${dueLabel(completedDay(p.str("completed_at")), today = today)}" to false)
            }
            val repeat = repeatLabel(p)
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

private fun completedDay(iso: String): String = runCatching {
    OffsetDateTime.parse(iso).atZoneSameInstant(ZoneId.systemDefault()).toLocalDate().toString()
}
    .getOrDefault(iso.take(10))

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

@Composable
private fun TaskSheet(id: String, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val sync = remember(id) { app.sync(id) }
    val state by sync.state.collectAsState()
    val task by sync.entity.collectAsState()
    var title by rememberSaveable(id) { mutableStateOf<String?>(null) }
    var notes by remember(id) { mutableStateOf(sync.latest()?.body ?: sync.entity.value?.body) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    LaunchedEffect(id, reloads) {
        runCatching { app.api.getEntity(id) }
            .onSuccess { e ->
                sync.open(e)
                title = sync.pending?.title ?: e.title
                notes = sync.pending?.body ?: e.body.orEmpty()
                loadError = null
            }
            .onFailure { loadError = if (it is ApiException && it.code == 404) "This task no longer exists." else it.userMessage() }
    }
    LaunchedEffect(state, title, notes) {
        when (state) {
            SyncState.Pending -> {
                delay(700)
                app.scope.launch { sync.flush() }
            }
            is SyncState.Failed -> {
                delay(5000)
                app.scope.launch { sync.flush() }
            }
            else -> {}
        }
    }
    DisposableEffect(id) {
        onDispose {
            if (sync.unsaved && sync.state.value !is SyncState.Conflict)
                app.scope.launch {
                    if (!sync.flush()) app.notify("Your last change to this task couldn't be saved. Open it again to save it.")
                }
        }
    }

    fun set(props: JsonObject) {
        sync.edit(Edit(properties = props))
        app.scope.launch { sync.flush() }
    }

    val t = task
    Column(
        modifier =
            Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("Task", style = MaterialTheme.typography.labelMedium, color = colors.mutedText, modifier = Modifier.weight(1f))
            SaveIndicator(state)
            if (t != null) {
                IconButton(
                    onClick = {
                        scope.launch {
                            if (deleteWithUndo(app, t.id, title ?: t.title)) {
                                sync.useTheirs(t)
                                onClose()
                            }
                        }
                    }
                ) {
                    Icon(Icons.Default.Delete, contentDescription = "Delete task", tint = colors.mutedText)
                }
            }
            IconButton(onClick = onClose) { Icon(Icons.Default.Close, contentDescription = "Close") }
        }
        if (t == null) {
            if (loadError != null) ErrorState(loadError!!, onRetry = { reloads++ }) else LoadingState()
            return@Column
        }
        (state as? SyncState.Conflict)?.let { c ->
            ConflictBanner(
                "This task was changed somewhere else while you were editing.",
                onUseTheirs = {
                    sync.useTheirs(c.theirs)
                    title = c.theirs.title
                    notes = c.theirs.body.orEmpty()
                },
                onKeepMine = { app.scope.launch { sync.keepMine(c.theirs) } },
            )
        }
        (state as? SyncState.Failed)?.let { f -> InlineNotice("Not saved: ${f.message}") { app.scope.launch { sync.flush() } } }
        val p =
            JsonObject(t.properties + sync.pending?.properties.orEmpty()).let { merged ->
                JsonObject(merged.filterValues { it != JsonNull })
            }
        val done = p.bool("done")
        Row(verticalAlignment = Alignment.CenterVertically) {
            TaskCheck(done = done, priority = p.str("priority"), repeating = p.str("repeat").isNotBlank()) {
                app.scope.launch { if (sync.flush()) completeTaskAndTell(app, t.id, !done)?.let(sync::adopt) }
            }
            OutlinedTextField(
                value = title.orEmpty(),
                onValueChange = { v ->
                    val clean = v.replace("\n", " ")
                    title = clean
                    if (clean.isNotBlank()) sync.edit(Edit(title = clean.trim()))
                },
                placeholder = { Text("Untitled task") },
                textStyle =
                    MaterialTheme.typography.titleMedium.copy(
                        textDecoration = if (done) TextDecoration.LineThrough else TextDecoration.None
                    ),
                modifier = Modifier.weight(1f),
            )
        }

        FieldLabel("Due")
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            DateField(
                label = "Date",
                value = p.str("due_date"),
                placeholder = "No date",
                clearable = true,
                onChange = { v ->
                    set(
                        if (v.isBlank())
                            buildJsonObject {
                                put("due_date", JsonNull)
                                put("due_time", JsonNull)
                                put("repeat", JsonNull)
                            }
                        else buildJsonObject { put("due_date", v) }
                    )
                },
                modifier = Modifier.weight(1f),
            )
            if (p.str("due_date").isNotBlank()) {
                TimeField(
                    label = "Remind at",
                    value = p.str("due_time"),
                    placeholder = "No time",
                    clearable = true,
                    onChange = { v ->
                        set(
                            buildJsonObject {
                                if (v.isBlank()) put("due_time", JsonNull)
                                else {
                                    put("due_time", v)
                                    put("time_zone", ZoneId.systemDefault().id)
                                }
                            }
                        )
                    },
                    modifier = Modifier.weight(1f),
                )
            }
        }
        if (p.str("due_date").isBlank()) {
            val now = LocalDate.now()
            ChoiceRow(
                options =
                    listOf(now.toString() to "Today", now.plusDays(1).toString() to "Tomorrow", nextWeek(now).toString() to "Next week"),
                selected = "",
                onSelect = { set(buildJsonObject { put("due_date", it) }) },
            )
        }

        FieldLabel("Priority")
        ChoiceRow(
            options = listOf("" to "None", "low" to "Low", "medium" to "Medium", "high" to "High"),
            selected = p.str("priority"),
            onSelect = { v -> set(buildJsonObject { if (v.isBlank()) put("priority", JsonNull) else put("priority", v) }) },
        )

        FieldLabel("Repeat")
        if (p.str("due_date").isBlank()) {
            Text("Set a due date first", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        } else {
            RepeatEditor(
                repeat = p.str("repeat"),
                every = p.intVal("repeat_every").takeIf { it > 0 } ?: 1,
                until = p.str("repeat_until"),
                never = "Never",
                onRepeat = { v -> set(buildJsonObject { if (v.isBlank()) put("repeat", JsonNull) else put("repeat", v) }) },
                onEvery = { n -> set(buildJsonObject { put("repeat_every", n) }) },
                onUntil = { v -> set(buildJsonObject { if (v.isBlank()) put("repeat_until", JsonNull) else put("repeat_until", v) }) },
            )
        }

        FieldLabel("Notes")
        OutlinedTextField(
            value = notes.orEmpty(),
            onValueChange = { v ->
                notes = v
                sync.edit(Edit(body = v))
            },
            placeholder = { Text("Details, links…") },
            minLines = 3,
            modifier = Modifier.fillMaxWidth(),
        )
        if (done && p.str("completed_at").isNotBlank()) {
            val at = runCatching { OffsetDateTime.parse(p.str("completed_at")).atZoneSameInstant(ZoneId.systemDefault()) }.getOrNull()
            if (at != null) {
                Text(
                    "Completed ${at.format(DateTimeFormatter.ofPattern("MMM d, yyyy, HH:mm", en))}",
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                )
            }
        }
    }
}

@Composable
private fun FieldLabel(text: String) {
    Text(text, style = MaterialTheme.typography.labelMedium, color = LocalArzaColors.current.mutedText)
}

@Composable
private fun RepeatEditor(
    repeat: String,
    every: Int,
    until: String,
    never: String,
    onRepeat: (String) -> Unit,
    onEvery: (Int) -> Unit,
    onUntil: (String) -> Unit,
) {
    val colors = LocalArzaColors.current
    val units = mapOf("daily" to "day", "weekly" to "week", "monthly" to "month", "yearly" to "year")
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        androidx.compose.foundation.lazy.LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            item {
                ChoiceRow(
                    options = listOf("" to never, "daily" to "Daily", "weekly" to "Weekly", "monthly" to "Monthly", "yearly" to "Yearly"),
                    selected = repeat,
                    onSelect = onRepeat,
                )
            }
        }
        if (repeat.isNotBlank()) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Text("Every", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
                IconButton(enabled = every > 1, onClick = { onEvery(every - 1) }) {
                    Icon(Icons.Default.Remove, contentDescription = "Fewer")
                }
                Text("$every ${units[repeat]}${if (every == 1) "" else "s"}", style = MaterialTheme.typography.bodyMedium)
                IconButton(enabled = every < 366, onClick = { onEvery(every + 1) }) { Icon(Icons.Default.Add, contentDescription = "More") }
            }
            DateField(
                label = "Until",
                value = until,
                placeholder = "Forever",
                clearable = true,
                onChange = onUntil,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun EventSheet(id: String?, day: LocalDate, onDirty: (Boolean) -> Unit, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val sync = remember(id) { id?.let { app.sync(it) } }
    val state by (sync?.state ?: remember { kotlinx.coroutines.flow.MutableStateFlow<SyncState>(SyncState.Saved) }).collectAsState()
    var form by rememberSaveable(id, stateSaver = eventFormSaver) { mutableStateOf(if (id == null) EventForm.blank(day) else null) }
    var initial by rememberSaveable(id, stateSaver = eventFormSaver) { mutableStateOf(form) }
    LaunchedEffect(form, initial) { onDirty(form != null && form != initial) }
    var entity by remember { mutableStateOf<EntityDetail?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var reloads by remember { mutableIntStateOf(0) }

    LaunchedEffect(id, reloads) {
        if (id == null || sync == null) return@LaunchedEffect
        runCatching { app.api.getEntity(id) }
            .onSuccess { e ->
                sync.open(e)
                entity = e
                if (form == null) {
                    form = EventForm.from(e)
                    initial = form
                }
                error = null
            }
            .onFailure { error = if (it is ApiException && it.code == 404) "This event no longer exists." else it.userMessage() }
    }

    DisposableEffect(id) {
        onDispose {
            val s = sync ?: return@onDispose
            if (s.unsaved && s.state.value != SyncState.Saving) s.entity.value?.let(s::useTheirs)
        }
    }

    fun save() {
        val f = form ?: return
        busy = true
        error = null
        scope.launch {
            runCatching {
                if (sync == null) {
                    app.api.createEntity("event", f.title.trim(), f.notes, properties = f.properties(forCreate = true))
                    true
                } else {
                    sync.edit(Edit(title = f.title.trim(), body = f.notes, properties = f.properties()))
                    sync.flush()
                }
            }
                .onSuccess { ok -> if (ok) onClose() else (sync?.state?.value as? SyncState.Failed)?.let { error = it.message } }
                .onFailure { error = it.userMessage() }
            busy = false
        }
    }

    val f = form
    Column(
        modifier =
            Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (f == null) {
            if (error != null) ErrorState(error!!, onRetry = { reloads++ }) else LoadingState()
            return@Column
        }
        (state as? SyncState.Conflict)?.let { c ->
            ConflictBanner(
                "This event was changed somewhere else while you were editing.",
                onUseTheirs = {
                    sync?.useTheirs(c.theirs)
                    form = EventForm.from(c.theirs)
                    initial = form
                },
                onKeepMine = { scope.launch { if (sync?.keepMine(c.theirs) == true) onClose() } },
            )
        }
        OutlinedTextField(
            value = f.title,
            onValueChange = { form = f.copy(title = it.replace("\n", " ")) },
            placeholder = { Text(if (id != null) "Untitled" else "New event") },
            textStyle = MaterialTheme.typography.titleMedium,
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Switch(checked = f.allDay, onCheckedChange = { form = f.copy(allDay = it) })
            Text("All day", style = MaterialTheme.typography.bodyMedium)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            DateField(
                label = "From",
                value = f.startDate,
                onChange = { v -> form = f.copy(startDate = v, endDate = if (f.endDate < v) v else f.endDate) },
                modifier = Modifier.weight(1f),
            )
            if (!f.allDay)
                TimeField(
                    label = "Time",
                    value = f.startTime,
                    onChange = { form = f.copy(startTime = it) },
                    modifier = Modifier.width(110.dp),
                )
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            DateField(
                label = "To",
                value = f.endDate,
                onChange = { v -> form = f.copy(endDate = if (v < f.startDate) f.startDate else v) },
                modifier = Modifier.weight(1f),
            )
            if (!f.allDay)
                TimeField(label = "Time", value = f.endTime, onChange = { form = f.copy(endTime = it) }, modifier = Modifier.width(110.dp))
        }
        FieldLabel("Repeat")
        RepeatEditor(
            repeat = f.repeat,
            every = f.repeatEvery,
            until = f.repeatUntil,
            never = "Does not repeat",
            onRepeat = { form = f.copy(repeat = it) },
            onEvery = { form = f.copy(repeatEvery = it) },
            onUntil = { form = f.copy(repeatUntil = it) },
        )
        if (id != null && f.repeat.isNotBlank()) {
            Text(
                "This is a repeating event; changes apply to every occurrence.",
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
            )
        }
        OutlinedTextField(
            value = f.location,
            onValueChange = { form = f.copy(location = it) },
            placeholder = { Text("Location") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = f.notes,
            onValueChange = { form = f.copy(notes = it) },
            placeholder = { Text("Notes") },
            minLines = 3,
            modifier = Modifier.fillMaxWidth(),
        )
        if (error != null) Text(error!!, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val e = entity
            if (e != null) {
                TextButton(
                    enabled = !busy,
                    onClick = {
                        scope.launch {
                            if (deleteWithUndo(app, e.id, e.title)) {
                                sync?.useTheirs(e)
                                onClose()
                            }
                        }
                    },
                ) {
                    Text("Delete", color = colors.rubric)
                }
            }
            Spacer(Modifier.weight(1f))
            OutlinedButton(onClick = onClose) { Text("Cancel") }
            Button(enabled = !busy, onClick = { save() }) { Text(if (id != null) "Save" else "Create") }
        }
    }
}

private val eventFormSaver =
    androidx.compose.runtime.saveable.Saver<EventForm?, String>(
        save = { it?.let { f -> kotlinx.serialization.json.Json.encodeToString(EventForm.serializer(), f) } ?: "" },
        restore = { s ->
            if (s.isBlank()) null
            else runCatching { kotlinx.serialization.json.Json.decodeFromString(EventForm.serializer(), s) }.getOrNull()
        },
    )
