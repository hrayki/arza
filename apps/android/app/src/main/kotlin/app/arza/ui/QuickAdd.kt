package app.arza.ui

import app.arza.data.NewTask
import app.arza.data.Priority
import app.arza.data.Repeat
import app.arza.data.TaskProperties
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.temporal.TemporalAdjusters
import java.util.Locale

private enum class Said {
    Repeat,
    Priority,
    Date,
    Time,
}

private class Hit(val words: Int, val says: Set<Said>, val tell: (TaskProperties) -> TaskProperties)

private val days = DayOfWeek.entries.associateBy { it.name.lowercase(Locale.ROOT) }
private val shortDays =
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
private val alsoWords = setOf("sun", "mon", "wed", "sat")
private val notADayAfter =
    "the a an some more any no my our your his her their in of under i we he she they it who you that".split(" ").toSet()
private val leaveAfter = "for until till from since before after of to and or & every".split(" ").toSet()
private val priorities =
    mapOf(
        "!1" to Priority.High,
        "!2" to Priority.Medium,
        "!3" to Priority.Low,
        "!high" to Priority.High,
        "!medium" to Priority.Medium,
        "!low" to Priority.Low,
    )

private fun dayOf(word: String?): DayOfWeek? = days[word] ?: shortDays[word]

fun nextWeek(from: LocalDate): LocalDate = from.with(TemporalAdjusters.next(DayOfWeek.MONDAY))

private fun repeatAt(words: List<String>, i: Int, today: LocalDate): Hit? {
    if (words[i] != "every") return null
    val second = words.getOrNull(i + 1).orEmpty()
    val count = if (second == "other") 2 else second.takeIf { it.length <= 3 && it.all(Char::isDigit) }?.toIntOrNull()
    val length = if (count == null) 2 else 3
    val what = words.getOrNull(i + length - 1).orEmpty()
    val every = count?.takeIf { it > 1 }
    Repeat.entries
        .find { it.unit == what.removeSuffix("s") }
        ?.let { repeat ->
            return Hit(length, setOf(Said.Repeat)) { it.copy(repeat = repeat, repeatEvery = every) }
        }
    val day = dayOf(what) ?: return null
    val after = words.getOrNull(i + length)
    if (after in setOf("and", "or", "&") || dayOf(after) != null) return null
    val due = today.with(TemporalAdjusters.nextOrSame(day)).toString()
    return Hit(length, setOf(Said.Repeat, Said.Date)) { it.copy(repeat = Repeat.Weekly, repeatEvery = every, dueDate = due) }
}

private fun priorityAt(words: List<String>, i: Int): Hit? =
    priorities[words[i]]?.let { priority -> Hit(1, setOf(Said.Priority)) { it.copy(priority = priority) } }

private fun dateAt(words: List<String>, i: Int, today: LocalDate): Hit? {
    if (words.getOrNull(i - 1) in leaveAfter) return null
    var at = i
    if (words[at] == "due") at++
    if (words.getOrNull(at) == "on" || words.getOrNull(at) == "by") at++
    val led = at > i
    fun on(date: LocalDate, count: Int, time: String? = null) =
        Hit(at - i + count, setOf(Said.Date)) { it.copy(dueDate = date.toString(), dueTime = it.dueTime ?: time) }
    val word = words.getOrNull(at)
    val following = words.getOrNull(at + 1)
    val followingDay = dayOf(following)
    val day = dayOf(word)
    val written = word?.takeIf { it.length == 10 }?.let { runCatching { LocalDate.parse(it) }.getOrNull() }
    return when {
        word == "today" -> on(today, 1)
        word == "tonight" -> on(today, 1, "20:00")
        word == "tomorrow" || word == "tmrw" -> on(today.plusDays(1), 1)
        written != null -> on(written, 1)
        word == "next" && following == "week" -> on(nextWeek(today), 2)
        word == "next" && followingDay != null -> on(nextWeek(today).with(TemporalAdjusters.nextOrSame(followingDay)), 2)
        word == "this" && followingDay != null -> on(today.with(TemporalAdjusters.nextOrSame(followingDay)), 2)
        led && day != null -> on(today.with(TemporalAdjusters.next(day)), 1)
        else -> null
    }
}

