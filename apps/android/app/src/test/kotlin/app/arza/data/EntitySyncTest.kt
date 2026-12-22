package app.arza.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class EntitySyncTest {
    private class MemoryDrafts : DraftStore {
        val saved = mutableMapOf<String, Draft>()

        override fun ids() = saved.keys.toSet()

        override fun get(id: String) = saved[id]

        override fun put(id: String, draft: Draft) {
            saved[id] = draft
        }

        override fun clear(id: String) {
            saved.remove(id)
        }
    }

    private class Server(var current: NoteEntity) {
        val sent = mutableListOf<Pair<Edit, Int>>()

        fun patch(edit: Edit, expected: Int): NoteEntity {
            sent += edit to expected
            if (expected != current.version) throw ApiException(409, """{"title":"Conflict","status":409,"detail":"version conflict"}""")
            current =
                current.copy(
                    title = edit.title ?: current.title,
                    body = edit.body ?: current.body,
                    version = current.version + 1,
                )
            return current
        }
    }

    private fun note(version: Int, body: String) = NoteEntity(id = "n1", title = "Shopping", body = body, version = version)

    private fun syncFor(server: Server, drafts: DraftStore = MemoryDrafts()) =
        EntitySync("n1", drafts, send = { e, v -> server.patch(e, v) }, fetch = { server.current })

    @Test
    fun saveCarriesTheVersionItRead() = runBlocking {
        val server = Server(note(7, "milk"))
        val sync = syncFor(server)
        sync.open(server.current)

        sync.edit(Edit(body = "milk, eggs"))
        assertTrue(sync.flush())
        sync.edit(Edit(body = "milk, eggs, bread"))
        assertTrue(sync.flush())

        assertEquals(listOf(7, 8), server.sent.map { it.second })
        assertEquals("milk, eggs, bread", server.current.body)
    }

    @Test
    fun aChangeMadeElsewhereIsNotOverwrittenAndTheTypedTextIsKept() = runBlocking {
        val drafts = MemoryDrafts()
        val server = Server(note(3, "draft one"))
        val sync = syncFor(server, drafts)
        sync.open(server.current)
        server.current = server.current.copy(body = "edited on the web", version = 4)

        sync.edit(Edit(body = "typed on the phone"))
        assertFalse(sync.flush())

        assertEquals("edited on the web", server.current.body)
        val conflict = sync.state.value as SyncState.Conflict
        assertEquals(4, conflict.theirs.version)
        assertEquals("typed on the phone", sync.pending?.body)
        assertEquals("typed on the phone", drafts.saved["n1"]?.edit?.body)

        assertTrue(sync.keepMine(conflict.theirs))
        assertEquals("typed on the phone", server.current.body)
        assertEquals(4, server.sent.last().second)
        assertNull(drafts.saved["n1"])
    }

    @Test
    fun anUnsavedDraftSurvivesTheAppBeingKilled() = runBlocking {
        val drafts = MemoryDrafts()
        val server = Server(note(5, "before"))
        val failing = EntitySync("n1", drafts, send = { _, _ -> throw java.io.IOException("offline") }, fetch = { server.current })
        failing.open(server.current)
        failing.edit(Edit(title = "Groceries", body = "after"))
        assertFalse(failing.flush())
        assertTrue(failing.state.value is SyncState.Failed)

        val reopened = syncFor(server, drafts)
        reopened.open(server.current)
        assertEquals(SyncState.Pending, reopened.state.value)
        assertTrue(reopened.flush())
        assertEquals("Groceries", server.current.title)
        assertEquals("after", server.current.body)
        assertEquals(5, server.sent.single().second)
    }

    @Test
    fun aDraftTheServerAlreadyHasIsDroppedInsteadOfRaisingAConflict() = runBlocking {
        val drafts = MemoryDrafts()
        val server = Server(note(5, "before"))
        drafts.put("n1", Draft(Edit(body = "after"), baseVersion = 5))
        server.patch(Edit(body = "after"), 5)

        val sync = syncFor(server, drafts)
        sync.open(server.current)

        assertEquals(SyncState.Saved, sync.state.value)
        assertNull(sync.pending)
        assertNull(drafts.saved["n1"])
    }

    @Test
    fun aDraftOfPropertiesTheServerAlreadyHasIsDropped() = runBlocking {
        val drafts = MemoryDrafts()
        val task = TaskEntity(id = "t1", version = 4, properties = TaskProperties(priority = Priority.High))
        drafts.put(
            "t1",
            Draft(
                Edit(
                    properties =
                        taskChange {
                            done = false
                            dueDate = null
                            priority = Priority.High
                        }
                ),
                baseVersion = 3,
            ),
        )
        val sync = EntitySync("t1", drafts, send = { _, _ -> error("nothing to send") }, fetch = { task })
        sync.open(task)
        assertEquals(SyncState.Saved, sync.state.value)
        assertNull(drafts.saved["t1"])
    }

    @Test
    fun aDraftAnEarlierVersionKeptStillOpensAndIsSent() = runBlocking {
        val kept = """{"edit":{"properties":{"due_date":null,"priority":"high","repeat_every":2},"clearParent":true},"baseVersion":3}"""
        val draft = wire.decodeFromString<Draft>(kept)
        val task = TaskEntity(id = "t1", version = 3, properties = TaskProperties(dueDate = "2026-12-04", dueTime = "18:00"))
        assertEquals(
            TaskProperties(dueTime = "18:00", priority = Priority.High, repeatEvery = 2),
            task.with(draft.edit.properties).properties,
        )
        assertEquals(
            """{"clear_parent":true,"expected_version":3,"properties":{"due_date":null,"priority":"high","repeat_every":2}}""",
            wire.encodeToString(draft.edit.toChange(draft.baseVersion)),
        )
    }

    @Test
    fun clearingAFieldSendsNullAndLaterEditsKeepIt() {
        val merged = Edit(properties = taskChange { dueDate = null }).then(Edit(properties = taskChange { priority = Priority.High }))
        assertEquals(
            """{"expected_version":2,"properties":{"due_date":null,"priority":"high"}}""",
            wire.encodeToString(merged.toChange(expectedVersion = 2)),
        )
    }
}
