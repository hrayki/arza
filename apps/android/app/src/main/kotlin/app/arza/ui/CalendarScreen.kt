package app.arza.ui

import android.content.Context
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PagerState
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Answer
import app.arza.data.Answered
import app.arza.data.Entity
import app.arza.data.NewTask
import app.arza.data.PhotoItem
import app.arza.data.ScheduleItem
import app.arza.data.TaskEntity
import app.arza.data.guessed
import app.arza.data.holding
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZoneId
import java.time.temporal.ChronoUnit
import java.time.temporal.TemporalAdjusters
import kotlin.math.abs
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch

private const val MIDDLE = 6_000
private const val MOST_DOTS = 3
private const val WEEK = 7L

private fun settings(context: Context) = context.getSharedPreferences("home", Context.MODE_PRIVATE)

private fun lastView(context: Context): CalendarView =
    settings(context).getString("calendar", null)?.let { kept -> CalendarView.entries.find { it.name == kept } } ?: CalendarView.Month

private fun weekOf(day: LocalDate): LocalDate = day.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))

fun weeksOf(month: YearMonth): List<LocalDate> =
    generateSequence(weekOf(month.atDay(1))) { it.plusDays(WEEK) }.takeWhile { !it.isAfter(month.atEndOfMonth()) }.toList()

private enum class Step(val unit: ChronoUnit) {
    Month(ChronoUnit.MONTHS) {
        override fun between(from: LocalDate, to: LocalDate) = unit.between(YearMonth.from(from), YearMonth.from(to))
    },
    Week(ChronoUnit.WEEKS) {
        override fun between(from: LocalDate, to: LocalDate) = unit.between(weekOf(from), weekOf(to))
    },
    Day(ChronoUnit.DAYS) {
        override fun between(from: LocalDate, to: LocalDate) = unit.between(from, to)
    };

    abstract fun between(from: LocalDate, to: LocalDate): Long
}

@Composable
fun CalendarScreen(
    at: Screen.Calendar,
    today: LocalDate,
    onTurn: (Screen.Calendar) -> Unit,
    onShow: (Screen) -> Unit,
    onOpen: (Entity) -> Unit,
    onSheet: (Sheet) -> Unit,
    onPhotos: (List<PhotoItem>, Int) -> Unit,
    onAdded: (NewTask, TaskEntity) -> Unit,
) {
    val context = LocalContext.current
    val colors = LocalArzaColors.current
    val view = at.view ?: remember { lastView(context) }
    val day = dateIn(at.day) ?: today

    fun turn(to: LocalDate) = onTurn(at.copy(view = view, day = "$to".takeIf { to != today }))

    Adds(
        PageAct(NEW_EVENT, "Event", Lucide.CalendarPlus, colors.azurite) {
            onSheet(Sheet.Event(EventTarget(blank = EventForm.blank(day))))
        },
        PageAct(NEW_TASK, "Task", Lucide.CircleCheckBig, colors.azurite) { onShow(Screen.Search(forTask = true)) },
    )
    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
        PageTabs(
            CalendarView.entries.map { it to it.label },
            view,
            onSelect = {
                if (it != CalendarView.Tasks) settings(context).edit { putString("calendar", it.name) }
                onTurn(at.copy(view = it))
            },
            Modifier.padding(top = 4.dp),
        )
        LeftUnsaved(onSheet)
        val planned = PlannedActs(today, onSheet, onShow, onAdded)
        when (view) {
            CalendarView.Month -> MonthPage(day, planned, ::turn)
            CalendarView.Week -> WeekPages(day, planned, ::turn)
            CalendarView.Day -> DayPages(day, planned, ::turn, onOpen, onPhotos)
            CalendarView.Tasks -> TasksPage(today, onSheet)
        }
    }
}

private class PlannedActs(
    val today: LocalDate,
    val onSheet: (Sheet) -> Unit,
    val onShow: (Screen) -> Unit,
    val onAdded: (NewTask, TaskEntity) -> Unit,
) {
    fun openDay(day: LocalDate) = onShow(Screen.Calendar(CalendarView.Day, "$day", opened = true))

    fun add(app: ArzaApp, day: LocalDate, task: NewTask) =
        app.add(task) { made -> if (made.properties.dueDate != "$day") onAdded(task, made) }
}

@Composable
private fun LeftUnsaved(onSheet: (Sheet) -> Unit) {
    val app = LocalContext.current.arza
    val left by app.events.all.collectAsState()
    for ((key, event) in left) {
        NoticeBox(
            if (event.form.title.isBlank()) "An event wasn't saved" else "“${event.form.title}” wasn't saved",
            Modifier.padding(horizontal = PageMargin, vertical = 4.dp),
        ) {
            OutlineButton(onClick = { app.events.drop(key) }) { Text("Drop it") }
            MainButton(onClick = { onSheet(Sheet.Event(EventTarget(id = event.event, key = key))) }) { Text("Open it") }
        }
    }
}

