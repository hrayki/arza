package app.arza.data

import java.io.File
import java.io.IOException
import java.util.concurrent.ConcurrentLinkedQueue
import kotlin.coroutines.CoroutineContext
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestCoroutineScheduler
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.serialization.builtins.serializer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

private const val DAY = 24 * 60 * 60_000L

private class OneThread(scheduler: TestCoroutineScheduler) : CoroutineDispatcher() {
    private val here = Thread.currentThread()
    private val later = StandardTestDispatcher(scheduler)

    override fun isDispatchNeeded(context: CoroutineContext) = Thread.currentThread() != here

    override fun dispatch(context: CoroutineContext, block: Runnable) = later.dispatch(context, block)
}

class StayingCurrentTest {
    @get:Rule val disk = TemporaryFolder()

    private val dir
        get() = File(disk.root, "answers")

    private var now = 100 * DAY

    private inner class Phone(test: TestScope) {
        val account = Account().apply { begin() }
        val kept = Kept(dir, KeptAnswer.serializer())
        val answers = Answers(CoroutineScope(test.backgroundScope.coroutineContext + OneThread(test.testScheduler)), account, kept) { now }
        val asked = ConcurrentLinkedQueue<String>()

        fun question(name: String, vararg topics: LiveTopic, text: Boolean = false, says: suspend (String?) -> String) =
            Question(name, about(*topics, text = text), Keep(String.serializer())) {
                asked += name
                says(it)
            }
    }

    private suspend fun Phone.settle() {
        withContext(Dispatchers.Default) { delay(200) }
        kept.finish()
    }

    private suspend fun <T : Any> Answer<T>.settled() = now.first { !it.looking && !it.asking }

    @Test
    fun whatWasSeenLastIsShownAtOnceForAWeekAndThenReplaced() = runTest {
        val before = Phone(this)
        before.answers.of(before.question("home") { "Monday" }).refresh().join()
        before.kept.finish()

        now += 6 * DAY
        val server = CompletableDeferred<String>()
        val after = Phone(this)
        val home = after.answers.of(after.question("home") { server.await() })
        assertEquals("Monday" to true, home.now.first { !it.looking }.let { it.value to it.old })
        home.watch()
        assertEquals("Monday", home.now.value.value)
        server.complete("Sunday")
        assertEquals("Sunday" to false, home.now.first { it.value == "Sunday" }.let { it.value to it.old })

        after.kept.finish()
        now += 8 * DAY
        val later = Phone(this)
        assertNull(later.answers.of(later.question("home") { "Later" }).settled().value)
    }

    @Test
    fun whatWasSavedHereIsWhatIsKeptHere() = runTest {
        fun note(body: String, version: Int) =
            NoteEntity(id = "n", title = "Trip", body = body, version = version, createdAt = "", updatedAt = "")
        fun Phone.note() = answers.of(Question<Entity>(itemName("n"), aboutItem("n"), Keep(EntitySerializer)) { note("", 1) })

        val before = Phone(this)
        before.note().refresh().join()
        before.answers.changed(note("milk", 2))
        runCurrent()
        before.note().now.first { (it.value as? NoteEntity)?.body == "milk" }
        before.settle()
        assertEquals("milk", (Phone(this).note().now.first { !it.looking }.value as NoteEntity).body)

        val later = Phone(this)
        later.answers.changed(note("milk, eggs", 3))
        later.answers.changed(note("never opened", 1).copy(id = "m"))
        later.settle()
        assertEquals("milk, eggs", (Phone(this).note().now.first { !it.looking }.value as NoteEntity).body)
        assertEquals(listOf("item n.json"), dir.list().orEmpty().toList())
    }

    @Test
    fun aNoteWrittenHereIsInTheKeptListWhereTheServerWillPutIt() {
        fun card(id: String, at: String, pinned: Boolean = false, parent: String? = null) =
            NoteCard(NoteEntity(id = id, parentId = parent, updatedAt = at, properties = NoteProperties(pinned = pinned)), words = "words")

        val cards = listOf(card("pinned", "2026-01-01", pinned = true), card("b", "2026-03-02"), card("a", "2026-03-01"))
        val saved = listOf(card("new", "2026-03-04", parent = "f").note, card("a", "2026-03-03").note)
        assertEquals(listOf("pinned", "new", "a", "b"), cards.withNotes(saved, null).map { it.note.id })
        assertEquals("words", cards.withNotes(saved, null).first { it.note.id == "a" }.words)
        assertEquals(listOf("pinned", "a", "b"), cards.withNotes(saved, "g").map { it.note.id })
    }

    @Test
    fun nothingIsKeptOrShownAfterSigningOut() = runTest {
        val phone = Phone(this)
        val asking = CompletableDeferred<Unit>()
        val server = CompletableDeferred<String>()
        val home =
            phone.answers.of(
                phone.question("home") {
                    asking.complete(Unit)
                    server.await()
                }
            )
        phone.answers.of(phone.question("notes") { "Diary" }).refresh().join()
        val late = home.refresh()
        asking.await()
        phone.account.end()
        phone.answers.forget()
        phone.answers.erase()
        server.complete("Secret")
        late.join()
        phone.kept.finish()
        assertNull(home.now.value.value)
        assertFalse(dir.exists())
        assertNull(phone.answers.of(phone.question("notes") { "Diary" }).settled().value)
    }

