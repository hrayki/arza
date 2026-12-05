package app.arza.ui

import app.arza.data.EntityDetail
import app.arza.data.EntitySummary
import app.arza.data.ScheduleItem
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
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private val en = Locale.ENGLISH
private val rfc3339 = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.ROOT)

fun hhmm(t: LocalDateTime): String = t.format(DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT))

fun nextWeek(from: LocalDate): LocalDate = from.with(TemporalAdjusters.next(DayOfWeek.MONDAY))

fun dueLabel(due: String, time: String = "", today: LocalDate = LocalDate.now()): String {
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
    return if (time.isNotBlank()) "$s $time" else s
}

private val repeatUnits = mapOf("daily" to "day", "weekly" to "week", "monthly" to "month", "yearly" to "year")

fun repeatLabel(p: JsonObject): String {
    val rep = p.str("repeat")
    if (rep.isBlank()) return ""
    val every = p.intVal("repeat_every").takeIf { it > 0 } ?: 1
    val unit = repeatUnits[rep] ?: rep
    return if (every == 1) "Every $unit" else "Every $every ${unit}s"
}

data class NewTask(val title: String, val properties: JsonObject)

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

fun parseQuickAdd(input: String, today: LocalDate = LocalDate.now()): NewTask {
    var text = " $input "
    val props = linkedMapOf<String, Any>()
    fun take(re: Regex, fn: (MatchResult) -> Unit) {
        val m = re.find(text) ?: return
        fn(m)
        text = text.replaceFirst(m.value, " ")
    }
    val ci = setOf(RegexOption.IGNORE_CASE)
    take(Regex("""\severy\s+(?:(\d+)\s+)?(day|week|month|year)s?\b""", ci)) { m ->
        props["repeat"] =
            mapOf("day" to "daily", "week" to "weekly", "month" to "monthly", "year" to "yearly")[m.groupValues[2].lowercase()]!!
        val n = m.groupValues[1].toIntOrNull()
        if (n != null && n > 1) props["repeat_every"] = n
    }
    take(Regex("""\s!(high|medium|low|1|2|3)\b""", ci)) { m ->
        val v = m.groupValues[1].lowercase()
        props["priority"] = mapOf("1" to "high", "2" to "medium", "3" to "low")[v] ?: v
    }
    take(Regex("""\s(\d{4}-\d{2}-\d{2})\b""")) { m -> props["due_date"] = m.groupValues[1] }
    take(Regex("""\s(today|tonight)\b""", ci)) { m ->
        props["due_date"] = today.toString()
        if (m.groupValues[1].lowercase() == "tonight" && "due_time" !in props) props["due_time"] = "20:00"
    }
    take(Regex("""\s(tomorrow|tmrw)\b""", ci)) { props["due_date"] = today.plusDays(1).toString() }
    take(Regex("""\snext week\b""", ci)) { props["due_date"] = nextWeek(today).toString() }
    take(Regex("""\s(?:on\s+)?(sun|mon|tue|tues|wed|thu|thur|thurs|fri|sat)(?:day|nesday|sday|urday)?\b""", ci)) { m ->
        props["due_date"] = today.with(TemporalAdjusters.next(weekdays.getValue(m.groupValues[1].lowercase()))).toString()
    }
    take(Regex("""\s(?:at\s+)?(1[0-2]|0?[1-9])(?::([0-5]\d))?\s*([ap])\.?m\.?(?!\w)""", ci)) { m ->
        val hour = (m.groupValues[1].toInt() % 12) + if (m.groupValues[3].lowercase() == "p") 12 else 0
        props["due_time"] = "%02d:%s".format(Locale.ROOT, hour, m.groupValues[2].ifBlank { "00" })
    }
    take(Regex("""\s(?:at\s+)?([01]?\d|2[0-3]):([0-5]\d)\b""")) { m ->
        props["due_time"] = "${m.groupValues[1].padStart(2, '0')}:${m.groupValues[2]}"
    }
    if ("due_time" in props) props.putIfAbsent("due_date", today.toString())
    if ("repeat" in props && "due_date" !in props) props["due_date"] = today.toString()
    val title = text.replace(Regex("""\s+"""), " ").trim().ifBlank { input.trim() }
    return NewTask(
        title,
        buildJsonObject {
            props.forEach { (k, v) ->
                when (v) {
                    is Int -> put(k, v)
                    else -> put(k, v.toString())
                }
            }
        },
    )
}

private val priorityRank = mapOf("high" to 0, "medium" to 1, "low" to 2)

fun openTasksInOrder(all: List<EntitySummary>): List<EntitySummary> =
    all.filter { !it.properties.bool("done") }
        .sortedWith { a, b ->
            for (k in listOf("due_date", "due_time")) {
                val x = a.properties.str(k)
                val y = b.properties.str(k)
                if (x != y) return@sortedWith if (x.isEmpty()) 1 else if (y.isEmpty()) -1 else x.compareTo(y)
            }
            val pa = priorityRank[a.properties.str("priority")] ?: 3
            val pb = priorityRank[b.properties.str("priority")] ?: 3
            if (pa != pb) return@sortedWith pa - pb
            b.updatedAt.compareTo(a.updatedAt)
        }

fun doneTasksInOrder(all: List<EntitySummary>): List<EntitySummary> =
    all.filter { it.properties.bool("done") }.sortedByDescending { it.properties.str("completed_at") }.take(200)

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