@Composable
private fun rememberLeaves(step: Step, day: LocalDate, today: LocalDate, onTurn: (LocalDate) -> Unit): PagerState {
    val at = MIDDLE + step.between(today, day).toInt()
    val pager = rememberPagerState(initialPage = at) { 2 * MIDDLE }
    val shown by rememberUpdatedState(at)
    val chosen by rememberUpdatedState(day)
    val turn by rememberUpdatedState(onTurn)
    LaunchedEffect(at) {
        if (pager.targetPage == at) return@LaunchedEffect
        if (abs(pager.targetPage - at) == 1) pager.animateScrollToPage(at) else pager.scrollToPage(at)
    }
    LaunchedEffect(pager) {
        snapshotFlow { pager.settledPage }.drop(1).collect { if (it != shown) turn(chosen.plus((it - shown).toLong(), step.unit)) }
    }
    return pager
}

private fun PagerState.dayAt(step: Step, today: LocalDate, page: Int = targetPage): LocalDate =
    today.plus((page - MIDDLE).toLong(), step.unit)

@Composable
private fun LeavesHead(label: String, pager: PagerState, onToday: (() -> Unit)?) {
    val scope = rememberCoroutineScope()
    Column(Modifier.widthIn(max = PageWidth).fillMaxWidth()) {
        Stepper(label, onStep = { scope.launch { pager.animateScrollToPage(pager.targetPage + it.toInt()) } }) {
            if (onToday != null) SmallButton("Today", Modifier.padding(start = 8.dp), onClick = onToday)
        }
    }
}

@Composable
private fun rememberSchedule(from: LocalDate, until: LocalDate): Pair<Answer<List<ScheduleItem>>, Answered<List<ScheduleItem>>> {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.schedule(from, until))
    val now by answer.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    return answer to remember(now, pending) { now.copy(value = now.value?.holding(guessed(pending))) }
}

private fun LazyListScope.head(answer: Answer<*>, now: Answered<*>) = top {
    Column {
        ZoneNotice()
        OutOfDate(answer, now)
    }
}

@Composable
private fun MonthPage(day: LocalDate, acts: PlannedActs, onTurn: (LocalDate) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val today = acts.today
    val pager = rememberLeaves(Step.Month, day, today, onTurn)
    val month = YearMonth.from(pager.dayAt(Step.Month, today))
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LeavesHead(
        if (isWide()) monthName(month) else shortMonth(month),
        pager,
        onToday = { onTurn(today) }.takeIf { month != YearMonth.from(today) },
    )

    val weeks = weeksOf(YearMonth.from(day))
    val (answer, now) = rememberSchedule(weeks.first(), weeks.last().plusDays(WEEK))
    val minute = rememberNow()
    val zone = ZoneId.systemDefault()
    val lines = remember(now.value, minute, day, zone) { now.value?.let { linesOf(it, zone, day, minute) } }
    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize().imePadding(), contentPadding = pagePadding(0)) {
        head(answer, now)
        item(key = "grid") {
            Column(Modifier.bleed(8.dp)) {
                Row(Modifier.fillMaxWidth().clearAndSetSemantics {}) {
                    for (at in weeks.first().let { first -> List(WEEK.toInt()) { first.plusDays(it.toLong()) } }) Text(
                        weekday(at).take(2),
                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                        color = colors.mutedText,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.weight(1f).padding(bottom = 4.dp),
                    )
                }
                HorizontalPager(pager, Modifier.animateContentSize(), verticalAlignment = Alignment.Top, key = { it }) { page ->
                    MonthGrid(YearMonth.from(pager.dayAt(Step.Month, today, page)), day, today, onTurn)
                }
            }
        }
        item(key = "day") {
            HorizontalDivider(Modifier.padding(top = 4.dp, bottom = 6.dp).bleed(PageMargin), color = colors.border)
            SectionTitle(dayInWords(day), onClick = { acts.openDay(day) })
        }
        if (lines == null) item(key = "waiting") { NotYet(answer, now) }
        items(lines.orEmpty(), key = { it.key }) { DayLine(it, onSheet = acts.onSheet, onTick = app::complete) }
        item(key = "add $day") { QuickAddField(day, "Add a task to this day", { acts.add(app, day, it) }, Modifier.padding(top = 8.dp)) }
    }
}

@Composable
private fun MonthGrid(month: YearMonth, chosen: LocalDate, today: LocalDate, onPick: (LocalDate) -> Unit) {
    val weeks = remember(month) { weeksOf(month) }
    val (_, now) = rememberSchedule(weeks.first(), weeks.last().plusDays(WEEK))
    val zone = ZoneId.systemDefault()
    val planned = remember(now.value, zone) { plannedByDay(now.value.orEmpty(), zone, weeks.first(), weeks.last().plusDays(WEEK - 1)) }
    Column {
        for (week in weeks) {
            Row(Modifier.fillMaxWidth()) {
                for (at in 0 until WEEK) {
                    val date = week.plusDays(at)
                    MonthDay(date, date.month == month.month, date == chosen, date == today, planned[date].orEmpty(), Modifier.weight(1f)) {
                        onPick(date)
                    }
                }
            }
        }
    }
}

