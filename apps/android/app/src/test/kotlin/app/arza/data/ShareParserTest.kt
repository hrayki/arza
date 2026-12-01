package app.arza.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ShareParserTest {
    @Test
    fun parsesArticleUrlWithSubject() {
        val res = ShareParser.parseText("The Craft of Note-Taking", "https://example.org/craft-notes.")
        assertEquals("https://example.org/craft-notes", res.url)
        assertEquals("The Craft of Note-Taking", res.title)
        assertEquals(".", res.body)
    }

    @Test
    fun parsesInlineTextAndUrlWithoutSubject() {
        val res = ShareParser.parseText(null, "Great essay on libraries https://blog.example.com/lib?id=42")
        assertEquals("https://blog.example.com/lib?id=42", res.url)
        assertEquals("Great essay on libraries", res.title)
        assertEquals("Great essay on libraries", res.body)
    }

    @Test
    fun parsesPlainTextWithoutUrl() {
        val res = ShareParser.parseText("", "Buy espresso beans\nAlso pick up oat milk")
        assertNull(res.url)
        assertEquals("Buy espresso beans", res.title)
        assertEquals("Buy espresso beans\nAlso pick up oat milk", res.body)
    }
}
