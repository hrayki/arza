package app.arza.ui

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.OffsetDateTime
import java.time.YearMonth
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.time.temporal.TemporalAccessor
import java.util.Locale

private const val WEEK = 7

private fun written(pattern: String) = DateTimeFormatter.ofPattern(pattern, Locale.ENGLISH)

private val clock = written("HH:mm")
private val shortWords = written("d MMM")
private val shortWithYear = written("d MMM yyyy")
private val fullWords = written("d MMMM")
private val fullWithYear = written("d MMMM yyyy")
private val monthAndYear = written("MMM yyyy")
private val monthWords = written("MMMM yyyy")
private val shortWeekday = written("EEE d")
private val dayWords = written("EEEE")
private val dayOfMonth = written("d")

fun counted(n: Number): String = "%,d".format(Locale.ENGLISH, n.toLong())

fun plural(n: Number, one: String, more: String = one + "s"): String = "${counted(n)} ${if (n.toLong() == 1L) one else more}"

fun dateIn(text: String?): LocalDate? = text?.let { runCatching { LocalDate.parse(it.take(10)) }.getOrNull() }

fun momentIn(text: String?, zone: ZoneId = ZoneId.systemDefault()): LocalDateTime? = text?.let {
    runCatching { OffsetDateTime.parse(it).atZoneSameInstant(zone).toLocalDateTime() }.getOrNull()
}

private fun near(day: LocalDate, today: LocalDate): String? =
    when (ChronoUnit.DAYS.between(today, day)) {
        0L -> "Today"
        1L -> "Tomorrow"
        -1L -> "Yesterday"
        else -> null
    }

fun timeOf(at: TemporalAccessor): String = clock.format(at)

fun timeIn(text: String?): LocalTime? = text?.let { runCatching { LocalTime.parse(it) }.getOrNull() }

fun shortDay(day: LocalDate, today: LocalDate = LocalDate.now()): String =
    day.format(if (day.year == today.year) shortWords else shortWithYear)

fun fullDay(day: LocalDate, today: LocalDate = LocalDate.now()): String =
    day.format(if (day.year == today.year) fullWords else fullWithYear)

fun dayName(day: LocalDate, today: LocalDate = LocalDate.now()): String =
    near(day, today) ?: if (ChronoUnit.DAYS.between(today, day) in 1 until WEEK) weekday(day) else fullDay(day, today)

fun dayInWords(day: LocalDate, today: LocalDate = LocalDate.now()): String = near(day, today) ?: "${weekday(day)}, ${fullDay(day, today)}"

fun daysAgo(day: LocalDate, today: LocalDate = LocalDate.now()): String {
    val days = ChronoUnit.DAYS.between(day, today)
    return near(day, today)
        ?: when {
            days in 2 until WEEK -> "$days days ago"
            day.year == today.year -> day.format(shortWords)
            else -> day.format(monthAndYear)
        }
}

fun moment(at: LocalDateTime, today: LocalDate = LocalDate.now()): String =
    when (ChronoUnit.DAYS.between(at.toLocalDate(), today)) {
        0L -> timeOf(at)
        1L -> "Yesterday"
        else -> shortDay(at.toLocalDate(), today)
    }

fun moment(text: String?, today: LocalDate = LocalDate.now()): String = momentIn(text)?.let { moment(it, today) }.orEmpty()

fun momentInWords(at: LocalDateTime, today: LocalDate = LocalDate.now()): String {
    val day = at.toLocalDate()
    return "${near(day, today)?.lowercase() ?: fullDay(day, today)} at ${timeOf(at)}"
}

fun momentInWords(text: String?, today: LocalDate = LocalDate.now()): String = momentIn(text)?.let { momentInWords(it, today) }.orEmpty()

fun daysInWords(first: LocalDate, last: LocalDate): String {
    val sameYear = first.year == last.year
    val sameMonth = sameYear && first.month == last.month
    val from = first.format(if (sameMonth) dayOfMonth else if (sameYear) shortWords else shortWithYear)
    return "$from – ${last.format(if (sameMonth) fullWithYear else shortWithYear)}"
}

fun yearsAgo(year: Int, now: Int): String = if (now - year == 1) "A year ago" else "${now - year} years ago"

fun weekday(day: LocalDate): String = day.format(dayWords)

fun weekdayAndDay(day: LocalDate): String = day.format(shortWeekday)

fun dayAndMonth(day: LocalDate): String = day.format(shortWords)

fun monthName(month: YearMonth): String = month.format(monthWords)

fun shortMonth(month: YearMonth): String = month.format(monthAndYear)
