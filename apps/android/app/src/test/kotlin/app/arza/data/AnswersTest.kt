package app.arza.data

import java.io.File
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AnswersTest {
    private val folder = File(checkNotNull(javaClass.getResource("/answers")).toURI())

    private fun recorded(operation: String) = File(folder, "$operation.json").readText()

    private fun answering(text: String) =
        object : Endpoints() {
            override suspend fun send(method: String, address: String, body: String?) = text
        }

    private val reads: Map<String, suspend Endpoints.() -> Any> =
        mapOf(
            "checkUpdate" to { checkUpdate() },
            "getArticleCopy" to { getArticleCopy("id") },
            "getAuthStatus" to { getAuthStatus() },
            "getEntity" to { getEntity("id") },
            "getEntityLinks" to { getEntityLinks("id") },
            "getHealth" to { getHealth() },
            "getHome" to { getHome() },
            "getMusicStats" to { getMusicStats() },
            "getSeries" to { getSeries("id") },
            "getSettings" to { getSettings() },
            "getShowProgress" to { getShowProgress("id") },
            "listActivity" to { listActivity() },
            "listEntities" to { listEntities() },
            "listFileFolders" to { listFileFolders() },
            "listNotifications" to { listNotifications() },
            "listOAuthGrants" to { listOAuthGrants() },
            "listPhotoDuplicates" to { listPhotoDuplicates() },
            "listPhotos" to { listPhotos() },
            "listPhotosOnThisDay" to { listPhotosOnThisDay() },
            "listSchedule" to { listSchedule(from = "", to = "") },
            "listSeries" to { listSeries() },
            "listSeriesOf" to { listSeriesOf("id") },
            "listSessions" to { listSessions() },
            "listShowCounts" to { listShowCounts() },
            "listTokens" to { listTokens() },
            "listTrash" to { listTrash() },
            "listUpNext" to { listUpNext() },
            "searchCatalog" to { searchCatalog(TitleKind.Article, "") },
            "searchEntities" to { searchEntities() },
        )

    @Test
    fun everyAnswerOfTheServerReads() = runBlocking {
        assertEquals(reads.keys, folder.list().orEmpty().map { it.removeSuffix(".json") }.toSet())
        for ((operation, read) in reads) {
            val answer = answering(recorded(operation)).read()
            if (answer is List<*>) assertEquals(operation, wire.parseToJsonElement(recorded(operation)).jsonArray.size, answer.size)
        }
    }

    private inline fun <reified E : Entity> full(): E = runBlocking {
        answering(recorded("listEntities")).listEntities().filterIsInstance<E>().single { it.title.startsWith("A full ") }
    }

    @Test
    fun aDetailIsWhatTheServerSaid() {
        val task = full<TaskEntity>().properties
        assertEquals("2026-03-02", task.dueDate)
        assertEquals("18:00", task.dueTime)
        assertEquals(Priority.Low, task.priority)
        assertEquals(Repeat.Daily, task.repeat)
        assertTrue(task.done)

        val book = full<BookEntity>()
        assertEquals(TitleStatus.Want, book.properties.status)
        assertEquals(3, book.properties.currentPage)
        assertEquals(3, book.metadata.pages)
        assertEquals(listOf("Some text"), book.metadata.authors)
        assertEquals("/media/Some%20text", book.metadata.coverAddress())

        val file = full<FileEntity>().metadata
        assertEquals(FileKind.Image, file.kind)
        assertEquals(3L, file.size)
        assertEquals(1.5, file.duration)
    }

    private fun changed(change: (JsonObject) -> JsonObject): List<Entity> = runBlocking {
        val items = wire.parseToJsonElement(recorded("listEntities")).jsonArray
        answering(JsonArray(items.map { change(it.jsonObject) }).toString()).listEntities()
    }

    private fun JsonObject.with(part: String, vararg fields: Pair<String, JsonPrimitive>) =
        JsonObject(this + (part to JsonObject((this[part] as? JsonObject).orEmpty() + fields)))

    @Test
    fun aNewerServerIsStillRead() {
        val before = changed { it }
        val after = changed {
            when (it.getValue("type").jsonPrimitive.content) {
                "game" -> JsonObject(it + ("type" to JsonPrimitive("board_game")))
                "book" -> it.with("properties", "status" to JsonPrimitive("paused"), "mood" to JsonPrimitive("good"))
                else -> JsonObject(it + ("colour" to JsonPrimitive("red")))
            }
        }
        assertEquals(before.map { it.title }, after.map { it.title })
        assertNull(after.first { it is UnknownEntity }.type)
        assertEquals(before.count { it is GameEntity }, after.count { it is UnknownEntity })
        val book = after.filterIsInstance<BookEntity>().single { it.title == "A full book" }
        assertNull(book.properties.status)
        assertEquals(3, book.properties.currentPage)
    }

    @Test
    fun anUnknownActionLeavesTheRestOfTheHistory() = runBlocking {
        val text = recorded("listActivity")
        val activity = answering(text.replace("\"action\": \"updated\"", "\"action\": \"archived\"")).listActivity()
        assertEquals(answering(text).listActivity().count { it.action == Action.Updated }, activity.count { it.action == null })
        assertTrue(activity.any { it.action == null && it.changes.title != null })
    }

    @Test
    fun aStoredDetailOfTheWrongKindLosesOnlyItself() {
        val books = changed { it.with("metadata", "year" to JsonPrimitive("long ago")) }.filterIsInstance<BookEntity>()
        val full = books.single { it.title == "A full book" }
        assertNull(full.metadata.year)
        assertNotNull(full.metadata.poster)
        assertEquals(3, full.properties.currentPage)
    }

    @Test
    fun anItemWithoutDetailsReads() {
        val bare = changed { JsonObject(it - "properties" - "metadata" - "locked" - "version") }
        assertEquals(TaskProperties(), bare.filterIsInstance<TaskEntity>().first().properties)
    }

    @Test
    fun aRequestSaysOnlyWhatWasSet() {
        val sent = mutableListOf<String?>()
        val api =
            object : Endpoints() {
                override suspend fun send(method: String, address: String, body: String?): String {
                    sent += "$method $address"
                    sent += body
                    return if (method == "GET") "[]" else """{"type":"task"}"""
                }
            }
        runBlocking {
            api.listEntities(type = listOf(EntityType.Task, EntityType.FileFolder), rootOnly = true)
            api.createEntity(NewTask(title = "Pay rent", properties = TaskProperties(dueDate = "2026-12-04", priority = Priority.High)))
            api.updateEntity("a b", EntityChange(properties = taskChange { dueTime = null }, expectedVersion = 3))
        }
        assertEquals(
            listOf(
                "GET /api/v1/entities?type=task%2Cfile_folder&root_only=true",
                null,
                "POST /api/v1/entities",
                """{"title":"Pay rent","properties":{"due_date":"2026-12-04","priority":"high"},"type":"task"}""",
                "PATCH /api/v1/entities/a%20b",
                """{"expected_version":3,"properties":{"due_time":null}}""",
            ),
            sent,
        )
    }
}
