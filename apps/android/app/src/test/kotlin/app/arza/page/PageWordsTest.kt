package app.arza.page

import app.arza.data.Edit
import app.arza.data.EditServer
import app.arza.data.Edits
import app.arza.data.Entity
import app.arza.data.Failure
import app.arza.data.MemoryShelf
import app.arza.data.NoteEntity
import app.arza.data.Trouble
import kotlin.random.Random
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test

private class Notebook(body: String) : EditServer {
    var note = NoteEntity(id = "n", title = "Plan", body = body, version = 1)

    fun write(change: Edit): NoteEntity {
        note = note.copy(title = change.title ?: note.title, body = change.body ?: note.body, version = note.version + 1)
        return note
    }

    override suspend fun save(id: String, change: Edit, version: Int, item: Entity) = write(change)

    override suspend fun read(id: String) = note

    override fun explain(error: Exception) = Trouble(Failure.Refused, error.toString())
}

private fun wordsIn(text: String) = text.split(Regex("""\s+"""))

private class FakePage(edits: Edits, doc: Int) {
    private val inbox = ArrayDeque<ToPage>()
    private val outbox = ArrayDeque<FromPage.Typed>()
    private val unheard = mutableListOf<Pair<Int, String>>()
    private var seq = 0
    private var revision = edits.now.value.replaced
    val app = PageWords(edits, doc, inbox::add)
    var text = edits.now.value.body

    val quiet
        get() = inbox.isEmpty() && outbox.isEmpty()

    fun type(at: Int, words: String) = tell(text, text.replaceRange(at, at, words))

    private fun tell(before: String, after: String) {
        text = after
        unheard += ++seq to before
        outbox += FromPage.Typed(1, seq, revision, body = after)
    }

    fun appHears(): String? = outbox.removeFirstOrNull()?.also(app::typed)?.body

    fun pageHears() {
        when (val told = inbox.removeFirstOrNull()) {
            is ToPage.Heard -> unheard.removeAll { it.first <= told.seq }
            is ToPage.Words -> {
                unheard.removeAll { it.first <= told.after }
                revision = told.revision
                val before = unheard.firstOrNull()?.second
                unheard.clear()
                if (before == null) text = told.body else tell(told.body, carried(before, text, told.body))
            }
            else -> {}
        }
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
class PageWordsTest {
    private fun TestScope.pass(ms: Long) {
        advanceTimeBy(ms)
        runCurrent()
    }

    @Test
    fun noWordIsLostHoweverLateEachSideHearsAndWheneverThePageDies() {
        repeat(600) { seed ->
            val dice = Random(seed)
            runTest {
                val there = Notebook("one two three\nfour five")
                val edits =
                    Edits("n", backgroundScope, there, MemoryShelf(), clock = { testScheduler.currentTime }).also { it.seen(there.note) }
                var doc = 1
                var page = FakePage(edits, doc)
                val written = mutableSetOf<String>()
                val reached = mutableSetOf<String>()

                fun write() = "w${written.size}".also { written += it }

                fun between(text: String) = (0..text.length).filter { it == text.length || text[it].isWhitespace() }.random(dice)

                fun hear() {
                    page.appHears()?.let { body -> reached += written intersect wordsIn(body).toSet() }
                }

                repeat(80) {
                    when (dice.nextInt(20)) {
                        in 0..6 -> page.type(between(page.text), " ${write()}")
                        in 7..11 -> hear()
                        in 12..15 -> page.pageHears()
                        16 -> pass(dice.nextLong(1_500))
                        17,
                        18 ->
                            if (!edits.unsaved) {
                                val body = there.note.body.orEmpty()
                                val at = between(body)
                                val word = write().also { reached += it }
                                edits.seen(there.write(Edit(body = body.replaceRange(at, at, " $word"))))
                                page.app.changed(edits.now.value)
                            }
                        else -> {
                            page.app.ended()
                            page = FakePage(edits, ++doc)
                        }
                    }
                }
                while (!page.quiet) {
                    hear()
                    page.pageHears()
                }
                pass(60_000)
                val body = there.note.body.orEmpty()
                assertEquals("seed $seed", body, page.text)
                val kept = wordsIn(body).groupingBy { it }.eachCount()
                assertEquals("seed $seed", emptyMap<String, Int>(), reached.associateWith { kept[it] ?: 0 }.filterValues { it != 1 })
            }
        }
    }

    @Test
    fun aTitleAndWordsThatWereStillOnTheirWayWhenThePageDiedAreBothKept() = runTest {
        val there = Notebook("milk")
        val edits = Edits("n", backgroundScope, there, MemoryShelf(), clock = { testScheduler.currentTime }).also { it.seen(there.note) }
        val page = PageWords(edits, 1) {}
        val before = edits.now.value.replaced
        edits.seen(there.write(Edit(body = "milk\neggs")))
        page.changed(edits.now.value)
        page.typed(FromPage.Typed(1, 1, before, body = "oat milk"))
        page.typed(FromPage.Typed(1, 2, before, title = "Shopping"))
        page.ended()
        pass(60_000)
        assertEquals("Shopping" to "oat milk\neggs", there.note.title to there.note.body)
    }
}
