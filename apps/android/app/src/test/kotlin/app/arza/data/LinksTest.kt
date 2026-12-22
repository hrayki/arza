package app.arza.data

import org.junit.Assert.assertEquals
import org.junit.Test

class LinksTest {
    @Test
    fun aTypedAddressIsALinkAndWordsAreNot() {
        val typed =
            mapOf(
                "https://example.com/a?b=c" to "https://example.com/a?b=c",
                " http://example.com " to "http://example.com",
                "www.example.com" to "https://www.example.com",
                "blog.example.com/2026/post" to "https://blog.example.com/2026/post",
                "example.com" to null,
                "notes.txt" to null,
                "read https://example.com/a" to null,
                "and/or" to null,
                "https://localhost" to null,
            )
        assertEquals(typed, typed.mapValues { linkIn(it.key) })
    }

    @Test
    fun aSharedLinkKeepsWhatBelongsToItAndLeavesTheSentence() {
        val shared =
            mapOf(
                "https://en.wikipedia.org/wiki/Dune_(novel)" to "https://en.wikipedia.org/wiki/Dune_(novel)",
                "Read this (https://example.org/a)." to "https://example.org/a",
                "See https://en.wikipedia.org/wiki/Dune_(novel), it's good" to "https://en.wikipedia.org/wiki/Dune_(novel)",
                "“https://example.org/craft-notes.”" to "https://example.org/craft-notes",
                "https://example.com/[x]" to "https://example.com/[x]",
                "Great essay https://blog.example.com/lib?id=42 on libraries" to "https://blog.example.com/lib?id=42",
                "No link here" to null,
            )
        assertEquals(shared, shared.mapValues { firstLinkIn(it.key) })
    }
}
