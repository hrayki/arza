package app.arza.music

import app.arza.data.Account
import app.arza.data.ApiException
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class ListensTest {
    @get:Rule val disk = TemporaryFolder()

    private val account = Account().apply { begin() }
    private val server = mutableListOf<String>()
    private var answers: (String) -> Unit = {}

    private fun open() =
        Listens(File(disk.root, "plays"), account, CoroutineScope(Dispatchers.Unconfined), onLeft = {}) {
            answers(it.trackId)
            server += it.trackId
        }

    private suspend fun playedWithoutAConnection(vararg songs: String): Listens {
        answers = { throw IOException("no connection") }
        val listens = open()
        songs.forEach {
            listens.played(it, 200.0)
            delay(2)
        }
        assertFalse(listens.sendAll())
        answers = {}
        return listens
    }

    @Test
    fun whatWasPlayedWithoutAConnectionIsSentInOrderByTheNextStartOfTheApp() = runBlocking {
        playedWithoutAConnection("a", "b", "c")
        val later = open()
        assertTrue(later.sendAll())
        assertTrue(later.sendAll())
        assertEquals(listOf("a", "b", "c"), server)
    }

    @Test
    fun aSongThatIsGoneDoesNotHoldUpTheOthersAndALostConnectionDoes() = runBlocking {
        val listens = playedWithoutAConnection("gone", "b", "c")
        answers = { if (it == "gone") throw ApiException(404, "") else if (it == "c") throw ApiException(503, "") }
        assertFalse(listens.sendAll())
        assertEquals(listOf("b"), server)
        answers = {}
        assertTrue(listens.sendAll())
        assertEquals(listOf("b", "c"), server)
    }

    @Test
    fun nothingIsSentForTheNextPersonAfterSigningOut() = runBlocking {
        playedWithoutAConnection("a").erase()
        assertTrue(open().sendAll())
        assertEquals(emptyList<String>(), server)
    }
}
