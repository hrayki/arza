package app.arza.data

import kotlin.random.Random
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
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

private const val SESSIONS = 400
private const val STEPS = 40

@OptIn(ExperimentalCoroutinesApi::class)
class EditsRandomTest {
    private class App(val scope: CoroutineScope) {
        val alive: Boolean
            get() = scope.isActive
    }

    private class Disk(private val app: App, private val kept: MutableMap<String, String>) : Shelf {
        override fun put(draft: Draft): Boolean {
            if (app.alive) kept[draft.id] = wire.encodeToString(draft)
            return true
        }

        override fun clear(id: String) {
            if (app.alive) kept.remove(id)
        }
    }

    private suspend fun TestScope.writeOnABadConnection(seed: Int, isNew: Boolean) {
        val roll = Random(seed)
        var trouble = 0.35
        var note: NoteEntity? = if (isNew) null else NoteEntity(id = "n", version = 1)

        fun serverFor(app: App) =
            object : EditServer {
                suspend fun <T> heard(answer: suspend () -> T): T {
                    val done = CompletableDeferred<Result<T>>()
                    backgroundScope.async { done.complete(runCatching { answer() }) }
                    val result = done.await()
                    if (!app.alive) awaitCancellation()
                    return result.getOrThrow()
                }

                override suspend fun read(id: String): Entity = heard {
                    delay(roll.nextLong(3000))
                    if (roll.nextDouble() < trouble) throw ServerTrouble(Failure.Passing)
                    note ?: throw ServerTrouble(Failure.Gone)
                }

                override suspend fun save(id: String, change: Edit, version: Int, item: Entity): Entity = heard {
                    val luck = roll.nextDouble()
                    delay(roll.nextLong(3000))
                    if (luck < trouble / 2) throw ServerTrouble(Failure.Passing)
                    val there = note
                    val answer =
                        if (version == 0 && there != null) there
                        else {
                            if (version != (there?.version ?: 0)) throw ServerTrouble(Failure.Conflict)
                            val on = there ?: NoteEntity(id = id)
                            on.with(change.properties)
                                .copy(title = change.title ?: on.title, body = change.body ?: on.body.orEmpty(), version = on.version + 1)
                                .also { note = it }
                        }
                    delay(roll.nextLong(3000))
                    if (luck < trouble) throw ServerTrouble(Failure.Passing)
                    answer
                }

                override fun explain(error: Exception) = Trouble((error as? ServerTrouble)?.failure ?: Failure.Refused, "$error")
            }

        val kept = mutableMapOf<String, String>()
        fun appStarts() = App(CoroutineScope(backgroundScope.coroutineContext + Job()))
        var app = appStarts()
        fun start(): Edits {
            app = appStarts()
            return Edits("n", app.scope, serverFor(app), Disk(app, kept), clock = { testScheduler.currentTime })
        }

        var edits = start()
        var body = ""
        var pinned = false
        if (isNew) {
            body = "first "
            edits.begin(EntityType.Note, Edit(title = "Diary", body = body))
        } else note?.let(edits::seen)
        repeat(STEPS) { step ->
            if (!edits.opened && roll.nextBoolean()) note?.let(edits::seen)
            val canWrite = edits.opened
            when (roll.nextDouble()) {
                in 0.0..0.5 ->
                    if (canWrite) {
                        body += "word$step "
                        edits.edit(Edit(body = body))
                    }
                in 0.5..0.65 ->
                    if (canWrite) {
                        pinned = !pinned
                        edits.edit(Edit(properties = JsonObject(mapOf("pinned" to if (pinned) JsonPrimitive(true) else JsonNull))))
                    }
                in 0.65..0.75 -> edits.flush()
                in 0.75..0.8 -> edits.wake()
                in 0.8..0.9 -> {
                    app.scope.cancel()
                    val left = kept["n"]
                    edits = start()
                    if (left != null) edits.restore(wire.decodeFromString(left))
                    edits.flush()
                }
            }
            advanceTimeBy(roll.nextLong(listOf(200L, 2500L, 12_000L)[step % 3]) + 1)
            runCurrent()
            assertFalse("session $seed asks about its own words", edits.now.value.state is SaveState.Conflict)
        }

        trouble = 0.0
        note?.let(edits::seen)
        advanceTimeBy(120_000)
        runCurrent()
        assertEquals("session $seed", body, edits.now.value.body)
        assertEquals("session $seed", SaveState.Saved, edits.now.value.state)
        assertTrue("session $seed left $kept", kept.isEmpty())
        assertEquals("session $seed", body, note?.body)
        assertEquals("session $seed", pinned, note?.properties?.pinned)
        app.scope.cancel()
    }

    @Test
    fun noWordIsLostAndNoQuestionAskedWhateverFailsArrivesLateOrIsKilled() {
        for (seed in 1..SESSIONS) runTest { writeOnABadConnection(seed, isNew = seed % 3 == 0) }
    }
}
