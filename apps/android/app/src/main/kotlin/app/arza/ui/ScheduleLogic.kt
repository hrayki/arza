package app.arza.ui

import app.arza.data.EntityChange
import app.arza.data.EventEntity
import app.arza.data.EventProperties
import app.arza.data.Repeat
import app.arza.data.ScheduleItem
import app.arza.data.TaskEntity
import app.arza.data.eventChange
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject

private val en = Locale.ENGLISH
private val rfc3339 = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.ROOT)

fun hhmm(t: LocalDateTime): String = t.format(DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT))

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

const val USUAL_REMINDER = 30
const val ON_THE_DAY = 0
private const val HOUR = 60
private const val DAY = 24 * HOUR

fun remindLabel(minutes: Int?, allDay: Boolean): String {
    fun count(n: Int, unit: String) = "$n $unit${if (n == 1) "" else "s"} before"
    return when {
        minutes == null -> "No reminder"
        allDay && minutes == ON_THE_DAY -> "On the day at 09:00"
        allDay && minutes == DAY -> "The day before at 09:00"
        minutes == 0 -> "At the start"
        minutes % DAY == 0 -> count(minutes / DAY, "day")
        minutes % HOUR == 0 -> count(minutes / HOUR, "hour")
        else -> count(minutes, "minute")
    }
}

private fun usualReminder(allDay: Boolean) = if (allDay) ON_THE_DAY else USUAL_REMINDER

private fun remindersOf(allDay: Boolean) = if (allDay) listOf(ON_THE_DAY, DAY) else listOf(0, 10, 30, HOUR, DAY)

fun reminderChoices(allDay: Boolean, chosen: Int?, saved: Int?): List<Pair<Int?, String>> {
    val own = saved.takeIf { it !in remindersOf(true) && it !in remindersOf(false) }
    val minutes = (remindersOf(allDay) + listOfNotNull(chosen, own)).distinct().sorted()
    return (listOf<Int?>(null) + minutes).map { it to remindLabel(it, allDay) }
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
    val remind: Int? = null,
) {
    fun switched(allDay: Boolean): EventForm {
        val onlyThere = remind in remindersOf(this.allDay) && remind !in remindersOf(allDay)
        val moves = allDay != this.allDay && (remind == usualReminder(this.allDay) || onlyThere)
        return copy(allDay = allDay, remind = if (moves) usualReminder(allDay) else remind)
    }

    fun properties(zone: ZoneId = ZoneId.systemDefault()): EventProperties {
        val common =
            EventProperties(
                location = location.trim().ifBlank { null },
                remindMinutesBefore = remind,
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

    fun changesTo(after: EventForm, zone: ZoneId = ZoneId.systemDefault()): EntityChange? {
        val was = change(zone)
        val changed = after.change(zone).filter { (key, value) -> was[key] != value }
        val change =
            EntityChange(
                title = after.title.trim().takeIf { after.title != title },
                body = after.notes.takeIf { it != notes },
                properties = if (changed.isEmpty()) null else JsonObject(changed),
            )
        return change.takeIf { it != EntityChange() }
    }

    fun withChanges(before: EventForm, after: EventForm): EventForm {
        fun fields(form: EventForm) = everyField.encodeToJsonElement(serializer(), form) as JsonObject
        val was = fields(before)
        val changed = fields(after).filter { (key, value) -> was[key] != value }
        return everyField.decodeFromJsonElement(serializer(), JsonObject(fields(this) + changed))
    }

    private fun change(zone: ZoneId): JsonObject {
        val now = properties(zone)
        return eventChange {
            allDay = now.allDay
            location = now.location
            remindMinutesBefore = now.remindMinutesBefore
            repeat = now.repeat
            repeatEvery = now.repeatEvery
            repeatUntil = now.repeatUntil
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
        private val everyField = Json { encodeDefaults = true }

        fun blank(day: LocalDate, start: LocalTime? = null): EventForm {
            val from = day.atTime(start ?: LocalTime.of(9, 0))
            val to = from.plusHours(1)
            return EventForm(
                allDay = start == null,
                startDate = from.toLocalDate().toString(),
                startTime = hhmm(from),
                endDate = to.toLocalDate().toString(),
                endTime = hhmm(to),
                remind = if (start == null) ON_THE_DAY else USUAL_REMINDER,
            )
        }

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
                remind = p.remindMinutesBefore,
            )
        }
    }
}
