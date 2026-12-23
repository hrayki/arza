package app.arza.data

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerTrouble(val failure: Failure) : Exception(failure.name)

class MemoryShelf : Shelf {
    val drafts = mutableMapOf<String, Draft>()

    override fun put(draft: Draft): Boolean {
        drafts[draft.id] = draft
        return true
    }

    override fun clear(id: String) {
        drafts.remove(id)
    }
}

private fun note(body: String, version: Int = 1, title: String = "Groceries") =
    NoteEntity(id = "n", title = title, body = body, version = version)

private class FakeServer : EditServer {
    var item = note("milk")
    var made = 0
    var broken: Failure? = null
    var readBroken = false
    var loseAnswers = false
    val saves = mutableListOf<Edit>()
    var most = 0
    private var atOnce = 0
    private var gate: CompletableDeferred<Unit>? = null

    fun slow(): () -> Unit {
        val opens = CompletableDeferred<Unit>().also { gate = it }
        return {
            gate = null
            opens.complete(Unit)
        }
    }

    fun change(change: Edit = Edit(), locked: Boolean = item.locked): NoteEntity {
        val next = item.with(change.properties)
        item =
            next.copy(
                title = change.title?.trim() ?: next.title,
                body = change.body ?: next.body,
                locked = locked,
                version = next.version + 1,
            )
        return item
    }

    override suspend fun save(id: String, change: Edit, version: Int, item: Entity): Entity {
        saves += change
        most = maxOf(most, ++atOnce)
        try {
            gate?.await()
            broken?.let { throw ServerTrouble(it) }
            if (version > 0 && version != this.item.version) throw ServerTrouble(Failure.Conflict)
            if (version == 0 && made++ == 0) this.item = note("", 0, title = "")
            val saved = if (version == 0 && made > 1) this.item else change(change)
            if (loseAnswers) throw ServerTrouble(Failure.Passing)
            return saved
        } finally {
            atOnce--
        }
    }

    override suspend fun read(id: String): Entity {
        broken?.let { throw ServerTrouble(it) }
        if (readBroken) throw ServerTrouble(Failure.Passing)
        return item
    }

    override fun explain(error: Exception) = Trouble((error as? ServerTrouble)?.failure ?: Failure.Refused, error.toString())
}

@OptIn(ExperimentalCoroutinesApi::class)
class EditsTest {
    private val server = FakeServer()
    private val shelf = MemoryShelf()

    private fun TestScope.edits() = Edits("n", backgroundScope, server, shelf, clock = { testScheduler.currentTime })

    private fun TestScope.opened() = edits().also { it.seen(server.item) }

    private fun Edits.type(vararg bodies: String) = bodies.forEach { edit(Edit(body = it)) }

    private fun pinned(on: Boolean) = JsonObject(mapOf("pinned" to if (on) JsonPrimitive(true) else JsonNull))

    private fun TestScope.pass(ms: Long) {
        advanceTimeBy(ms)
        runCurrent()
    }

    private val Edits.state
        get() = now.value.state

    private val Edits.body
        get() = now.value.body

    private fun TestScope.afterBeingKilled(draft: Draft?): Edits = edits().also { it.restore(checkNotNull(draft) { "nothing was kept" }) }

    @Test
    fun wordsTypedWhileASaveIsRunningGoInTheNextOneNeverBesideIt() = runTest {
        val edits = opened()
        val answer = server.slow()
        edits.type("milk, eggs")
        pass(600)
        edits.type("milk, eggs, b", "milk, eggs, bread")
        assertEquals(SaveState.Saving, edits.state)
        assertEquals("milk, eggs, bread", shelf.drafts["n"]?.mine?.asEdit()?.body)
        answer()
        pass(600)
        assertEquals(listOf("milk, eggs", "milk, eggs, bread"), server.saves.map { it.body })
        assertEquals(1, server.most)
        assertEquals("milk, eggs, bread", server.item.body)
        assertEquals(SaveState.Saved, edits.state)
        assertTrue(shelf.drafts.isEmpty())
    }