private fun localOf(iso: String, zone: ZoneId): LocalDateTime? = runCatching {
    OffsetDateTime.parse(iso).atZoneSameInstant(zone).toLocalDateTime()
}
    .getOrNull()

fun toCalEvent(e: ScheduleItem, zone: ZoneId = ZoneId.systemDefault()): CalEvent? {
    val p = e.properties
    val recurring = e.repeat.isNotBlank()
    val key = if (recurring && e.date.isNotBlank()) "${e.id}:${e.date}" else e.id
    if (p.bool("all_day") && p.str("start_date").isNotBlank()) {
        val first = runCatching { LocalDate.parse(p.str("start_date")) }.getOrNull() ?: return null
        val last = runCatching { LocalDate.parse(p.str("end_date")) }.getOrNull() ?: first
        val start = runCatching { LocalDate.parse(e.date) }.getOrNull() ?: first
        val span = ChronoUnit.DAYS.between(first, last).coerceAtLeast(0)
        return CalEvent(
            key,
            e.id,
            recurring,
            e.title,
            true,
            start.atStartOfDay(),
            start.plusDays(span + 1).atStartOfDay(),
            p.str("location"),
        )
    }
    val start = localOf(e.start.ifBlank { p.str("start") }, zone) ?: return null
    val end = localOf(e.end.ifBlank { p.str("end") }, zone) ?: start
    return CalEvent(key, e.id, recurring, e.title, false, start, end, p.str("location"))
}

fun taskEvent(t: EntitySummary): CalEvent? {
    val due = runCatching { LocalDate.parse(t.properties.str("due_date")) }.getOrNull() ?: return null
    val recurring = t.properties.str("repeat").isNotBlank()
    val time = runCatching { LocalTime.parse(t.properties.str("due_time")) }.getOrNull()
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

data class AgendaEntry(val at: String, val task: EntitySummary? = null, val event: CalEvent? = null)

fun upcomingGroups(openTasks: List<EntitySummary>, events: List<CalEvent>, today: LocalDate): List<Pair<String, List<AgendaEntry>>> {
    val todayKey = today.toString()
    val groups = linkedMapOf<String, MutableList<AgendaEntry>>()
    for (t in openTasks) {
        val due = t.properties.str("due_date")
        val time = t.properties.str("due_time")
        val key = if (due.isBlank()) "~" else if (due < todayKey) "!" else due
        groups.getOrPut(key) { mutableListOf() } += AgendaEntry(if (time.isNotBlank()) "1$time" else "2", task = t)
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
    val repeat: String = "",
    val repeatEvery: Int = 1,
    val repeatUntil: String = "",
) {
    fun properties(zone: ZoneId = ZoneId.systemDefault(), forCreate: Boolean = false): JsonObject {
        val values = linkedMapOf<String, Any?>()
        values["location"] = location.trim().ifBlank { null }
        if (repeat.isNotBlank()) {
            values["repeat"] = repeat
            values["repeat_every"] = repeatEvery.coerceAtLeast(1)
            values["repeat_until"] = repeatUntil.ifBlank { null }
        } else {
            values["repeat"] = null
        }
        if (allDay) {
            values["all_day"] = true
            values["start_date"] = startDate
            values["end_date"] = if (endDate < startDate) startDate else endDate
        } else {
            val start = LocalDateTime.of(LocalDate.parse(startDate), LocalTime.parse(startTime))
            var end = LocalDateTime.of(LocalDate.parse(endDate.ifBlank { startDate }), LocalTime.parse(endTime))
            if (end.isBefore(start)) end = start.plusHours(1)
            values["all_day"] = false
            values["start"] = start.atZone(zone).format(rfc3339)
            values["end"] = end.atZone(zone).format(rfc3339)
        }
        return buildJsonObject {
            values.forEach { (k, v) ->
                when {
                    v == null -> if (!forCreate) put(k, JsonNull)
                    v is Boolean -> put(k, v)
                    v is Int -> put(k, v)
                    else -> put(k, JsonPrimitive(v.toString()))
                }
            }
        }
    }

    companion object {
        fun blank(day: LocalDate): EventForm = EventForm(startDate = day.toString(), endDate = day.toString())

        fun from(entity: EntityDetail, zone: ZoneId = ZoneId.systemDefault()): EventForm {
            val p = entity.properties
            val item =
                ScheduleItem(
                    id = entity.id,
                    kind = "event",
                    title = entity.title,
                    start = p.str("start"),
                    end = p.str("end"),
                    repeat = p.str("repeat"),
                    properties = p,
                )
            val ev = toCalEvent(item, zone)
            val start = ev?.start ?: LocalDateTime.now(zone)
            val end = if (ev == null) start.plusHours(1) else if (ev.allDay) ev.end.minusDays(1) else ev.end
            return EventForm(
                title = entity.title,
                allDay = ev?.allDay ?: false,
                startDate = start.toLocalDate().toString(),
                startTime = if (ev?.allDay == true) "09:00" else hhmm(start),
                endDate = end.toLocalDate().toString(),
                endTime = if (ev?.allDay == true) "10:00" else hhmm(end),
                location = p.str("location"),
                notes = entity.body.orEmpty(),
                repeat = p.str("repeat"),
                repeatEvery = p.intVal("repeat_every").takeIf { it > 0 } ?: 1,
                repeatUntil = p.str("repeat_until"),
            )
        }
    }
}
