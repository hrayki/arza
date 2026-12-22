package app.arza.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class ArrangeTest {
    private data class Named(override val label: String) : Offered {
        override val key = label
    }

    private fun offered(typed: String, found: List<String> = emptyList(), dated: Boolean = false, link: Boolean = false) =
        arrange(
                typed,
                dated,
                Offers(
                    pages = listOf("Calendar", "Music", "Notes").map(::Named),
                    commands = listOf("New note", "New folder", "Light or dark").map(::Named),
                    found = found.map(::Named),
                    article = if (link) Named("Save article") else null,
                    task = Named("task"),
                    others = listOf("note", "event").map(::Named),
                    lookUps = listOf("movie", "book").map(::Named),
                ),
            )
            .flatMap { group -> group.rows.map { it.label } }

    @Test
    fun theFirstRowIsTheLikeliestWant() {
        val first =
            mapOf(
                    "finds what is there under those words" to offered("dune", listOf("Dune", "Dune Messiah")),
                    "adds a note when nothing is found" to offered("holiday ideas"),
                    "adds a task when a date was read" to offered("pay rent tomorrow", listOf("Pay rent 2025"), dated = true),
                    "opens an item named exactly that" to offered("Dinner tonight", listOf("Dinner tonight"), dated = true),
                    "goes to a page by the start of its name" to offered("cal", listOf("Calorie list")),
                    "runs a command by what it makes" to offered("folder", listOf("A folder of maps")),
                    "saves a link" to offered("https://example.com/a", listOf("https://example.com/a"), link = true),
                )
                .mapValues { it.value.first() }
        assertEquals(
            mapOf(
                "finds what is there under those words" to "Dune",
                "adds a note when nothing is found" to "note",
                "adds a task when a date was read" to "task",
                "opens an item named exactly that" to "Dinner tonight",
                "goes to a page by the start of its name" to "Calendar",
                "runs a command by what it makes" to "New folder",
                "saves a link" to "Save article",
            ),
            first,
        )
        assertEquals(listOf("Dune", "note", "task", "event", "movie", "book"), offered("dune", listOf("Dune")))
    }
}
