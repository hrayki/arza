package app.arza.ui

import app.arza.data.EntitySummary
import app.arza.data.SeriesItemEntry
import app.arza.data.SeriesView
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.junit.Assert.assertEquals
import org.junit.Test

class LibraryShelfTest {
    private fun book(id: String, title: String, status: String, created: Long, year: Int = 2000) =
        ShelfItem(
            EntitySummary(
                id = id,
                type = "book",
                title = title,
                properties = buildJsonObject { if (status.isNotEmpty()) put("status", status) },
                metadata = buildJsonObject { put("year", year) },
            ),
            createdAt = created,
        )

    private val saga =
        listOf(
            book("b1", "One", "done", 10),
            book("b2", "Two", "done", 11),
            book("b3", "Three", "in_progress", 12),
            book("b4", "Four", "want", 13),
            book("b5", "Five", "want", 50),
        )
    private val loose = listOf(book("x1", "Alone", "done", 30), book("x2", "Solo", "want", 40))
    private val lonely = book("s1", "Only one", "want", 5)

    private fun view(id: String, title: String, members: List<ShelfItem>, collapse: Boolean = true) =
        SeriesView(
            series = EntitySummary(id = id, type = "series", title = title),
            kind = "book",
            collapse = collapse,
            items = members.mapIndexed { i, m -> SeriesItemEntry(m.entity, position = i + 1.0) },
        )

    private val all = saga + loose + lonely
    private val series = listOf(view("sg", "Saga", saga), view("sl", "Single", listOf(lonely)))

    @Test
    fun aCollapsedSeriesIsOneCardSortedLikeTheTitlesAroundIt() {
        val shelf = buildShelf(all, series, "all", ShelfSort.Added)
        assertEquals(listOf("Saga", "Solo", "Alone", "Only one"), shelf.map { it.name() })
        val card = (shelf.first() as ShelfEntry.Series).series
        assertEquals("5 books · 2 read", countLine(card, filtered = false))
        assertEquals("in_progress" to "Reading: Three", nextLine(card))
    }

    @Test
    fun underAStatusFilterTheCardSaysHowManyMatchAndSortsByThem() {
        val shelf = buildShelf(all, series, "done", ShelfSort.Added)
        assertEquals(listOf("Alone", "Saga"), shelf.map { it.name() })
        val card = (shelf.last() as ShelfEntry.Series).series
        assertEquals("2 of 5 books", countLine(card, filtered = true))
    }

    @Test
    fun aSeriesNobodyCollapsedShowsItsTitlesOneByOne() {
        val shelf = buildShelf(all, listOf(view("sg", "Saga", saga, collapse = false)), "all", ShelfSort.Title)
        assertEquals(listOf("Alone", "Five", "Four", "One", "Only one", "Solo", "Three", "Two"), shelf.map { it.name() })
    }

    @Test
    fun whenNothingIsUnderwayTheCardShowsWhatIsNext() {
        val idle = saga.map { if (it.status == "in_progress") book(it.id, it.entity.title, "want", it.createdAt) else it }
        val card = (buildShelf(idle, listOf(view("sg", "Saga", idle)), "all", ShelfSort.Added).single() as ShelfEntry.Series).series
        assertEquals("want" to "Next: Three", nextLine(card))
    }

    private fun ShelfEntry.name() =
        when (this) {
            is ShelfEntry.Title -> item.entity.title
            is ShelfEntry.Series -> series.view.series.title
        }
}
