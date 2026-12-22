package app.arza.ui

import app.arza.data.EventEntity
import app.arza.data.EventProperties
import app.arza.data.NewTask
import app.arza.data.Priority
import app.arza.data.Repeat
import app.arza.data.ScheduleItem
import app.arza.data.TaskEntity
import app.arza.data.TaskProperties
import app.arza.data.eventChange
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.time.temporal.TemporalAdjusters
import java.util.Locale
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

private val en = Locale.ENGLISH
private val rfc3339 = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.ROOT)

fun hhmm(t: LocalDateTime): String = t.format(DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT))

fun nextWeek(from: LocalDate): LocalDate = from.with(TemporalAdjusters.next(DayOfWeek.MONDAY))

fun dueLabel(due: String, time: String? = null, today: LocalDate = LocalDate.now()): String {
    val d = runCatching { LocalDate.parse(due.take(10)) }.getOrNull() ?: return due
    val diff = ChronoUnit.DAYS.between(today, d)
    val s =
        when {
            diff == 0L -> "Today"
            diff == 1L -> "Tomorrow"
            diff == -1L -> "Yesterday"
            diff < -1 && diff > -7 -> "${-diff} days ago"
            diff > 1 && diff < 7 -> d.format(DateTimeFormatter.ofPattern("EEEE", en))
            d.year == today.year -> d.format(DateTimeFormatter.ofPattern("MMM d", en))
            else -> d.format(DateTimeFormatter.ofPattern("MMM d, yyyy", en))
        }
    return if (time != null) "$s $time" else s
}

val Repeat.unit: String
    get() =
        when (this) {
            Repeat.Daily -> "day"
            Repeat.Weekly -> "week"
            Repeat.Monthly -> "month"
            Repeat.Yearly -> "year"
        }

fun repeatLabel(repeat: Repeat?, every: Int?): String =
    when {
        repeat == null -> ""
        every == null || every <= 1 -> "Every ${repeat.unit}"
        else -> "Every $every ${repeat.unit}s"
    }

private val weekdays =
    mapOf(
        "sun" to DayOfWeek.SUNDAY,
        "mon" to DayOfWeek.MONDAY,
        "tue" to DayOfWeek.TUESDAY,
        "tues" to DayOfWeek.TUESDAY,
        "wed" to DayOfWeek.WEDNESDAY,
        "thu" to DayOfWeek.THURSDAY,
        "thur" to DayOfWeek.THURSDAY,
        "thurs" to DayOfWeek.THURSDAY,
        "fri" to DayOfWeek.FRIDAY,
        "sat" to DayOfWeek.SATURDAY,
    )

fun parseQuickAdd(input: String, today: LocalDate = LocalDate.now(), zone: ZoneId = ZoneId.systemDefault()): NewTask {
    var text = " $input "
    var repeat: Repeat? = null
    var every: Int? = null
    var priority: Priority? = null
    var due: String? = null
    var time: String? = null
    fun take(re: Regex, fn: (MatchResult) -> Unit) {
        val m = re.find(text) ?: return
        fn(m)
        text = text.replaceFirst(m.value, " ")
    }
    val ci = setOf(RegexOption.IGNORE_CASE)
    take(Regex("""\severy\s+(?:(\d+)\s+)?(day|week|month|year)s?\b""", ci)) { m ->
        repeat = Repeat.entries.find { it.unit == m.groupValues[2].lowercase() }
        every = m.groupValues[1].toIntOrNull()?.takeIf { it > 1 }
    }
    take(Regex("""\s!(high|medium|low|1|2|3)\b""", ci)) { m ->
        priority =
            when (m.groupValues[1].lowercase()) {
                "high",
                "1" -> Priority.High
                "medium",
                "2" -> Priority.Medium
                else -> Priority.Low
            }
    }
    take(Regex("""\s(\d{4}-\d{2}-\d{2})\b""")) { m -> due = m.groupValues[1] }
    take(Regex("""\s(today|tonight)\b""", ci)) { m ->
        due = today.toString()
        if (m.groupValues[1].lowercase() == "tonight") time = "20:00"
    }
    take(Regex("""\s(tomorrow|tmrw)\b""", ci)) { due = today.plusDays(1).toString() }
    take(Regex("""\snext week\b""", ci)) { due = nextWeek(today).toString() }
    take(Regex("""\s(?:on\s+)?(sun|mon|tue|tues|wed|thu|thur|thurs|fri|sat)(?:day|nesday|sday|urday)?\b""", ci)) { m ->
        due = today.with(TemporalAdjusters.next(weekdays.getValue(m.groupValues[1].lowercase()))).toString()
    }
    take(Regex("""\s(?:at\s+)?(1[0-2]|0?[1-9])(?::([0-5]\d))?\s*([ap])\.?m\.?(?!\w)""", ci)) { m ->
        val hour = (m.groupValues[1].toInt() % 12) + if (m.groupValues[3].lowercase() == "p") 12 else 0
        time = "%02d:%s".format(Locale.ROOT, hour, m.groupValues[2].ifBlank { "00" })
    }
    take(Regex("""\s(?:at\s+)?([01]?\d|2[0-3]):([0-5]\d)\b""")) { m -> time = "${m.groupValues[1].padStart(2, '0')}:${m.groupValues[2]}" }
    if (due == null && (time != null || repeat != null)) due = today.toString()
    return NewTask(
        title = text.replace(Regex("""\s+"""), " ").trim().ifBlank { input.trim() },
        properties =
            TaskProperties(
                dueDate = due,
                dueTime = time,
                timeZone = if (time != null) zone.id else null,
                priority = priority,
                repeat = repeat,
                repeatEvery = every,
            ),
    )
}