private val meridiem = Regex("""[ap]\.?m""")
private val halfDay = Regex("""(1[0-2]|0?[1-9])(?::([0-5]\d))?([ap])\.?m""")
private val fullDay = Regex("""([01]?\d|2[0-3]):([0-5]\d)""")

private fun timeAt(words: List<String>, i: Int): Hit? {
    if (words.getOrNull(i - 1) in leaveAfter) return null
    val led = if (words[i] == "at" || words[i] == "by") 1 else 0
    val word = words.getOrNull(i + led) ?: return null
    val after = words.getOrNull(i + led + 1)?.takeIf(meridiem::matches)
    fun at(count: Int, hour: Int, minutes: String) =
        Hit(led + count, setOf(Said.Time)) { it.copy(dueTime = "%02d:%s".format(Locale.ROOT, hour, minutes)) }
    halfDay.matchEntire(word + after.orEmpty())?.let { m ->
        val (hour, minutes, half) = m.destructured
        return at(if (after == null) 1 else 2, hour.toInt() % 12 + if (half == "p") 12 else 0, minutes.ifEmpty { "00" })
    }
    return fullDay.matchEntire(word)?.let { m -> at(1, m.groupValues[1].toInt(), m.groupValues[2]) }
}

fun parseQuickAdd(input: String, now: LocalDateTime = LocalDateTime.now(), zone: ZoneId = ZoneId.systemDefault()): NewTask {
    val today = now.toLocalDate()
    val typed = input.trim().split(Regex("""\s+"""))
    val words = typed.map { it.lowercase(Locale.ROOT).trimEnd(',', '.', ';', ':', '!', '?') }
    val read = MutableList<Set<Said>>(typed.size) { emptySet() }
    val said = mutableSetOf<Said>()
    var task = TaskProperties()

    fun take(i: Int, hit: Hit) {
        said += hit.says
        for (word in i until i + hit.words) read[word] = hit.says
        task = hit.tell(task)
    }

    val readers =
        listOf<(Int) -> Hit?>(
            { repeatAt(words, it, today) },
            { priorityAt(words, it) },
            { dateAt(words, it, today) },
            { timeAt(words, it) },
        )
    for (reader in readers) for (i in words.indices) {
        val hit = if (read[i].isEmpty()) reader(i) else null
        if (hit != null && hit.says.none { it in said }) take(i, hit)
    }

    for (i in words.indices) {
        val day = dayOf(words[i])
        if (Said.Date in said) break
        if (day == null || read[i].isNotEmpty() || words.getOrNull(i - 1) in leaveAfter) continue
        val first = read.take(i).all { it.isNotEmpty() }
        val last = read.drop(i + 1).all { it.isNotEmpty() }
        val besideTime = listOf(i - 1, i + 1).any { read.getOrNull(it)?.contains(Said.Time) == true }
        val isWord = words[i] in alsoWords
        val ends = last && !(isWord && (first || words[i - 1] in notADayAfter))
        if (besideTime || (first && !isWord) || ends)
            take(i, Hit(1, setOf(Said.Date)) { it.copy(dueDate = today.with(TemporalAdjusters.next(day)).toString()) })
    }

    val passed = task.dueTime?.let { !LocalTime.parse(it).isAfter(now.toLocalTime().withSecond(0).withNano(0)) } == true
    if (task.dueDate == null && (task.dueTime != null || task.repeat != null))
        task = task.copy(dueDate = today.plusDays(if (passed) 1 else 0).toString())
    if (task.repeat != null && passed && task.dueDate == today.toString())
        task = task.copy(dueDate = today.plusDays(if (task.repeat == Repeat.Weekly) 7 else 1).toString())
    if (task.dueTime != null) task = task.copy(timeZone = zone.id)

    val title = typed.filterIndexed { i, _ -> read[i].isEmpty() }.joinToString(" ").trimEnd(' ', ',', ';', ':', '–', '-')
    return NewTask(title = title.ifBlank { input.trim() }, properties = task)
}

fun NewTask.dueBy(day: LocalDate?): NewTask {
    val p = properties ?: TaskProperties()
    return if (day == null || p.dueDate != null) this else copy(properties = p.copy(dueDate = day.toString()))
}
