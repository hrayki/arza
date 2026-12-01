package app.arza.backup

import org.junit.Assert.assertEquals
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
}
