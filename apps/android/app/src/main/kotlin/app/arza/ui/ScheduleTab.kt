package app.arza.ui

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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLocale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.EntitySummary
import app.arza.data.ScheduleItem
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle as DayTextStyle
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ScheduleTab(
    refreshSignal: Int,
    onOpenTaskEditor: () -> Unit = {},
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val locale = LocalLocale.current.platformLocale
    val today = remember { LocalDate.now() }
    val tz = remember { ZoneId.systemDefault().id }
    val weekDays = remember(today) { List(7) { today.plusDays(it.toLong()) } }

    var items by remember { mutableStateOf<List<ScheduleItem>>(emptyList()) }
    var somedayTasks by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var todayHealth by remember { mutableStateOf<EntitySummary?>(null) }
    var selectedDate by remember { mutableStateOf<LocalDate?>(null) }
    var showCompleted by remember { mutableStateOf(false) }
    var loading by remember { mutableStateOf(true) }
    var editingItem by remember { mutableStateOf<ScheduleItem?>(null) }
    var creatingKind by remember { mutableStateOf<String?>(null) }

    fun reload() {
        scope.launch {
            loading = true
            runCatching { app.api.schedule(today.minusDays(14).toString(), today.plusDays(30).toString(), tz) }.onSuccess { items = it }
            runCatching { app.api.listEntities("task", limit = 200) }
                .onSuccess { all -> somedayTasks = all.filter { !it.properties.bool("done") && it.properties.str("due_date").isBlank() } }
            runCatching { app.api.listEntities("health_day", limit = 10) }
                .onSuccess { days -> todayHealth = days.firstOrNull { it.properties.str("date") == today.toString() } }
            loading = false
        }
    }

    LaunchedEffect(refreshSignal) { reload() }

    val todayStr = today.toString()
    val filtered =
        remember(items, selectedDate) { if (selectedDate == null) items else items.filter { it.date == selectedDate.toString() } }
    val overdue =
        remember(filtered, todayStr, selectedDate) {
            if (selectedDate != null) emptyList()
            else filtered.filter { it.kind == "task" && !it.done && it.date.isNotBlank() && it.date < todayStr }
        }
    val activeToday =
        remember(filtered, todayStr, selectedDate) {
            val target = (selectedDate ?: today).toString()
            filtered.filter { it.date == target && !(it.kind == "task" && it.done) }
        }
    val upcoming =
        remember(filtered, todayStr, selectedDate) {
            if (selectedDate != null) emptyMap()
            else filtered.filter { it.date > todayStr && !(it.kind == "task" && it.done) }.groupBy { it.date }.toSortedMap()
        }
    val completed = remember(filtered) { filtered.filter { it.kind == "task" && it.done } }

    val daysWithTasks = remember(items) { items.filter { it.kind == "task" && !it.done }.map { it.date }.toSet() }
    val daysWithEvents = remember(items) { items.filter { it.kind == "event" }.map { it.date }.toSet() }

    val todaySteps = todayHealth?.properties?.intVal("steps") ?: 0
    val todaySleep = todayHealth?.properties?.intVal("sleep_minutes") ?: 0

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 104.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        item(key = "masthead") {
            Column(modifier = Modifier.fillMaxWidth().padding(bottom = 6.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.Bottom,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            today.format(DateTimeFormatter.ofPattern("EEEE, d MMMM")),
                            style = MaterialTheme.typography.headlineMedium,
                        )
                        val openToday = items.count { it.kind == "task" && !it.done && it.date <= todayStr }
                        val eventsToday = items.count { it.kind == "event" && it.date == todayStr }
                        val parts = buildList {
                            add(if (openToday == 1) "1 task due" else "$openToday tasks due")
                            if (eventsToday > 0) add(if (eventsToday == 1) "1 event" else "$eventsToday events")
                            if (todaySteps > 0) add("${"%,d".format(todaySteps)} steps")
                            if (todaySleep > 0) add("${todaySleep / 60}h ${todaySleep % 60}m sleep")
                        }
                        Text(parts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                        IconButton(onClick = { reload() }) {
                            Icon(
                                Icons.Default.Refresh,
                                contentDescription = "Refresh",
                                tint = colors.mutedText,
                                modifier = Modifier.size(20.dp),
                            )
                        }
                        IconButton(onClick = { creatingKind = "task" }) {
                            Icon(Icons.Default.Add, contentDescription = "New task or event", tint = colors.rubric)
                        }
                    }
                }
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    weekDays.forEach { d ->
                        val ds = d.toString()
                        val selected = selectedDate == d
                        val isToday = d == today
                        val hasT = ds in daysWithTasks
                        val hasE = ds in daysWithEvents
                        Column(
                            modifier =
                                Modifier.weight(1f)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(
                                        when {
                                            selected -> MaterialTheme.colorScheme.primary
                                            isToday -> colors.surfaceRaised
                                            else -> colors.surfaceCard
                                        }
                                    )
                                    .border(
                                        1.dp,
                                        if (isToday && !selected) colors.rubric.copy(alpha = 0.5f) else colors.border,
                                        RoundedCornerShape(12.dp),
                                    )
                                    .clickable { selectedDate = if (selected) null else d }
                                    .padding(vertical = 8.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(3.dp),
                        ) {
                            Text(
                                d.dayOfWeek.getDisplayName(DayTextStyle.SHORT, locale).take(2),
                                style = MaterialTheme.typography.labelSmall,
                                color = if (selected) MaterialTheme.colorScheme.onPrimary.copy(alpha = 0.78f) else colors.mutedText,
                            )
                            Text(
                                d.dayOfMonth.toString(),
                                style = MaterialTheme.typography.titleSmall,
                                color =
                                    when {
                                        selected -> MaterialTheme.colorScheme.onPrimary
                                        isToday -> colors.rubric
                                        else -> MaterialTheme.colorScheme.onBackground
                                    },
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(3.dp), modifier = Modifier.height(6.dp)) {
                                if (hasE) {
                                    Box(
                                        Modifier.size(5.dp)
                                            .clip(CircleShape)
                                            .background(if (selected) MaterialTheme.colorScheme.onPrimary else colors.azurite)
                                    )
                                }
                                if (hasT) {
                                    Box(
                                        Modifier.size(5.dp)
                                            .clip(CircleShape)
                                            .background(
                                                if (selected) MaterialTheme.colorScheme.onPrimary.copy(alpha = 0.7f) else colors.rubric
                                            )
                                    )
                                }
                            }
                        }
                    }
                }
                if (selectedDate != null) {
                    Spacer(Modifier.height(6.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            "Showing ${formatShortDate(selectedDate.toString())}",
                            style = MaterialTheme.typography.labelMedium,
                            color = colors.azurite,
                        )
                        TextButton(onClick = { selectedDate = null }, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) {
                            Text("Show all upcoming", style = MaterialTheme.typography.labelMedium)
                        }
                    }
                }
            }
        }

        if (overdue.isNotEmpty()) {
            item(key = "hdr-overdue") { SectionLabel("Overdue · ${overdue.size}", accent = colors.rubric) }
            items(overdue, key = { "ov-${it.id}-${it.date}" }) { it ->
                ScheduleRow(
                    item = it,
                    overdue = true,
                    onToggle = {
                        scope.launch {
                            runCatching { app.api.completeTask(it.id, !it.done) }
                            reload()
                        }
                    },
                    onClick = { editingItem = it },
                )
            }
        }

        item(key = "hdr-today") {
            val heading = selectedDate?.let { formatShortDate(it.toString()) } ?: "Today"
            SectionLabel(
                heading,
                trailing = {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            "+ Task",
                            style = MaterialTheme.typography.labelMedium,
                            color = colors.azurite,
                            modifier = Modifier.clickable { creatingKind = "task" }.padding(4.dp),
                        )
                        Text(
                            "+ Event",
                            style = MaterialTheme.typography.labelMedium,
                            color = colors.azurite,
                            modifier = Modifier.clickable { creatingKind = "event" }.padding(4.dp),
                        )
                    }
                },
            )
        }

        if (activeToday.isEmpty() && !loading) {
            item(key = "empty-today") {
                ArzaCard(containerColor = colors.surfaceRaised.copy(alpha = 0.5f)) {
                    Text(
                        if (selectedDate != null) "Nothing planned for ${formatShortDate(selectedDate.toString())}."
                        else "Your day is clear.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = colors.mutedText,
                    )
                }
            }
        } else {
            items(activeToday, key = { "td-${it.id}-${it.date}-${it.start}" }) { it ->
                ScheduleRow(
                    item = it,
                    overdue = false,
                    onToggle = {
                        scope.launch {
                            runCatching { app.api.completeTask(it.id, !it.done) }
                            reload()
                        }
                    },
                    onClick = { editingItem = it },
                )
            }
        }

        if (upcoming.isNotEmpty()) {
            upcoming.forEach { (date, list) ->
                item(key = "hdr-$date") { SectionLabel(formatShortDate(date)) }
                items(list, key = { "up-${it.id}-${it.date}-${it.start}" }) { it ->
                    ScheduleRow(
                        item = it,
                        overdue = false,
                        onToggle = {
                            scope.launch {
                                runCatching { app.api.completeTask(it.id, !it.done) }
                                reload()
                            }
                        },
                        onClick = { editingItem = it },
                    )
                }
            }
        }

        if (selectedDate == null && somedayTasks.isNotEmpty()) {
            item(key = "hdr-someday") { SectionLabel("Someday · ${somedayTasks.size}") }
            items(somedayTasks, key = { "sd-${it.id}" }) { t ->
                val mapped =
                    ScheduleItem(
                        id = t.id,
                        kind = "task",
                        title = t.title,
                        priority = t.properties.str("priority"),
                        done = false,
                        properties = t.properties,
                    )
                ScheduleRow(
                    item = mapped,
                    overdue = false,
                    onToggle = {
                        scope.launch {
                            runCatching { app.api.completeTask(t.id, true) }
                            reload()
                        }
                    },
                    onClick = { editingItem = mapped },
                )
            }
        }

        if (completed.isNotEmpty()) {
            item(key = "hdr-done") {
                SectionLabel(
                    "Completed · ${completed.size}",
                    trailing = {
                        Text(
                            if (showCompleted) "Hide" else "Show",
                            style = MaterialTheme.typography.labelMedium,
                            color = colors.mutedText,
                            modifier = Modifier.clickable { showCompleted = !showCompleted }.padding(4.dp),
                        )
                    },
                )
            }
            if (showCompleted) {
                items(completed, key = { "dn-${it.id}-${it.date}" }) { it ->
                    ScheduleRow(
                        item = it,
                        overdue = false,
                        onToggle = {
                            scope.launch {
                                runCatching { app.api.completeTask(it.id, false) }
                                reload()
                            }
                        },
                        onClick = { editingItem = it },
                    )
                }
            }
        }

        if (!loading && overdue.isEmpty() && activeToday.isEmpty() && upcoming.isEmpty() && somedayTasks.isEmpty()) {
            item(key = "empty-all") {
                EmptyPlaceholder(
                    icon = Icons.Default.CalendarToday,
                    title = "Quiet calendar",
                    subtitle = "Add a task with a reminder or plan an event.",
                    action = { Button(onClick = { creatingKind = "task" }) { Text("New task") } },
                )
            }
        }
    }

    if (creatingKind != null || editingItem != null) {
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = {
                creatingKind = null
                editingItem = null
            },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            ScheduleEditorSheet(
                initialKind = editingItem?.kind ?: creatingKind ?: "task",
                existing = editingItem,
                defaultDate = (selectedDate ?: today).toString(),
                onSaved = {
                    creatingKind = null
                    editingItem = null
                    reload()
                },
                onDeleted = {
                    creatingKind = null
                    editingItem = null
                    reload()
                },
            )
        }
    }
}