    @Test
    fun onlyWhatShowsTheChangedThingAsksAgain() = runTest {
        val phone = Phone(this)
        phone.answers.shown()
        val tasks = phone.answers.of(phone.question("tasks", LiveTopic.Task) { "tasks" })
        val home = phone.answers.of(phone.question("home", LiveTopic.Task, LiveTopic.Note, text = true) { "home" })
        val notes = phone.answers.of(phone.question("notes", LiveTopic.Note) { "notes" })
        listOf(tasks, home).forEach { it.watch() }
        listOf(tasks, home).forEach { it.now.first { now -> now.value != null } }

        suspend fun asksAfter(event: LiveEvent): List<String> {
            listOf(tasks, home, notes).forEach { it.settled() }
            phone.asked.clear()
            phone.answers.changed(event)
            listOf(tasks, home, notes).forEach { it.settled() }
            return phone.asked.sorted()
        }
        assertEquals(listOf("home", "tasks"), asksAfter(LiveEvent(type = LiveTopic.Task, fields = listOf(LivePart.Title))))
        assertEquals(listOf("home"), asksAfter(LiveEvent(type = LiveTopic.Task, fields = listOf(LivePart.Body))))
        assertEquals(listOf("home"), asksAfter(LiveEvent(type = LiveTopic.Note)))
        assertEquals(emptyList<String>(), asksAfter(LiveEvent(type = LiveTopic.Movie)))
        assertEquals(listOf("home", "tasks"), asksAfter(LiveEvent()))

        val mine = TaskEntity(id = "t", version = 3, title = "Mine", createdAt = "", updatedAt = "")
        phone.answers.changed(mine)
        assertEquals(emptyList<String>(), asksAfter(LiveEvent(id = "t", version = 3, type = LiveTopic.Task)))
        assertEquals(listOf("home", "tasks"), asksAfter(LiveEvent(id = "t", version = 4, type = LiveTopic.Task)))

        phone.answers.hidden()
        assertEquals(emptyList<String>(), asksAfter(LiveEvent()))
    }

    @Test
    fun anAnswerThatWasAskedBeforeAnActionDoesNotUndoIt() = runTest {
        val phone = Phone(this)
        val first = CompletableDeferred<String>()
        val replies = ArrayDeque(listOf(CompletableDeferred("open"), first, CompletableDeferred("done, says the server")))
        val home = phone.answers.of(phone.question("home") { replies.removeFirst().await() })
        home.refresh().join()
        val slow = home.refresh()
        home.now.first { it.asking }
        home.edit { "done" }
        first.complete("open")
        slow.join()
        assertEquals("done, says the server", home.now.value.value)
    }

    @Test
    fun aLostConnectionKeepsWhatIsShownAndSaysWhy() = runTest {
        val phone = Phone(this)
        var up = true
        val home = phone.answers.of(phone.question("home") { if (up) "today" else throw IOException("away") })
        phone.answers.shown()
        home.watch()
        home.now.first { it.value != null }
        up = false
        home.refresh().join()
        assertEquals("today", home.now.value.value)
        assertTrue(home.now.value.problem != null)
        up = true
        phone.answers.resume()
        assertNull(home.now.first { it.problem == null }.problem)
    }

    @Test
    fun aRefusedActionIsTakenBackWithTheReason() = runTest {
        val told = mutableListOf<String>()
        val settled = mutableListOf<String>()
        val account = Account().apply { begin() }
        val task = TaskEntity(id = "t", version = 1, title = "Pay rent", createdAt = "", updatedAt = "")
        val done = task.copy(properties = task.properties.copy(done = true))
        val acts =
            Acts(this, account, { act, _ -> settled += act.failed }) { text, undo -> told += if (undo == null) text else "$text Undo" }

        suspend fun ends(ask: suspend () -> List<Entity>) {
            val answer = CompletableDeferred<Unit>()
            val job =
                acts.run(
                    Act("It isn't done yet", listOf(done), said = { "Done" }, undo = { Act("") { emptyList() } }) {
                        answer.await()
                        ask()
                    }
                )
            acts.pending.first { it.isNotEmpty() }
            assertTrue(task.after(acts.pending.value).properties.done)
            answer.complete(Unit)
            job.join()
            assertFalse(task.after(acts.pending.value).properties.done)
        }
        ends { throw ApiException(422, """{"detail":"the library is being restored"}""") }
        assertEquals(listOf("It isn't done yet. The library is being restored."), told)
        assertEquals(emptyList<String>(), settled)
        ends { listOf(done) }
        assertEquals("Done Undo", told.last())
        assertEquals(1, settled.size)
    }

    @Test
    fun theStreamIsReadAsItComes() {
        val heard = mutableListOf<LiveEvent>()
        val stream = EventStream(heard::add)
        """
        : hello

        event: change
        data: {"id":"a","type":"task","version":2,
        data: "fields":["title"]}

        : still here

        data:{"type":"note"}

        data: something new

        """
            .trimIndent()
            .lines()
            .forEach(stream::line)
        stream.line("data: {\"type\":\"never finished\"}")
        assertEquals(
            listOf(
                LiveEvent(id = "a", type = LiveTopic.Task, version = 2, fields = listOf(LivePart.Title)),
                LiveEvent(type = LiveTopic.Note),
                LiveEvent(),
            ),
            heard,
        )
    }
}