fun openTasksInOrder(all: List<TaskEntity>): List<TaskEntity> =
    all.filter { !it.properties.done }
        .sortedWith(
            compareBy<TaskEntity, String?>(nullsLast()) { it.properties.dueDate }
                .thenBy(nullsLast()) { it.properties.dueTime }
                .thenByDescending { it.properties.priority?.ordinal ?: -1 }
                .thenByDescending { it.updatedAt }
        )

fun doneTasksInOrder(all: List<TaskEntity>): List<TaskEntity> =
    all.filter { it.properties.done }.sortedByDescending { it.properties.completedAt.orEmpty() }.take(200)

data class CalEvent(
    val key: String,
    val id: String,
    val recurring: Boolean,
    val title: String,
    val allDay: Boolean,
    val start: LocalDateTime,
    val end: LocalDateTime,
    val location: String = "",
    val task: Boolean = false,
)

private fun dateOf(day: String?): LocalDate? = day?.let { runCatching { LocalDate.parse(it) }.getOrNull() }

private fun localOf(iso: String?, zone: ZoneId): LocalDateTime? = iso?.let {
    runCatching { OffsetDateTime.parse(it).atZoneSameInstant(zone).toLocalDateTime() }.getOrNull()
}

fun toCalEvent(e: EventEntity, at: ScheduleItem? = null, zone: ZoneId = ZoneId.systemDefault()): CalEvent? {
    val p = e.properties
    val recurring = p.repeat != null
    val key = if (recurring && at?.date != null) "${e.id}:${at.date}" else e.id
    val location = p.location.orEmpty()
    if (p.allDay && p.startDate != null) {
        val first = dateOf(p.startDate) ?: return null
        val last = dateOf(p.endDate) ?: first
        val start = dateOf(at?.date) ?: first
        val span = ChronoUnit.DAYS.between(first, last).coerceAtLeast(0)
        return CalEvent(key, e.id, recurring, e.title, true, start.atStartOfDay(), start.plusDays(span + 1).atStartOfDay(), location)
    }
    val start = localOf(at?.start ?: p.start, zone) ?: return null
    val end = localOf(at?.end ?: p.end, zone) ?: start
    return CalEvent(key, e.id, recurring, e.title, false, start, end, location)
}

fun taskEvent(t: TaskEntity): CalEvent? {
    val p = t.properties
    val due = dateOf(p.dueDate) ?: return null
    val recurring = p.repeat != null
    val time = p.dueTime?.let { runCatching { LocalTime.parse(it) }.getOrNull() }
    return if (time != null) {
        val s = due.atTime(time)
        CalEvent("task:${t.id}", t.id, recurring, t.title, false, s, s.plusMinutes(30), task = true)
    } else {
        CalEvent("task:${t.id}", t.id, recurring, t.title, true, due.atStartOfDay(), due.plusDays(1).atStartOfDay(), task = true)
    }
}

fun onDay(e: CalEvent, d: LocalDate): Boolean {
    val dayStart = d.atStartOfDay()
    val dayEnd = d.plusDays(1).atStartOfDay()
    if (e.start == e.end) return !e.start.isBefore(dayStart) && e.start.isBefore(dayEnd)
    return e.start.isBefore(dayEnd) && e.end.isAfter(dayStart)
}

val eventOrder =
    Comparator<CalEvent> { a, b ->
        if (a.allDay != b.allDay) return@Comparator if (a.allDay) -1 else 1
        a.start.compareTo(b.start).takeIf { it != 0 } ?: a.title.compareTo(b.title)
    }

data class AgendaEntry(val at: String, val task: TaskEntity? = null, val event: CalEvent? = null)