@Composable
private fun MonthDay(
    date: LocalDate,
    inMonth: Boolean,
    chosen: Boolean,
    now: Boolean,
    planned: List<Entity>,
    modifier: Modifier,
    onPick: () -> Unit,
) {
    val colors = LocalArzaColors.current
    val paper = MaterialTheme.colorScheme.background
    val ink = MaterialTheme.colorScheme.onBackground
    Column(
        modifier
            .selectable(selected = chosen, interactionSource = null, indication = null, onClick = onPick)
            .semantics(mergeDescendants = true) {
                contentDescription = dayInWords(date) + if (planned.isEmpty()) "" else ", ${counted(planned.size)} planned"
            }
            .heightIn(min = 48.dp)
            .padding(top = 3.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Box(
            Modifier.size(grown(32.dp).coerceAtMost(46.dp))
                .clip(CircleShape)
                .background(if (!chosen) Color.Transparent else if (now) colors.rubric else ink),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                date.dayOfMonth.toString(),
                style =
                    MaterialTheme.typography.bodyMedium.copy(fontWeight = if (now || chosen) FontWeight.SemiBold else FontWeight.Normal),
                color = if (chosen) paper else if (now) colors.rubric else if (inMonth) ink else colors.mutedText,
                maxLines = 1,
                modifier = Modifier.clearAndSetSemantics {},
            )
        }
        Row(Modifier.height(5.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            for (item in planned.take(MOST_DOTS)) Box(
                Modifier.size(4.5.dp).clip(CircleShape).background(if (item is TaskEntity) colors.faint else colors.azurite)
            )
        }
    }
}

@Composable
private fun WeekPages(day: LocalDate, acts: PlannedActs, onTurn: (LocalDate) -> Unit) {
    val today = acts.today
    val pager = rememberLeaves(Step.Week, day, today, onTurn)
    val week = weekOf(pager.dayAt(Step.Week, today))
    val end = week.plusDays(WEEK - 1)
    val label = if (isWide()) daysInWords(week, end) else "${dayAndMonth(week)} – ${dayAndMonth(end)}"
    LeavesHead(label, pager, onToday = { onTurn(today) }.takeIf { week != weekOf(today) })
    HorizontalPager(pager, Modifier.fillMaxSize(), key = { it }) { page ->
        WeekList(weekOf(pager.dayAt(Step.Week, today, page)), acts, shown = page == pager.settledPage)
    }
}

@Composable
private fun WeekList(week: LocalDate, acts: PlannedActs, shown: Boolean) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val (answer, now) = rememberSchedule(week, week.plusDays(WEEK))
    val minute = rememberNow()
    val zone = ZoneId.systemDefault()
    val days = remember(week) { List(WEEK.toInt()) { week.plusDays(it.toLong()) } }
    val lines = remember(now.value, minute, zone, days) { now.value?.let { all -> days.associateWith { linesOf(all, zone, it, minute) } } }
    val list = rememberLazyListState()
    if (shown) ToTop { list.animateScrollToItem(0) }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize(), contentPadding = pagePadding(0)) {
            head(answer, now)
            if (lines == null) item(key = "waiting") { NotYet(answer, now) }
            lines?.forEach { (day, on) ->
                item(key = "$day") {
                    if (day != week) HorizontalDivider(Modifier.padding(vertical = 4.dp), color = colors.border)
                    Row(
                        Modifier.fillMaxWidth().clip(RowShape).clickable { acts.openDay(day) }.heightIn(min = 48.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        val style = MaterialTheme.typography.titleSmall
                        val plain = style.copy(fontWeight = FontWeight.Normal)
                        Text(
                            if (day == acts.today) "Today" else weekday(day),
                            style = if (on.isEmpty()) plain else style,
                            color =
                                if (day == acts.today) colors.rubric
                                else if (on.isEmpty()) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                        )
                        Text(dayAndMonth(day), style = plain, color = colors.mutedText, modifier = Modifier.weight(1f))
                        Icon(Lucide.ChevronRight, null, tint = colors.mutedText, modifier = Modifier.size(18.dp))
                    }
                }
                items(on, key = { "$day ${it.key}" }) { DayLine(it, onSheet = acts.onSheet, onTick = app::complete) }
            }
        }
    }
}

@Composable
private fun DayPages(
    day: LocalDate,
    acts: PlannedActs,
    onTurn: (LocalDate) -> Unit,
    onOpen: (Entity) -> Unit,
    onPhotos: (List<PhotoItem>, Int) -> Unit,
) {
    val app = LocalContext.current.arza
    val today = acts.today
    val pager = rememberLeaves(Step.Day, day, today, onTurn)
    val at = pager.dayAt(Step.Day, today)
    LeavesHead(
        if (isWide()) dayInWords(at) else "${weekday(at).take(3)} ${shortDay(at)}",
        pager,
        onToday = { onTurn(today) }.takeIf { at != today },
    )
    HorizontalPager(pager, Modifier.fillMaxSize(), key = { it }) { page ->
        val date = pager.dayAt(Step.Day, today, page)
        DayPage(
            date,
            today,
            shown = page == pager.settledPage,
            onSheet = acts.onSheet,
            onAdd = { acts.add(app, date, it) },
            onOpen = onOpen,
            onPhotos = onPhotos,
        )
    }
}