    @Test
    fun leavingTheScreenWhileASaveIsRunningStillSavesTheNewestWords() = runTest {
        val edits = opened()
        val answer = server.slow()
        edits.type("one")
        edits.flush()
        edits.type("one two")
        val left = edits.flush()
        answer()
        left.join()
        assertEquals("one two", server.item.body)
        assertEquals(1, server.most)
    }

    @Test
    fun aSaveThatFailsDoesNotPutOlderWordsBackOverNewerOnes() = runTest {
        val edits = opened()
        val answer = server.slow()
        edits.type("one")
        edits.flush()
        edits.type("one two")
        server.broken = Failure.Passing
        answer()
        pass(0)
        assertEquals("one two", edits.body)
        server.broken = null
        pass(2000)
        assertEquals("one two", server.item.body)
    }

    @Test
    fun someoneWhoNeverStopsTypingIsSavedEveryFiveSeconds() = runTest {
        val edits = opened()
        for (i in 1..60) {
            edits.type("x".repeat(i))
            pass(200)
        }
        assertTrue("${server.saves.size} saves in 12 seconds", server.saves.size in 2..3)
    }

    @Test
    fun aTitleTheServerTrimsKeepsItsSpaceWhileItIsTyped() = runTest {
        val edits = opened()
        edits.edit(Edit(title = "Food "))
        pass(600)
        edits.seen(server.item.copy(version = 9))
        assertEquals("Food ", edits.now.value.title)
        assertEquals("Food", server.item.title)
    }

    @Test
    fun aServerThatIsAwayIsAskedLessAndLessOftenAndAtOnceWhenTheConnectionIsBack() = runTest {
        val edits = opened()
        server.broken = Failure.Passing
        edits.type("eggs")
        val tries = mutableListOf<Int>()
        for (second in 0 until 120) {
            val before = server.saves.size
            pass(1000)
            if (server.saves.size > before) tries += second
        }
        assertEquals(listOf(0, 2, 6, 14, 30, 60, 90), tries)
        assertTrue((edits.state as SaveState.Failed).again)
        assertEquals("eggs", shelf.drafts["n"]?.mine?.asEdit()?.body)

        server.broken = null
        edits.wake()
        pass(0)
        assertEquals("eggs", server.item.body)
        assertEquals(SaveState.Saved, edits.state)
    }

    @Test
    fun anAnswerThatGotLostDoesNotBecomeAQuestion() = runTest {
        val edits = opened()
        server.loseAnswers = true
        edits.type("eggs")
        pass(600)
        assertTrue(edits.state is SaveState.Failed)
        server.loseAnswers = false
        server.broken = Failure.Passing
        edits.type("eggs, tea")
        pass(2000)
        server.broken = null
        edits.type("eggs, tea, jam")
        pass(4000)
        assertEquals(SaveState.Saved, edits.state)
        assertEquals("eggs, tea, jam", server.item.body)
        assertEquals(3, server.item.version)
    }

    @Test
    fun goingBackToTheOldWordsAfterALostAnswerBringsThemBackThereToo() = runTest {
        val edits = opened()
        server.loseAnswers = true
        edits.edit(Edit(body = "eggs", properties = pinned(true)))
        pass(600)
        server.loseAnswers = false
        edits.edit(Edit(body = "milk", properties = pinned(false)))
        pass(2000)
        assertEquals("milk", server.item.body)
        assertFalse(server.item.properties.pinned)
        assertEquals(SaveState.Saved, edits.state)
    }

    @Test
    fun droppedWordsDoNotComeBackFromASaveThatWasRunning() = runTest {
        val edits = opened()
        val answer = server.slow()
        edits.type("eggs")
        edits.flush()
        edits.drop()
        server.broken = Failure.Passing
        answer()
        pass(60_000)
        assertFalse(edits.unsaved)
        assertTrue(shelf.drafts.isEmpty())
        assertEquals(1, server.saves.size)
    }

    @Test
    fun wordsTheServerRefusesAreKeptAndSentAgainOnlyWhenTheyChange() = runTest {
        val edits = opened()
        server.broken = Failure.Refused
        edits.type("far too long")
        pass(120_000)
        assertEquals(1, server.saves.size)
        assertFalse((edits.state as SaveState.Failed).again)
        assertEquals("far too long", shelf.drafts["n"]?.mine?.asEdit()?.body)
        server.broken = null
        edits.type("short")
        pass(600)
        assertEquals("short", server.item.body)
    }

