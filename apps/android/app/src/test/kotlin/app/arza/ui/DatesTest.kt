package app.arza.ui

import app.arza.data.wire
import java.io.File
import java.time.LocalDate
import java.time.LocalDateTime
import kotlinx.serialization.Serializable
import org.junit.Assert.assertEquals
import org.junit.Test

class DatesTest {
    @Serializable
    private data class Day(val of: String, val short: String, val full: String, val name: String, val words: String, val ago: String)

    @Serializable private data class Moment(val of: String, val moment: String, val words: String)

    @Serializable private data class Span(val from: String, val to: String, val says: String)

    @Serializable private data class Count(val of: Int, val one: String, val says: String)

    @Serializable
    private data class Examples(
        val now: String,
        val days: List<Day>,
        val moments: List<Moment>,
        val spans: List<Span>,
        val counts: List<Count>,
    )

    @Test
    fun datesAndCountsReadTheSameAsOnTheWeb() {
        val examples = wire.decodeFromString<Examples>(File("../../../testdata/dates.json").readText())
        val today = LocalDateTime.parse(examples.now).toLocalDate()
        for (day in examples.days) {
            val at = LocalDate.parse(day.of)
            val said = Day(day.of, shortDay(at, today), fullDay(at, today), dayName(at, today), dayInWords(at, today), daysAgo(at, today))
            assertEquals(day, said)
        }
        for (moment in examples.moments) {
            val at = LocalDateTime.parse(moment.of)
            assertEquals(moment, Moment(moment.of, moment(at, today), momentInWords(at, today)))
        }
        for (span in examples.spans) assertEquals(span.says, daysInWords(LocalDate.parse(span.from), LocalDate.parse(span.to)))
        for (count in examples.counts) assertEquals(count.says, plural(count.of, count.one))
    }
}
