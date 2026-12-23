package app.arza.upload

import app.arza.data.ApiException
import app.arza.data.FileEntity
import app.arza.data.Uploaded
import app.arza.data.maySucceedLater
import java.io.ByteArrayInputStream
import java.io.IOException
import java.io.InputStream
import kotlin.random.Random
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private const val PART = 1000L

@OptIn(ExperimentalCoroutinesApi::class)
class SenderTest {
    private val video = Random(7).nextBytes(10_500)
    private val file = Sending(source = "video", name = "video.mp4", mime = "video/mp4", size = video.size.toLong())

    private inner class Server : UploadServer {
        val parts = mutableMapOf<String, MutableMap<Int, ByteArray>>()
        val files = mutableListOf<ByteArray>()
        val became = mutableMapOf<String, Int>()
        var received = 0
        var before: (step: String) -> Unit = {}
        var after: (step: String) -> Unit = {}

        override suspend fun start(file: Sending): Sending {
            before("start")
            val id = "upload${parts.size}"
            parts[id] = mutableMapOf()
            after("start")
            return file.copy(upload = id, partSize = PART, partsSent = 0)
        }

        private fun partsOf(file: Sending) = parts[file.upload] ?: throw ApiException(404, "")

        override suspend fun part(file: Sending, number: Int, size: Long, open: () -> InputStream, progress: (Long) -> Unit) {
            before("part")
            val arrived = partsOf(file)
            val bytes = open().use { it.readNBytes(size.toInt()) }
            received += bytes.size
            arrived[number] = bytes
            after("part")
        }

        override suspend fun finish(file: Sending): Uploaded {
            before("finish")
            val at =
                became.getOrPut(checkNotNull(file.upload)) {
                    val all = partsOf(file)
                    val count = ((file.size + PART - 1) / PART).toInt()
                    if ((1..count).any { it !in all }) throw ApiException(422, "missing part")
                    files += (1..count).map { all.getValue(it) }.fold(ByteArray(0)) { a, b -> a + b }
                    files.lastIndex
                }
            after("finish")
            return Uploaded(entity = FileEntity(id = "file$at"))
        }
    }

    private val server = Server()
    private var kept = file

    private suspend fun send(from: Sending = kept) =
        Sender(server) { _, at -> ByteArrayInputStream(video, at.toInt(), video.size - at.toInt()) }.send(from, { kept = it }, {})

    private fun arrivedOnce() {
        assertEquals(1, server.files.size)
        assertArrayEquals(video, server.files.single())
    }

    @Test
    fun aKilledAppContinuesWhereItWas() = runTest {
        var parts = 0
        server.before = { if (it == "part" && ++parts > 7) throw IllegalStateException("killed") }
        assertEquals("killed", runCatching { send() }.exceptionOrNull()?.message)
        assertEquals(7, kept.partsSent)
        server.before = {}
        send()
        arrivedOnce()
        assertEquals(video.size, server.received)
    }

    @Test
    fun aConnectionThatComesAndGoesCostsOnlyThePartsItCut() = runTest {
        val luck = Random(3)
        server.before = { if (luck.nextInt(3) == 0) throw IOException("cut") }
        server.after = { if (luck.nextInt(4) == 0) throw IOException("answer lost") }
        send()
        arrivedOnce()
        assertTrue("sent ${server.received} bytes of ${video.size}", server.received < video.size * 2)
    }

    @Test
    fun anUploadTheServerForgotStartsAgainOnce() = runTest {
        kept = file.copy(upload = "long gone", partSize = PART, partsSent = 6)
        send()
        arrivedOnce()
        assertEquals(video.size, server.received)
    }

    @Test
    fun partsTheServerLostAreSentAgain() = runTest {
        server.parts["half"] = mutableMapOf(1 to video.copyOf(PART.toInt()))
        kept = file.copy(upload = "half", partSize = PART, partsSent = 11)
        send()
        arrivedOnce()
    }

    @Test
    fun aServerThatIsAwayIsLeftAfterAboutHalfAMinute() = runTest {
        server.before = { throw IOException("away") }
        val failure = runCatching { send() }.exceptionOrNull()
        assertTrue(checkNotNull(failure).maySucceedLater)
        assertEquals(31_000L, currentTime)
    }

    @Test
    fun aFileTheServerRefusesIsNotSentAgain() = runTest {
        server.before = { throw ApiException(422, """{"detail":"invalid file size"}""") }
        val failure = runCatching { send() }.exceptionOrNull()
        assertTrue(!checkNotNull(failure).maySucceedLater)
        assertEquals("Invalid file size", failure.message)
        assertEquals(0L, currentTime)
    }
}
