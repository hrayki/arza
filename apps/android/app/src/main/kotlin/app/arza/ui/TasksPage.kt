package app.arza.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Act
import app.arza.data.Answer
import app.arza.data.Answered
import app.arza.data.Paged
import app.arza.data.Pages
import app.arza.data.TaskEntity
import app.arza.data.TaskGroup
import app.arza.data.guessed
import java.time.LocalDate
import kotlinx.coroutines.launch

private const val OVERDUE_AT_FIRST = 6
private const val MOST_MOVED = 1_000

private class Tasks(val pages: Pages<TaskEntity>, val answer: Answer<Paged<TaskEntity>>, val now: Answered<Paged<TaskEntity>>) {
    val total = now.value?.total ?: 0
    val more = now.value?.more == true && now.problem == null
}

@Composable
private fun rememberTasks(group: TaskGroup, today: LocalDate): Tasks {
    val app = LocalContext.current.arza
    val pages = remember(group, today) { app.questions.tasks(group, today) }
    val answer = rememberAnswer(pages.question)
    val now by answer.now.collectAsState()
    return Tasks(pages, answer, now)
}

@Composable
private fun rememberRows(tasks: Tasks): List<TaskEntity> {
    val app = LocalContext.current.arza
    val pending by app.acts.pending.collectAsState()
    return remember(tasks.now.value, pending) { rowsOf(tasks.now.value?.items.orEmpty(), pending) }
}

fun rowsOf(tasks: List<TaskEntity>, pending: List<Act>): List<TaskEntity> {
    val guesses = guessed(pending).filterIsInstance<TaskEntity>().associateBy { it.id }
    return tasks.map { guesses[it.id] ?: it }
}

@Composable
fun TasksPage(today: LocalDate, onSheet: (Sheet) -> Unit) {
    var done by rememberSaveable { mutableStateOf(false) }
    BackHandler(enabled = done) { done = false }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        if (done) DoneTasks(today, onSheet) { done = false } else OpenTasks(today, onSheet) { done = true }
    }
}

