package app.arza.ui

import app.arza.data.Entity
import app.arza.data.EventEntity
import app.arza.data.Home
import app.arza.data.ScheduleItem
import app.arza.data.TaskEntity
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale

private const val DAYS_AHEAD = 7L
private const val MOST_COMING = 5
private const val HINT_WITHIN = 6 * 60L

private fun words(pattern: String) = DateTimeFormatter.ofPattern(pattern, Locale.ENGLISH)

private val clockWords = words("HH:mm")
private val shortDay = words("d MMM")
private val weekDay = words("EEE d")
private val monthWords = words("MMM yyyy")

enum class LineState {
    Later,
    Next,
    Now,
    Over,
    Late,
}

data class Line(
    val key: String,
    val item: Entity,
    val time: String,
    val until: String = "",
    val state: LineState = LineState.Later,
    val hint: String = "",
)

data class Late(val task: TaskEntity, val due: String)

data class Coming(val item: EventEntity, val day: String, val time: String)

data class DayPlan(val day: LocalDate, val lines: List<Line>, val overdue: List<Late>, val coming: List<Coming>)

private class Placed<T>(val at: String, val it: T)

private class Span(val first: LocalDate, val last: LocalDate, val start: ZonedDateTime? = null, val end: ZonedDateTime? = null)

private fun date(text: String?): LocalDate? = runCatching { LocalDate.parse(text.orEmpty()) }.getOrNull()

private fun moment(text: String?, zone: ZoneId): ZonedDateTime? = runCatching {
    OffsetDateTime.parse(text.orEmpty()).atZoneSameInstant(zone)
}
    .getOrNull()

private fun spanOf(entry: ScheduleItem, event: EventEntity, zone: ZoneId): Span? {
    val p = event.properties
    val from = date(p.startDate)
    if (p.allDay && from != null) {
        val first = date(entry.date) ?: from
        val days = date(p.endDate)?.let { ChronoUnit.DAYS.between(from, it) } ?: 0
        return Span(first, first.plusDays(days))
    }
    val start = moment(entry.start ?: p.start, zone) ?: return null
    val end = moment(entry.end ?: p.end, zone) ?: start
    val last = end.toLocalDate().let { if (end.toLocalTime() == LocalTime.MIDNIGHT && end > start) it.minusDays(1) else it }
    return Span(start.toLocalDate(), last, start, end)
}

fun startsIn(minutes: Long): String =
    when {
        minutes < 1 -> "now"
        minutes < 60 -> "in $minutes min"
        minutes % 60 == 0L -> "in ${minutes / 60} h"
        else -> "in ${minutes / 60} h ${minutes % 60} min"
    }

private fun lateSince(due: LocalDate, today: LocalDate): String {
    val days = ChronoUnit.DAYS.between(due, today)
    return when {
        days == 1L -> "Yesterday"
        days < 7 -> "$days days ago"
        due.year == today.year -> due.format(shortDay)
        else -> due.format(monthWords)
    }
}

private fun eventLine(event: EventEntity, span: Span, day: LocalDate, now: ZonedDateTime): Placed<Line> {
    val line = Line("${event.id} ${span.first}", event, "All day")
    val lastDay = span.last.format(shortDay)
    val (start, end) = span.start to span.end
    if (start == null || end == null || (span.first < day && span.last > day))
        return Placed("0", line.copy(until = if (span.last > day) "until $lastDay" else ""))
    val state =
        when {
            end <= now -> LineState.Over
            start <= now -> LineState.Now
            else -> LineState.Later
        }
    val ends = end.format(clockWords)
    if (span.first < day) return Placed("1", line.copy(time = "until $ends", state = state))
    val until = if (end == start) "" else "until ${if (span.last > day) "$lastDay, " else ""}$ends"
    val time = start.format(clockWords)
    return Placed("3$time", line.copy(time = time, until = until, state = state))
}

private fun taskLine(task: TaskEntity, clock: String): Placed<Line> {
    val time = task.properties.dueTime.orEmpty()
    val state =
        when {
            task.properties.done -> LineState.Over
            time.isNotEmpty() && time <= clock -> LineState.Late
            else -> LineState.Later
        }
    return Placed(if (time.isEmpty()) "2" else "3$time", Line(task.id, task, time, state = state))
}

private fun withNext(lines: List<Line>, clock: LocalTime): List<Line> {
    val next = lines.indexOfFirst { it.state == LineState.Later && it.time.firstOrNull()?.isDigit() == true }
    return lines.mapIndexed { i, line ->
        when {
            line.state == LineState.Now -> line.copy(hint = "now")
            i != next -> line
            else -> {
                val wait = ChronoUnit.MINUTES.between(clock, LocalTime.parse(line.time))
                line.copy(state = LineState.Next, hint = if (wait <= HINT_WITHIN) startsIn(wait) else "")
            }
        }
    }
}

private fun Home.zone(): ZoneId = runCatching { ZoneId.of(timeZone) }.getOrDefault(ZoneId.systemDefault())

fun dayPlan(home: Home, at: Instant): DayPlan {
    val zone = home.zone()
    val now = at.atZone(zone)
    val day = now.toLocalDate()
    val clock = now.toLocalTime().truncatedTo(ChronoUnit.MINUTES)

    val lines = mutableListOf<Placed<Line>>()
    val coming = mutableListOf<Placed<Coming>>()
    for (entry in home.schedule) {
        val event = entry.item as? EventEntity ?: continue
        val span = spanOf(entry, event, zone) ?: continue
        if (day in span.first..span.last) lines += eventLine(event, span, day, now)
        else if (span.first > day && span.first <= day.plusDays(DAYS_AHEAD)) {
            val time = span.start?.format(clockWords).orEmpty()
            val name = if (span.first == day.plusDays(1)) "Tomorrow" else span.first.format(weekDay)
            coming += Placed("${span.first}$time", Coming(event, name, time))
        }
    }
    val overdue = mutableListOf<TaskEntity>()
    for (task in (home.schedule.mapNotNull { it.item as? TaskEntity } + home.overdue).associateBy { it.id }.values) {
        val due = date(task.properties.dueDate) ?: continue
        if (due == day) lines += taskLine(task, clock.format(clockWords)) else if (due < day && !task.properties.done) overdue += task
    }
    val today = lines.mapTo(hashSetOf()) { it.it.item.id }
    return DayPlan(
        day,
        withNext(lines.sortedBy { it.at }.map { it.it }, clock),
        overdue
            .sortedByDescending { "${it.properties.dueDate} ${it.properties.dueTime.orEmpty()}" }
            .map { Late(it, lateSince(LocalDate.parse(it.properties.dueDate), day)) },
        coming.sortedBy { it.at }.map { it.it }.filter { today.add(it.item.id) }.take(MOST_COMING),
    )
}
