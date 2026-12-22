package app.arza.backup

import java.io.File
import java.io.IOException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class BackupPlanTest {
    @get:Rule val disk = TemporaryFolder()

    private fun photo(id: Long, name: String, size: Long = 100, added: Long = id, taken: Long? = null, path: String = "DCIM/Camera/") =
        CameraItem(id, "content://media/$id", name, "image/jpeg", size, added, taken, path)

    @Test
    fun aPhoneWhoseGalleryWasNumberedAgainMissesNothingAndRepeatsNothing() {
        val before = listOf(photo(1, "a.jpg"), photo(2, "b.jpg"))
        val done = before.map { it.mark }.toSet()
        val after = listOf(photo(1, "new.jpg", added = 9), photo(7, "a.jpg"), photo(8, "b.jpg"), photo(9, "a.jpg", size = 200, added = 5))
        assertEquals(listOf("new.jpg:100", "a.jpg:200"), stillToSend(after, done, emptySet()).map { "${it.name}:${it.size}" })
    }

    @Test
    fun aNewPhoneKnowsWhatTheLibraryAlreadyHas() {
        val roll =
            listOf(
                photo(1, "IMG_1.jpg", size = 100),
                photo(2, "IMG_2.jpg", size = 100, taken = 5_000_200),
                photo(3, "IMG_3.jpg", size = 100, taken = 9_000_000),
                photo(4, "IMG_4.jpg", size = 100),
            )
        val library =
            listOf(
                OnServer("IMG_1.jpg", 100, null),
                OnServer("IMG_2.jpg", 87, 5_000_000),
                OnServer("IMG_3.jpg", 55, 1_000_000),
                OnServer("other.jpg", 100, null),
            )
        assertEquals(listOf(1L, 2L), alreadyThere(roll, library).map { it.id })
    }

    @Test
    fun whatWasBackedUpIsStillKnownAfterARestart() {
        val file = File(disk.root, "backup/done.txt")
        val ledger = Ledger(file)
        assertTrue(ledger.isNew)
        ledger.add(listOf("DCIM/Camera/été 1.jpg:10", "b:2"))
        ledger.add(listOf("b:2", "c:3"))
        val again = Ledger(file)
        assertFalse(again.isNew)
        assertEquals(setOf("DCIM/Camera/été 1.jpg:10", "b:2", "c:3"), again.done)
        assertEquals(3, file.readLines().size)
    }

    @Test
    fun aPhotoIsNotCalledBackedUpWhenThatCouldNotBeWrittenDown() {
        val inTheWay = File(disk.root, "backup").apply { writeText("") }
        val ledger = Ledger(File(inTheWay, "done.txt"))
        assertThrows(IOException::class.java) { ledger.add(listOf("a:1")) }
        assertEquals(emptySet<String>(), ledger.done)
    }
}
