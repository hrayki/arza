package app.arza.ui

import app.arza.data.PhotoItem
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TimelineTest {
    private val measures = Measures(width = 1000, gap = 4, wanted = 200, heading = 60, label = 28)

    private fun photo(id: String, day: String, width: Int = 1500, height: Int = 1000) =
        PhotoItem(id = id, takenAt = "${day}T12:00:00Z", width = width, height = height)

    private val may = List(40) { photo("may-$it", "2026-05-%02d".format(28 - it / 2)) }
    private val april = listOf(photo("april-0", "2026-04-20"), photo("april-1", "2026-04-02", 800, 1200))

    private fun lay(month: String, count: Int, photos: List<PhotoItem>?) =
        if (photos == null) WaitingMonth(month, count, measures)
        else layMonth(month, photos, measures) { LocalDate.parse(it.takenAt.take(10)) }

    private fun timeline(mays: List<PhotoItem>?) =
        Timeline(listOf(lay("2026-05", 40, mays), lay("2026-04", 2, april), lay("2025-01", 500, null)))

    private fun Timeline.rows() = (0 until size).map(::line).filterIsInstance<PhotoLine.Row>()

    @Test
    fun daysShareRowsAndEveryPhotoIsDrawnOnce() {
        val cells = timeline(may).rows().flatMap { it.cells }
        assertEquals((may + april).map { it.id }, cells.map { it.photo.id })
        assertEquals(
            List(20) { "2026-05-%02d".format(28 - it) } + listOf("2026-04-20", "2026-04-02"),
            cells.mapNotNull { it.begins?.toString() },
        )
        for (row in timeline(may).rows()) assertTrue(row.cells.sumOf { it.width } + 4 * (row.cells.size - 1) <= 1000)
    }

    @Test
    fun everyLineHasItsOwnKeyAndAPlaceFindsItsLine() {
        val timeline = timeline(may)
        assertEquals(timeline.size, (0 until timeline.size).map { timeline.line(it).key }.toSet().size)
        var top = 0
        for (at in 0 until timeline.size) {
            assertEquals(top, timeline.top(at))
            assertEquals(at to 1, timeline.lineAt(top + 1))
            top += timeline.line(at).height
        }
        assertEquals(top, timeline.height)
        assertEquals("2025-01", timeline.part(timeline.size - 1).month)
    }
}
