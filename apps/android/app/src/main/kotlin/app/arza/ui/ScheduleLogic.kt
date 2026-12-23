package app.arza.ui

import app.arza.data.EntityChange
import app.arza.data.EventEntity
import app.arza.data.EventProperties
import app.arza.data.Repeat
import app.arza.data.TaskProperties
import app.arza.data.eventChange
import app.arza.data.taskChange
import java.time.Duration
import java.time.Instant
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

private val rfc3339 = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.ROOT)

fun dueLabel(due: String, time: String? = null, today: LocalDate = LocalDate.now()): String =
    listOfNotNull(dateIn(due)?.let { dayName(it, today) } ?: due, time).joinToString(" ")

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

fun plannedAs(p: TaskProperties): JsonObject = taskChange {
    dueDate = p.dueDate
    dueTime = p.dueTime
    timeZone = p.timeZone
    repeat = p.repeat
    repeatEvery = p.repeatEvery
    repeatUntil = p.repeatUntil
}

fun plannedAs(p: EventProperties): JsonObject = eventChange {
    allDay = p.allDay
    if (p.allDay) {
        startDate = p.startDate
        endDate = p.endDate
    } else {
        start = p.start
        end = p.end
    }
    remindMinutesBefore = p.remindMinutesBefore
    repeat = p.repeat
    repeatEvery = p.repeatEvery
    repeatUntil = p.repeatUntil
}

private class Times(val allDay: Boolean, val start: LocalDateTime, val end: LocalDateTime)

private fun timesOf(event: EventEntity, zone: ZoneId): Times? {
    val p = event.properties
    if (p.allDay) {
        val first = dateIn(p.startDate) ?: return null
        val last = dateIn(p.endDate) ?: first
        return Times(true, first.atStartOfDay(), maxOf(first, last).atStartOfDay())
    }
    val start = momentIn(p.start, zone) ?: return null
    return Times(false, start, momentIn(p.end, zone) ?: start)
}

fun EventEntity.on(day: LocalDate, zone: ZoneId = ZoneId.systemDefault()): EventEntity {
    val p = properties
    if (p.allDay) {
        val days = dateIn(p.startDate)?.let { ChronoUnit.DAYS.between(it, day) } ?: return this
        return copy(properties = p.copy(startDate = "$day", endDate = dateIn(p.endDate)?.plusDays(days)?.toString()))
    }
    val was = instantIn(p.start) ?: return this
    val start = day.atTime(was.atZone(zone).toLocalTime()).atZone(zone)
    val end = instantIn(p.end)?.let { start.plus(Duration.between(was, it)) }
    return copy(properties = p.copy(start = start.format(rfc3339), end = end?.format(rfc3339)))
}

private fun instantIn(text: String?): Instant? = text?.let { runCatching { OffsetDateTime.parse(it).toInstant() }.getOrNull() }

const val USUAL_REMINDER = 30
const val ON_THE_DAY = 0
private const val HOUR = 60
private const val DAY = 24 * HOUR

fun remindLabel(minutes: Int?, allDay: Boolean): String {
    fun count(n: Int, unit: String) = "${plural(n, unit)} before"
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
                title = after.title.trim().takeIf { it != title.trim() },
                body = after.notes.takeIf { it != notes },
                properties = if (changed.isEmpty()) null else JsonObject(changed),
            )
        return change.takeIf { it != EntityChange() }
    }

    fun withChanges(before: EventForm, after: EventForm): EventForm {
        fun fields(form: EventForm) = everyField.encodeToJsonElement(serializer(), form) as JsonObject
        val (was, now) = fields(before.asKept()) to fields(after.asKept())
        val changed = fields(after).filterKeys { was[it] != now[it] }
        return everyField.decodeFromJsonElement(serializer(), JsonObject(fields(this) + changed))
    }

    private fun asKept() = copy(title = title.trim(), location = location.trim())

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
                startTime = timeOf(from),
                endDate = to.toLocalDate().toString(),
                endTime = timeOf(to),
                remind = if (start == null) ON_THE_DAY else USUAL_REMINDER,
            )
        }

        fun from(event: EventEntity, zone: ZoneId = ZoneId.systemDefault()): EventForm {
            val p = event.properties
            val ev = timesOf(event, zone)
            val start = ev?.start ?: LocalDateTime.now(zone)
            val end = ev?.end ?: start.plusHours(1)
            return EventForm(
                title = event.title,
                allDay = ev?.allDay ?: false,
                startDate = start.toLocalDate().toString(),
                startTime = if (ev?.allDay == true) "09:00" else timeOf(start),
                endDate = end.toLocalDate().toString(),
                endTime = if (ev?.allDay == true) "10:00" else timeOf(end),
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
