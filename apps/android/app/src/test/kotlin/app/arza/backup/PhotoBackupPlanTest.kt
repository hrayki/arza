package app.arza.backup

import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PhotoBackupPlanTest {
    @Test
    fun filtersDcimDeduplicatesAndOrdersNewestFirst() {
        val candidates =
            listOf(
                BackupCandidate(1L, "old.jpg", "image/jpeg", 100L, "DCIM/Camera/"),
                BackupCandidate(2L, "screenshot.png", "image/png", 500L, "Pictures/Screenshots/"),
                BackupCandidate(3L, "uploaded.jpg", "image/jpeg", 400L, "DCIM/Camera/"),
                BackupCandidate(4L, "newest.jpg", "image/jpeg", 300L, "DCIM/Camera/"),
                BackupCandidate(5L, "clip.mp4", "video/mp4", 200L, "dcim/100ANDRO/"),
            )
        val pending = PhotoBackupPlan.pickPending(candidates, uploadedIds = setOf("3"), maxBatch = 2)
        assertEquals(listOf(4L, 5L), pending.map { it.mediaStoreId })
    }

    private fun roll(n: Int) = (1..n).map { BackupCandidate(it.toLong(), "$it.jpg", "image/jpeg", it.toLong(), "DCIM/Camera/") }

    @Test
    fun aLargeCameraRollIsBackedUpDownToTheOldestPhoto() = runBlocking {
        val sent = mutableListOf<Long>()
        val result =
            drain(
                roll(1000),
                mutableSetOf(),
                keepGoing = { true },
                send = {
                    sent += it.mediaStoreId
                    Sent.Added
                },
                remember = {},
            )
        assertTrue(result.finished)
        assertEquals(1000, result.added)
        assertEquals(1L, sent.last())
    }

    @Test
    fun aFileTheServerRefusesDoesNotBlockTheRest() = runBlocking {
        val done = mutableSetOf<String>()
        val result =
            drain(roll(5), done, keepGoing = { true }, send = { if (it.mediaStoreId == 4L) Sent.Rejected else Sent.Added }, remember = {})
        assertEquals(4, result.added)
        assertEquals(1, result.rejected)
        val again = drain(roll(5), done, keepGoing = { true }, send = { error("nothing should be sent again") }, remember = {})
        assertEquals(0, again.added)
    }

    @Test
    fun progressIsKeptWhenTheNetworkDropsMidway() = runBlocking {
        val done = mutableSetOf<String>()
        var remembered = emptySet<String>()
        runCatching {
            drain(
                roll(100),
                done,
                keepGoing = { true },
                send = { if (it.mediaStoreId == 50L) throw IOException("offline") else Sent.Added },
                remember = { remembered = done.toSet() },
            )
        }
        assertEquals(50, remembered.size)
        assertFalse("50" in remembered)
    }
}
