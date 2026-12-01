package app.arza.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownParserTest {
    @Test
    fun parsesBlocksAndTogglesChecklistLine() {
        val md =
            """
            # Reading Notes
            See [Dune](arza:11111111-2222-3333-4444-555555555555) for context.
            - [ ] Finish chapter 4
            - [x] Order edition
            > Fear is the mind-killer.
            """
                .trimIndent()
        val blocks = MarkdownParser.parse(md)
        assertEquals(MarkdownBlock.Heading(1, "Reading Notes"), blocks[0])
        assertTrue(blocks[1] is MarkdownBlock.Paragraph)
        val check0 = blocks[2] as MarkdownBlock.CheckItem
        assertFalse(check0.checked)
        assertEquals("Finish chapter 4", check0.text)
        val check1 = blocks[3] as MarkdownBlock.CheckItem
        assertTrue(check1.checked)
        assertEquals(MarkdownBlock.Quote("Fear is the mind-killer."), blocks[4])

        val toggled = MarkdownParser.toggleCheckLine(md, check0.lineIndex)
        assertTrue(toggled.contains("- [x] Finish chapter 4"))
        assertTrue(toggled.contains("- [x] Order edition"))
    }

    @Test
    fun parsesArzaAndExternalInlineLinks() {
        val tokens = MarkdownParser.parseInline("Read **bold** [Book](arza:abc-123) and [Site](https://example.com)")
        assertEquals(
            listOf(
                InlineToken.Plain("Read "),
                InlineToken.Bold("bold"),
                InlineToken.Plain(" "),
                InlineToken.Link("Book", "arza:abc-123"),
                InlineToken.Plain(" and "),
                InlineToken.Link("Site", "https://example.com"),
            ),
            tokens,
        )
    }

    @Test
    fun convertsArticleHtmlAndStripsScripts() {
        val html =
            """
            <article>
              <script>alert('bad')</script>
              <h1>Paper &amp; Ink</h1>
              <p>A <em>calm</em> reading experience &mdash; everywhere.</p>
              <blockquote>Keep it simple.</blockquote>
              <ul><li>First</li><li>Second</li></ul>
            </article>
            """
                .trimIndent()
        val blocks = MarkdownParser.htmlToBlocks(html)
        assertEquals(MarkdownBlock.Heading(1, "Paper & Ink"), blocks[0])
        assertEquals(MarkdownBlock.Paragraph("A calm reading experience — everywhere."), blocks[1])
        assertEquals(MarkdownBlock.Quote("Keep it simple."), blocks[2])
        assertEquals(MarkdownBlock.Bullet("First"), blocks[3])
        assertEquals(MarkdownBlock.Bullet("Second"), blocks[4])
    }
}
