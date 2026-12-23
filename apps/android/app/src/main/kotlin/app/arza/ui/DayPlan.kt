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
import java.time.temporal.ChronoUnit

private const val DAYS_AHEAD = 7L
private const val MOST_COMING = 5
private const val HINT_WITHIN = 6 * 60L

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

private fun instant(text: String?, zone: ZoneId): ZonedDateTime? = runCatching {
    OffsetDateTime.parse(text.orEmpty()).atZoneSameInstant(zone)
}
    .getOrNull()

private fun spanOf(entry: ScheduleItem, event: EventEntity, zone: ZoneId): Span? {
    val p = event.properties
    val from = dateIn(p.startDate)
    if (p.allDay && from != null) {
        val first = dateIn(entry.date) ?: from
        val days = dateIn(p.endDate)?.let { ChronoUnit.DAYS.between(from, it) } ?: 0
        return Span(first, first.plusDays(days))
    }
    val start = instant(entry.start ?: p.start, zone) ?: return null
    val end = instant(entry.end ?: p.end, zone) ?: start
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

private fun eventLine(event: EventEntity, span: Span, day: LocalDate, now: ZonedDateTime): Placed<Line> {
    val line = Line("${event.id} ${span.start?.toInstant() ?: span.first}", event, "All day")
    val lastDay = shortDay(span.last, day)
    val (start, end) = span.start to span.end
    if (start == null || end == null || (span.first < day && span.last > day))
        return Placed("0", line.copy(until = if (span.last > day) "until $lastDay" else ""))
    val state =
        when {
            end <= now -> LineState.Over
            start <= now -> LineState.Now
            else -> LineState.Later
        }
    val ends = timeOf(end)
    if (span.first < day) return Placed("1", line.copy(time = "until $ends", state = state))
    val until = if (end == start) "" else "until ${if (span.last > day) "$lastDay, " else ""}$ends"
    val time = timeOf(start)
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

private fun List<Placed<Line>>.inOrder() = sortedBy { it.at }.map { it.it }

fun linesOf(schedule: List<ScheduleItem>, zone: ZoneId, day: LocalDate, at: Instant): List<Line> {
    val now = at.atZone(zone)
    val today = now.toLocalDate() == day
    val clock = if (today) timeOf(now) else ""
    val seen = if (today) now else Instant.EPOCH.atZone(zone)
    val lines = schedule.mapNotNull { entry ->
        when (val item = entry.item) {
            is TaskEntity -> if (item.properties.dueDate == "$day") taskLine(item, clock) else null
            is EventEntity -> spanOf(entry, item, zone)?.takeIf { day in it.first..it.last }?.let { eventLine(item, it, day, seen) }
            else -> null
        }
    }
    return if (today) withNext(lines.inOrder(), now.toLocalTime().truncatedTo(ChronoUnit.MINUTES)) else lines.inOrder()
}

fun plannedByDay(schedule: List<ScheduleItem>, zone: ZoneId, from: LocalDate, to: LocalDate): Map<LocalDate, List<Entity>> {
    val days = mutableMapOf<LocalDate, MutableList<Entity>>()
    fun put(day: LocalDate, item: Entity) = days.getOrPut(day) { mutableListOf() }.add(item)
    for (entry in schedule) {
        val event = entry.item as? EventEntity ?: continue
        val span = spanOf(entry, event, zone) ?: continue
        var day = maxOf(span.first, from)
        while (day <= minOf(span.last, to)) {
            put(day, event)
            day = day.plusDays(1)
        }
    }
    for (entry in schedule) {
        val task = entry.item as? TaskEntity ?: continue
        if (!task.properties.done) dateIn(task.properties.dueDate)?.takeIf { it in from..to }?.let { put(it, task) }
    }
    return days
}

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
            val time = span.start?.let(::timeOf).orEmpty()
            val name = if (span.first == day.plusDays(1)) "Tomorrow" else weekdayAndDay(span.first)
            coming += Placed("${span.first}$time", Coming(event, name, time))
        }
    }
    val overdue = mutableListOf<TaskEntity>()
    for (task in (home.schedule.mapNotNull { it.item as? TaskEntity } + home.overdue).associateBy { it.id }.values) {
        val due = dateIn(task.properties.dueDate) ?: continue
        if (due == day) lines += taskLine(task, timeOf(clock)) else if (due < day && !task.properties.done) overdue += task
    }
    val today = lines.mapTo(hashSetOf()) { it.it.item.id }
    return DayPlan(
        day,
        withNext(lines.inOrder(), clock),
        overdue
            .sortedByDescending { "${it.properties.dueDate} ${it.properties.dueTime.orEmpty()}" }
            .map { Late(it, daysAgo(LocalDate.parse(it.properties.dueDate), day)) },
        coming.sortedBy { it.at }.map { it.it }.filter { today.add(it.item.id) }.take(MOST_COMING),
    )
}