@Composable
private fun OpenTasks(today: LocalDate, onSheet: (Sheet) -> Unit, onDone: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val scope = rememberCoroutineScope()
    val (overdue, planned, someday) = listOf(TaskGroup.Overdue, TaskGroup.Planned, TaskGroup.Someday).map { rememberTasks(it, today) }
    val late = rememberRows(overdue)
    val soon = rememberRows(planned)
    val later = rememberRows(someday)
    var all by rememberSaveable { mutableStateOf(false) }
    val waiting = listOf(overdue, planned, someday).firstOrNull { it.now.value == null }
    val none = waiting == null && late.isEmpty() && soon.isEmpty() && later.isEmpty()
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }

    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize().imePadding(), contentPadding = pagePadding(12)) {
        item(key = "add") { QuickAddField(null, "Add a task, like “Pay rent tomorrow”", { app.add(it) }) }
        if (waiting != null) {
            item(key = "waiting") { NotYet(waiting.answer, waiting.now) }
            return@LazyColumn
        }
        listOf(overdue, planned, someday)
            .firstOrNull { it.now.problem != null }
            ?.let { old -> item(key = "old") { OutOfDate(old.answer, old.now) } }
        if (none) item(key = "none") { Teach("Nothing to do", "Type a task above. A date, a time or “every monday” in it is understood.") }
        if (late.isNotEmpty()) {
            item(key = "overdue") {
                SectionTitle(
                    "Overdue",
                    Modifier.padding(top = 16.dp),
                    note = counted(overdue.total),
                    color = colors.rubric,
                    action = {
                        if (late.size > 1) {
                            val moved = late.take(MOST_MOVED)
                            QuietButton({ app.move(moved, today) }, color = colors.mutedText) {
                                Text("Move ${if (moved.size == overdue.total) "all" else "these ${counted(moved.size)}"} to today")
                            }
                        }
                    },
                )
            }
            val shown = if (all) late else late.take(OVERDUE_AT_FIRST)
            items(shown, key = { "late ${it.id}" }) { task ->
                val due = dateIn(task.properties.dueDate)?.let { daysAgo(it, today) }.orEmpty()
                OverdueLine(task, due, onSheet, app::complete) { app.move(listOf(it), today) }
            }
            val left = overdue.total - shown.size
            if (left > 0)
                item(key = "more late") {
                    More(if (all) "Show more" else "Show ${counted(left)} more") {
                        all = true
                        if (overdue.more) scope.launch { overdue.pages.next(overdue.answer) }
                    }
                }
        }
        if (soon.isNotEmpty()) {
            item(key = "planned") { SectionTitle("Planned", Modifier.padding(top = 20.dp)) }
            soon
                .groupBy { it.properties.dueDate }
                .forEach { (due, on) ->
                    val day = dateIn(due) ?: return@forEach
                    item(key = "day $due") {
                        val name = dayName(day, today)
                        DayLabel(name, beside = shortDay(day, today).takeIf { name != fullDay(day, today) }.orEmpty())
                    }
                    items(on.sortedBy { it.properties.dueTime.orEmpty() }, key = { "plan ${it.id}" }) {
                        TaskLine(it, it.properties.dueTime.orEmpty(), onSheet, app::complete)
                    }
                }
            if (planned.more) item(key = "more planned ${soon.size}") { LaunchedEffect(Unit) { planned.pages.next(planned.answer) } }
        }
        if (later.isNotEmpty()) {
            item(key = "someday") { SectionTitle("Someday", Modifier.padding(top = 20.dp), note = counted(someday.total)) }
            items(later, key = { "some ${it.id}" }) { TaskLine(it, null, onSheet, app::complete) }
            if (someday.more) item(key = "more someday ${later.size}") { LaunchedEffect(Unit) { someday.pages.next(someday.answer) } }
        }
        item(key = "done") {
            Box(Modifier.padding(top = 16.dp).offset(x = (-12).dp)) {
                QuietButton(onDone, color = colors.mutedText) { Text("Show what’s done", style = MaterialTheme.typography.bodySmall) }
            }
        }
    }
}

@Composable
private fun TaskLine(task: TaskEntity, time: String?, onSheet: (Sheet) -> Unit, onTick: (TaskEntity) -> Unit) {
    val p = task.properties
    PlanRow(
        time = time,
        mark = { TaskCheck(task) { onTick(task) } },
        title = { PlanTitle(task.title, over = p.done, struck = p.done) },
        repeats = repeatLabel(p.repeat, p.repeatEvery),
        onOpen = { onSheet(Sheet.Task(task.id)) },
    )
}

@Composable
private fun DoneTasks(today: LocalDate, onSheet: (Sheet) -> Unit, onBack: () -> Unit) {
    val app = LocalContext.current.arza
    val done = rememberTasks(TaskGroup.Done, today)
    val pending by app.acts.pending.collectAsState()
    val rows = remember(done.now.value, pending) { done.now.value?.items?.let { rowsOf(it, pending) } }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LoadMore(list, done.pages, done.answer)
    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize(), contentPadding = pagePadding(8)) {
        item(key = "head") {
            SectionTitle(
                "Done",
                note = done.total.takeIf { it > 0 }?.let(::counted).orEmpty(),
                action = { QuietButton(onBack, color = LocalArzaColors.current.mutedText) { Text("Back to what’s left") } },
            )
        }
        if (done.now.problem != null) item(key = "old") { OutOfDate(done.answer, done.now) }
        if (rows == null) item(key = "waiting") { NotYet(done.answer, done.now) }
        if (rows?.isEmpty() == true)
            item(key = "none") {
                Text(
                    "Nothing yet. What you tick off is kept here.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = LocalArzaColors.current.mutedText,
                )
            }
        items(rows.orEmpty(), key = { it.id }) { TaskLine(it, moment(it.properties.completedAt ?: it.updatedAt), onSheet, app::complete) }
        item(key = "rest") { NoMore(done.pages, done.answer, done.now) }
    }
}