    @Test
    fun aChangeElsewhereToSomethingElseAsksNothingAndShows() = runTest {
        val edits = opened()
        server.change(locked = true)
        server.change(Edit(title = "Shopping"))
        val shown = edits.now.value.replaced
        edits.type("eggs")
        pass(600)
        assertEquals(SaveState.Saved, edits.state)
        assertEquals("eggs", server.item.body)
        assertTrue(server.item.locked)
        assertEquals("Shopping", edits.now.value.title)
        assertTrue(edits.now.value.replaced > shown)
    }

    @Test
    fun aChangeElsewhereToTheSameTextIsAskedAboutWithEveryWordOfMineKept() = runTest {
        val edits = opened()
        server.change(Edit(body = "theirs"))
        edits.type("mine")
        pass(600)
        assertEquals("theirs", (edits.state as SaveState.Conflict).theirs.body)
        edits.type("mine, and more")
        pass(60_000)
        assertEquals("theirs", server.item.body)
        server.change(Edit(body = "theirs, again"))
        edits.keepMine().join()
        assertEquals("theirs, again", (edits.state as SaveState.Conflict).theirs.body)
        edits.keepMine().join()
        assertEquals("mine, and more", server.item.body)
        assertEquals(SaveState.Saved, edits.state)
    }

    @Test
    fun usingTheirVersionCanBeTakenBack() = runTest {
        val edits = opened()
        server.change(Edit(body = "theirs"))
        edits.type("mine")
        pass(600)
        val mine = edits.useTheirs()
        assertEquals("theirs", edits.body)
        assertFalse(edits.unsaved)
        edits.putBack(mine)
        pass(600)
        assertEquals("mine", server.item.body)
    }

    @Test
    fun howFarAnotherDeviceReadWinsOverAPlaceThatCouldNotBeSavedHere() = runTest {
        var there = ArticleEntity(id = "n", version = 1, properties = ArticleProperties(status = TitleStatus.Want, readTo = 0))
        var away = true
        val articles =
            object : EditServer {
                override suspend fun save(id: String, change: Edit, version: Int, item: Entity): Entity {
                    if (away) throw ServerTrouble(Failure.Passing)
                    if (version != there.version) throw ServerTrouble(Failure.Conflict)
                    there = there.with(change.properties).copy(body = change.body ?: there.body, version = version + 1)
                    return there
                }

                override suspend fun read(id: String) = there

                override fun explain(error: Exception) = server.explain(error)
            }
        val edits = Edits("n", backgroundScope, articles, shelf, clock = { testScheduler.currentTime }).also { it.seen(there) }
        edits.edit(
            Edit(
                body = "> said",
                properties =
                    articleChange {
                        readTo = 20
                        status = TitleStatus.InProgress
                    },
            )
        )
        pass(600)
        there = there.copy(version = 2, properties = ArticleProperties(status = TitleStatus.Done, readTo = 100))
        away = false
        pass(60_000)
        assertEquals("> said", there.body)
        assertEquals(ArticleProperties(status = TitleStatus.Done, readTo = 100), there.properties)
        assertEquals(SaveState.Saved, edits.state)
    }

    @Test
    fun aChangeElsewhereThatCannotBeReadIsTriedAgain() = runTest {
        val edits = opened()
        server.change(locked = true)
        server.readBroken = true
        edits.type("eggs")
        pass(600)
        assertTrue((edits.state as SaveState.Failed).again)
        server.readBroken = false
        pass(2000)
        assertEquals("eggs", server.item.body)
    }

    @Test
    fun aNewerVersionShowsWhenNothingIsUnsavedAndAnOlderOneThatComesLateDoesNot() = runTest {
        val edits = opened()
        val old = server.item
        edits.seen(server.change(Edit(body = "theirs")))
        edits.seen(old)
        assertEquals("theirs", edits.body)
        val answer = server.slow()
        edits.type("mine")
        pass(600)
        edits.seen(note("newer still", 9))
        assertEquals("mine", edits.body)
        answer()
        pass(0)
        assertEquals("newer still", edits.body)
    }