fun upcomingGroups(openTasks: List<TaskEntity>, events: List<CalEvent>, today: LocalDate): List<Pair<String, List<AgendaEntry>>> {
    val todayKey = today.toString()
    val groups = linkedMapOf<String, MutableList<AgendaEntry>>()
    for (t in openTasks) {
        val due = t.properties.dueDate
        val key = if (due == null) "~" else if (due < todayKey) "!" else due
        groups.getOrPut(key) { mutableListOf() } += AgendaEntry(t.properties.dueTime?.let { "1$it" } ?: "2", task = t)
    }
    for (e in events) {
        val day = e.start.toLocalDate().toString()
        val key = if (day < todayKey) todayKey else day
        groups.getOrPut(key) { mutableListOf() } += AgendaEntry(if (e.allDay || day < todayKey) "0" else "1${hhmm(e.start)}", event = e)
    }
    fun rank(k: String) = if (k == "!") "0" else if (k == "~") "2" else "1$k"
    return groups.entries.sortedBy { rank(it.key) }.map { (k, v) -> k to if (k == "!" || k == "~") v.toList() else v.sortedBy { it.at } }
}

fun groupTitle(key: String, today: LocalDate): Pair<String, String> =
    when (key) {
        "!" -> "Overdue" to ""
        "~" -> "No date" to ""
        else -> {
            val d = LocalDate.parse(key)
            val name =
                when (d) {
                    today -> "Today"
                    today.plusDays(1) -> "Tomorrow"
                    else -> d.format(DateTimeFormatter.ofPattern("EEEE", en))
                }
            name to d.format(DateTimeFormatter.ofPattern("d MMM", en))
        }
    }

fun eventWhen(e: CalEvent, day: LocalDate): String {
    val dm = DateTimeFormatter.ofPattern("d MMM", en)
    val started = e.start.toLocalDate().isBefore(day)
    val lastDay = (if (e.allDay) e.end.minusDays(1) else e.end).toLocalDate()
    return when {
        e.allDay -> if (lastDay.isAfter(day)) "All day, until ${lastDay.format(dm)}" else "All day"
        started -> "Until ${if (lastDay.isAfter(day)) e.end.format(dm) + ", " else ""}${hhmm(e.end)}"
        e.end.isAfter(e.start) -> "${hhmm(e.start)} – ${if (lastDay.isAfter(day)) e.end.format(dm) + ", " else ""}${hhmm(e.end)}"
        else -> hhmm(e.start)
    }
}

@Serializable
data class EventForm(
    val title: String = "",
    val allDay: Boolean = true,
    val startDate: String = "",
    val startTime: String = "09:00",
    val endDate: String = "",
    val endTime: String = "10:00",
    val location: String = "",
    val notes: String = "",
    val repeat: Repeat? = null,
    val repeatEvery: Int = 1,
    val repeatUntil: String? = null,
) {
    fun properties(zone: ZoneId = ZoneId.systemDefault()): EventProperties {
        val common =
            EventProperties(
                location = location.trim().ifBlank { null },
                repeat = repeat,
                repeatEvery = if (repeat != null) repeatEvery.coerceAtLeast(1) else null,
                repeatUntil = if (repeat != null) repeatUntil else null,
            )
        if (allDay) return common.copy(allDay = true, startDate = startDate, endDate = maxOf(startDate, endDate))
        val start = LocalDateTime.of(LocalDate.parse(startDate), LocalTime.parse(startTime))
        val end = LocalDateTime.of(LocalDate.parse(endDate.ifBlank { startDate }), LocalTime.parse(endTime))
        return common.copy(
            start = start.atZone(zone).format(rfc3339),
            end = (if (end.isBefore(start)) start.plusHours(1) else end).atZone(zone).format(rfc3339),
        )
    }

    fun change(zone: ZoneId = ZoneId.systemDefault()): JsonObject {
        val now = properties(zone)
        return eventChange {
            allDay = now.allDay
            location = now.location
            repeat = now.repeat
            if (now.repeat != null) {
                repeatEvery = now.repeatEvery
                repeatUntil = now.repeatUntil
            }
            if (now.allDay) {
                startDate = now.startDate
                endDate = now.endDate
            } else {
                start = now.start
                end = now.end
            }
        }
    }

    companion object {
        fun blank(day: LocalDate): EventForm = EventForm(startDate = day.toString(), endDate = day.toString())

        fun from(event: EventEntity, zone: ZoneId = ZoneId.systemDefault()): EventForm {
            val p = event.properties
            val ev = toCalEvent(event, zone = zone)
            val start = ev?.start ?: LocalDateTime.now(zone)
            val end = if (ev == null) start.plusHours(1) else if (ev.allDay) ev.end.minusDays(1) else ev.end
            return EventForm(
                title = event.title,
                allDay = ev?.allDay ?: false,
                startDate = start.toLocalDate().toString(),
                startTime = if (ev?.allDay == true) "09:00" else hhmm(start),
                endDate = end.toLocalDate().toString(),
                endTime = if (ev?.allDay == true) "10:00" else hhmm(end),
                location = p.location.orEmpty(),
                notes = event.body.orEmpty(),
                repeat = p.repeat,
                repeatEvery = p.repeatEvery ?: 1,
                repeatUntil = p.repeatUntil,
            )
        }
    }
}
