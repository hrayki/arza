package app.arza.data

import org.junit.Assert.assertEquals
import org.junit.Test

class SharedTextTest {
    @Test
    fun aLinkIsFoundWholeAndNothingSharedIsDropped() {
        val cases =
            listOf(
                ("The Craft of Note-Taking" to "https://example.org/craft-notes.") to
                    SharedText("https://example.org/craft-notes", "The Craft of Note-Taking", "https://example.org/craft-notes."),
                (null to "https://en.wikipedia.org/wiki/Dune_(novel)") to
                    SharedText(
                        "https://en.wikipedia.org/wiki/Dune_(novel)",
                        "en.wikipedia.org/wiki/Dune_(novel)",
                        "https://en.wikipedia.org/wiki/Dune_(novel)",
                    ),
                (null to "Great essay on libraries (https://blog.example.com/lib?id=42)") to
                    SharedText(
                        "https://blog.example.com/lib?id=42",
                        "Great essay on libraries",
                        "Great essay on libraries (https://blog.example.com/lib?id=42)",
                    ),
                (null to "“To be”\nhttps://example.org/play\nact 3") to
                    SharedText("https://example.org/play", "“To be”", "“To be”\nhttps://example.org/play\nact 3"),
                ("" to "Buy espresso beans\nAlso pick up oat milk") to
                    SharedText(null, "Buy espresso beans", "Buy espresso beans\nAlso pick up oat milk"),
                (null to "Buy espresso beans") to SharedText(null, "Buy espresso beans", ""),
            )
        for ((shared, expected) in cases) assertEquals(expected, sharedText(shared.first, shared.second))
    }
}
