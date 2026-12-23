package app.arza.ui

import app.arza.data.BookEntity
import app.arza.data.BookMetadata
import app.arza.data.BookProperties
import app.arza.data.SeriesEntity
import app.arza.data.SeriesItem
import app.arza.data.SeriesKind
import app.arza.data.SeriesView
import app.arza.data.TitleStatus
import org.junit.Assert.assertEquals
import org.junit.Test

class LibraryShelfTest {
    private fun book(id: String, title: String, status: TitleStatus, day: Int) =
        ShelfItem(
            BookEntity(
                id = id,
                title = title,
                createdAt = "2026-10-%02dT12:00:00Z".format(day),
                properties = BookProperties(status = status),
                metadata = BookMetadata(year = 2000),
            )
        )

    private val saga =
        listOf(
            book("b1", "One", TitleStatus.Done, 10),
            book("b2", "Two", TitleStatus.Done, 11),
            book("b3", "Three", TitleStatus.InProgress, 12),
            book("b4", "Four", TitleStatus.Want, 13),
            book("b5", "Five", TitleStatus.Want, 30),
        )
    private val loose = listOf(book("x1", "Alone", TitleStatus.Done, 20), book("x2", "Solo", TitleStatus.Want, 25))
    private val lonely = book("s1", "Only one", TitleStatus.Want, 5)

    private fun view(id: String, title: String, members: List<ShelfItem>, collapse: Boolean = true) =
        SeriesView(
            series = SeriesEntity(id = id, title = title),
            kind = SeriesKind.Book,
            collapse = collapse,
            items = members.mapIndexed { i, m -> SeriesItem(m.entity, position = i + 1.0) },
        )

    private val all = saga + loose + lonely
    private val series = listOf(view("sg", "Saga", saga), view("sl", "Single", listOf(lonely)))

    @Test
    fun aCollapsedSeriesIsOneCardSortedLikeTheTitlesAroundIt() {
        val shelf = buildShelf(all, series, null, ShelfSort.Added)
        assertEquals(listOf("Saga", "Solo", "Alone", "Only one"), shelf.map { it.name() })
        val card = (shelf.first() as ShelfEntry.Series).series
        assertEquals(2 to 5, card.done to card.members.size)
        assertEquals("Reading: Three", standing(card))
    }

    @Test
    fun underAStatusFilterTheCardSaysHowManyMatchAndSortsByThem() {
        val shelf = buildShelf(all, series, TitleStatus.Done, ShelfSort.Added)
        assertEquals(listOf("Alone", "Saga"), shelf.map { it.name() })
        val card = (shelf.last() as ShelfEntry.Series).series
        assertEquals(listOf("One", "Two"), card.matching.map { it.item.entity.title })
    }

    @Test
    fun aSeriesNobodyCollapsedShowsItsTitlesOneByOne() {
        val shelf = buildShelf(all, listOf(view("sg", "Saga", saga, collapse = false)), null, ShelfSort.Title)
        assertEquals(listOf("Alone", "Five", "Four", "One", "Only one", "Solo", "Three", "Two"), shelf.map { it.name() })
    }

    @Test
    fun whenNothingIsUnderwayTheCardShowsWhatIsNext() {
        val idle = saga.map { if (it.status == TitleStatus.InProgress) book(it.id, it.entity.title, TitleStatus.Want, 12) else it }
        val card = (buildShelf(idle, listOf(view("sg", "Saga", idle)), null, ShelfSort.Added).single() as ShelfEntry.Series).series
        assertEquals("Next: Three", standing(card))
    }

    @Test
    fun whatIsDoneIsByTheYearItWasFinishedLastFirst() {
        fun done(id: String, day: String?) =
            ShelfItem(BookEntity(id = id, title = id, properties = BookProperties(status = TitleStatus.Done, finishedOn = day)))
        val years =
            byYearFinished(listOf(done("a", "2025-02-01"), done("b", null), done("c", "2026-01-03"), done("d", "2025-11-30")) + loose[1])
        assertEquals(
            listOf("2026" to "c", "2025" to "da", "" to "b"),
            years.map { (year, items) -> year to items.joinToString("") { it.id } },
        )
    }

    private fun ShelfEntry.name() =
        when (this) {
            is ShelfEntry.Title -> item.entity.title
            is ShelfEntry.Series -> series.view.series.title
        }
}