    @Test
    fun aNoteDeletedMeanwhileKeepsTheWordsUntilItIsBack() = runTest {
        val edits = opened()
        server.broken = Failure.Gone
        edits.type("last words")
        pass(600)
        assertEquals(SaveState.Gone, edits.state)
        assertEquals("last words", shelf.drafts["n"]?.mine?.asEdit()?.body)
        server.broken = null
        edits.seen(server.change())
        pass(600)
        assertEquals("last words", server.item.body)
    }

    @Test
    fun wordsKeptWhenTheAppWasKilledAreSavedWithoutOpeningTheNote() = runTest {
        opened().type("typed just before")
        val edits = afterBeingKilled(shelf.drafts["n"])
        assertEquals("typed just before", edits.body)
        assertEquals("Groceries", edits.now.value.words(TITLE))
        edits.flush().join()
        assertEquals("typed just before", server.item.body)
        assertTrue(shelf.drafts.isEmpty())
    }

    @Test
    fun aSaveThatArrivesAfterTheAppWasKilledIsNotAskedAbout() = runTest {
        val before = opened()
        val arrives = server.slow()
        before.edit(Edit(body = "eggs", properties = pinned(true)))
        before.flush()
        before.edit(Edit(body = "milk", properties = pinned(false)))
        val draft = shelf.drafts["n"]
        before.drop()
        val edits = afterBeingKilled(draft)
        edits.seen(server.item)
        edits.flush()
        arrives()
        pass(2000)
        assertEquals(SaveState.Saved, edits.state)
        assertEquals("milk", server.item.body)
        assertFalse(server.item.properties.pinned)
    }

    @Test
    fun wordsOfAnOlderAppAreSavedAndAskAboutTheNoteOnlyWhenItChangedSince() = runTest {
        val left = Draft(id = "n", mine = Edit(body = "typed in the old app").values(), version = 1)
        val untouched = afterBeingKilled(left)
        untouched.flush().join()
        assertEquals("typed in the old app", server.item.body)

        server.item = note("theirs", 5)
        val changed = afterBeingKilled(left)
        changed.flush().join()
        assertEquals("theirs", (changed.state as SaveState.Conflict).theirs.body)
        assertEquals("typed in the old app", changed.body)
    }

    @Test
    fun somethingNewIsMadeOnceEvenWhenTheAnswerGotLost() = runTest {
        server.loseAnswers = true
        val edits = edits().also { it.begin(EntityType.Note, Edit(title = "Shopping", body = "milk")) }
        edits.flush().join()
        assertTrue((edits.state as SaveState.Failed).again)
        edits.type("milk, eggs")
        server.loseAnswers = false
        pass(2000)
        assertEquals(SaveState.Saved, edits.state)
        assertEquals("Shopping", server.item.title)
        assertEquals("milk, eggs", server.item.body)
        assertEquals(2, server.item.version)
        assertTrue(shelf.drafts.isEmpty())
    }

    @Test
    fun somethingNewIsStillMadeAfterTheAppWasKilled() = runTest {
        server.broken = Failure.Passing
        edits().also { it.begin(EntityType.Note, Edit(title = "Shopping", body = "milk")) }.flush().join()
        val draft = shelf.drafts["n"]
        server.broken = null
        server.readBroken = true
        val edits = afterBeingKilled(draft)
        assertEquals("Shopping", edits.now.value.label)
        edits.flush().join()
        assertEquals("Shopping", server.item.title)
        assertEquals("milk", server.item.body)
    }

    @Test
    fun aNewNoteWithNothingButAFileInItIsMadeThoughTheAppWasKilledOffline() = runTest {
        server.broken = Failure.Passing
        val edits = edits()
        edits.begin(EntityType.Note, Edit(title = "", body = ""))
        assertTrue(shelf.drafts.isEmpty())
        edits.create()
        edits.type("a", "")
        pass(5_000)
        assertEquals(0, server.made)
        server.broken = null
        val again = afterBeingKilled(shelf.drafts["n"])
        again.flush()
        runCurrent()
        assertEquals(1, server.made)
        assertEquals(SaveState.Saved, again.state)
    }
}