@Composable
private fun ScheduleRow(
    item: ScheduleItem,
    overdue: Boolean,
    onToggle: () -> Unit,
    onClick: () -> Unit,
) {
    val colors = LocalArzaColors.current
    val isEvent = item.kind == "event"
    ArzaCard(onClick = onClick, padding = PaddingValues(horizontal = 14.dp, vertical = 12.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            if (isEvent) {
                Box(modifier = Modifier.width(4.dp).height(34.dp).clip(RoundedCornerShape(3.dp)).background(colors.azurite))
            } else {
                val borderTint =
                    when {
                        item.done -> colors.earth
                        overdue -> colors.rubric
                        item.priority == "high" -> colors.rubric
                        item.priority == "medium" -> colors.ochre
                        else -> colors.mutedText
                    }
                Box(
                    modifier =
                        Modifier.size(24.dp)
                            .clip(CircleShape)
                            .background(if (item.done) colors.earth else Color.Transparent)
                            .border(1.8.dp, borderTint, CircleShape)
                            .clickable(onClick = onToggle),
                    contentAlignment = Alignment.Center,
                ) {
                    if (item.done) Icon(Icons.Default.Check, null, tint = Color.White, modifier = Modifier.size(14.dp))
                }
            }
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    item.title.ifBlank { "Untitled" },
                    style =
                        MaterialTheme.typography.bodyLarge.copy(
                            textDecoration = if (item.done) TextDecoration.LineThrough else TextDecoration.None,
                            fontWeight = if (isEvent) FontWeight.SemiBold else FontWeight.Normal,
                        ),
                    color = if (item.done) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                val meta = buildList {
                    if (isEvent) {
                        if (item.allDay) add("All day")
                        else {
                            val s = formatEventClock(item.start)
                            val e = formatEventClock(item.end)
                            if (s.isNotBlank() && e.isNotBlank()) add("$s – $e") else if (s.isNotBlank()) add(s)
                        }
                        if (item.location.isNotBlank()) add(item.location)
                    } else {
                        if (overdue && item.date.isNotBlank()) add(formatShortDate(item.date))
                        if (item.dueTime.isNotBlank()) add(item.dueTime)
                        if (item.repeat.isNotBlank()) add(item.repeat)
                    }
                }
                if (meta.isNotEmpty()) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                        if (!isEvent && item.dueTime.isNotBlank()) {
                            Icon(
                                Icons.Default.NotificationsActive,
                                null,
                                tint = if (overdue) colors.rubric else colors.ochre,
                                modifier = Modifier.size(13.dp),
                            )
                        }
                        if (isEvent && item.location.isNotBlank()) {
                            Icon(Icons.Default.LocationOn, null, tint = colors.mutedText, modifier = Modifier.size(13.dp))
                        }
                        Text(
                            meta.joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall,
                            color = if (overdue) colors.rubric else colors.mutedText,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
            if (!isEvent && item.priority.isNotBlank() && !item.done) {
                val tint =
                    when (item.priority) {
                        "high" -> colors.rubric
                        "medium" -> colors.ochre
                        else -> colors.mutedText
                    }
                StatusPill(item.priority.replaceFirstChar { it.uppercase() }, tint)
            }
        }
    }
}

private fun formatEventClock(iso: String): String {
    if (iso.isBlank()) return ""
    return runCatching {
        OffsetDateTime.parse(iso).atZoneSameInstant(ZoneId.systemDefault()).format(DateTimeFormatter.ofPattern("HH:mm"))
    }
        .getOrElse { if (iso.length >= 16) iso.substring(11, 16) else "" }
}

@Composable
private fun ScheduleEditorSheet(
    initialKind: String,
    existing: ScheduleItem?,
    defaultDate: String,
    onSaved: () -> Unit,
    onDeleted: () -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val today = remember { LocalDate.now() }
    val zone = remember { ZoneId.systemDefault() }

    var kind by remember { mutableStateOf(initialKind) }
    var title by remember { mutableStateOf(existing?.title.orEmpty()) }
    var date by remember { mutableStateOf(existing?.date?.ifBlank { defaultDate } ?: defaultDate) }
    var dueTime by remember { mutableStateOf(existing?.dueTime.orEmpty()) }
    var priority by remember { mutableStateOf(existing?.priority.orEmpty()) }
    var allDay by remember { mutableStateOf(existing?.allDay ?: false) }
    var startTime by remember { mutableStateOf(existing?.start?.let(::formatEventClock)?.ifBlank { "09:00" } ?: "09:00") }
    var endTime by remember { mutableStateOf(existing?.end?.let(::formatEventClock)?.ifBlank { "10:00" } ?: "10:00") }
    var location by remember { mutableStateOf(existing?.location.orEmpty()) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            if (existing != null) "Edit ${if (kind == "event") "event" else "task"}" else "Add to schedule",
            style = MaterialTheme.typography.titleLarge,
        )
        if (existing == null) {
            SegmentedPills(
                options = listOf("Task", "Event"),
                selectedIndex = if (kind == "event") 1 else 0,
                onSelect = { kind = if (it == 1) "event" else "task" },
            )
        }
        OutlinedTextField(
            value = title,
            onValueChange = { title = it },
            label = { Text(if (kind == "event") "Event title" else "Task") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf(
                    "Today" to today.toString(),
                    "Tomorrow" to today.plusDays(1).toString(),
                    "Next wk" to today.plusDays(7).toString(),
                )
                .forEach { (lbl, d) -> FilterChip(selected = date == d, onClick = { date = d }, label = { Text(lbl) }) }
            if (kind == "task") {
                FilterChip(selected = date.isBlank(), onClick = { date = "" }, label = { Text("Someday") })
            }
        }
        OutlinedTextField(
            value = date,
            onValueChange = { date = it },
            label = { Text("Date (YYYY-MM-DD)") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        if (kind == "task") {
            OutlinedTextField(
                value = dueTime,
                onValueChange = { dueTime = it },
                label = { Text("Reminder time (optional, HH:MM)") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf("" to "None", "low" to "Low", "medium" to "Medium", "high" to "High").forEach { (p, lbl) ->
                    FilterChip(selected = priority == p, onClick = { priority = p }, label = { Text(lbl) })
                }
            }
        } else {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("All-day event", style = MaterialTheme.typography.bodyMedium)
                Switch(checked = allDay, onCheckedChange = { allDay = it })
            }
            if (!allDay) {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(
                        value = startTime,
                        onValueChange = { startTime = it },
                        label = { Text("Start (HH:MM)") },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                    OutlinedTextField(
                        value = endTime,
                        onValueChange = { endTime = it },
                        label = { Text("End (HH:MM)") },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
            OutlinedTextField(
                value = location,
                onValueChange = { location = it },
                label = { Text("Location") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
        }
        if (error.isNotBlank()) {
            Text(error, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            if (existing != null) {
                OutlinedButton(
                    enabled = !busy,
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching { app.api.deleteEntity(existing.id) }
                                .onSuccess { onDeleted() }
                                .onFailure { error = it.message ?: "Delete failed" }
                            busy = false
                        }
                    },
                ) {
                    Icon(Icons.Default.Delete, null, tint = colors.rubric, modifier = Modifier.size(18.dp))
                }
            }
            Button(
                enabled = !busy && title.isNotBlank(),
                modifier = Modifier.weight(1f),
                onClick = {
                    busy = true
                    error = ""
                    scope.launch {
                        runCatching {
                            val props =
                                if (kind == "task") {
                                    buildJsonObject {
                                        if (date.isNotBlank()) put("due_date", date.trim())
                                        if (dueTime.isNotBlank()) put("due_time", dueTime.trim())
                                        if (priority.isNotBlank()) put("priority", priority)
                                        put("time_zone", zone.id)
                                    }
                                } else {
                                    val cleanDate = date.trim().ifBlank { today.toString() }
                                    buildJsonObject {
                                        put("all_day", allDay)
                                        if (allDay) {
                                            put("start_date", cleanDate)
                                            put("end_date", cleanDate)
                                        } else {
                                            val parsedDay = LocalDate.parse(cleanDate)
                                            val sParts = startTime.trim().split(":")
                                            val eParts = endTime.trim().split(":")
                                            val sh = sParts.getOrNull(0)?.toIntOrNull()?.coerceIn(0, 23) ?: 9
                                            val sm = sParts.getOrNull(1)?.toIntOrNull()?.coerceIn(0, 59) ?: 0
                                            val eh = eParts.getOrNull(0)?.toIntOrNull()?.coerceIn(0, 23) ?: ((sh + 1) % 24)
                                            val em = eParts.getOrNull(1)?.toIntOrNull()?.coerceIn(0, 59) ?: sm
                                            val startDt = parsedDay.atTime(sh, sm).atZone(zone).toOffsetDateTime()
                                            val endDt = parsedDay.atTime(eh, em).atZone(zone).toOffsetDateTime()
                                            put("start", startDt.toString())
                                            put("end", (if (endDt.isAfter(startDt)) endDt else startDt.plusHours(1)).toString())
                                        }
                                        if (location.isNotBlank()) put("location", location.trim())
                                    }
                                }
                            if (existing != null) {
                                app.api.updateEntity(existing.id, title = title.trim(), properties = props)
                            } else {
                                app.api.createEntity(type = kind, title = title.trim(), properties = props)
                            }
                        }
                            .onSuccess { onSaved() }
                            .onFailure { error = it.message ?: "Couldn't save" }
                        busy = false
                    }
                },
            ) {
                Text(if (busy) "Saving..." else if (existing != null) "Save changes" else "Save")
            }
        }
    }
}
