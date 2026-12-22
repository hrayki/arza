package app.arza.data

import java.io.File
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class KeptTest {
    @get:Rule val disk = TemporaryFolder()

    private fun dir() = File(disk.root, "unsaved")

    private fun open() = Kept(dir(), Draft.serializer())

    private fun draft(body: String) = Draft(id = "n", mine = mapOf(BODY to JsonPrimitive(body)))

    @Test
    fun theNewestWordsAreThereAfterTheAppWasKilled() {
        val kept = open()
        repeat(200) { kept.put("n", draft("word $it")) }
        kept.put("m", draft("other"))
        kept.remove("m")
        kept.finish()
        assertEquals(mapOf("n" to draft("word 199")), open().all())
    }

    @Test
    fun aFileThatWasBeingWrittenOrIsBrokenDoesNotHideTheOthers() {
        open().apply { put("n", draft("whole")) }.finish()
        File(dir(), "x.part").writeText("""{"id":"x","mi""")
        File(dir(), "y.json").writeText("""{"id":""")
        assertEquals(setOf("n"), open().all().keys)
    }

    @Test
    fun nothingIsWrittenBackAfterErasing() {
        val kept = open()
        repeat(200) { kept.put("$it", draft("secret")) }
        kept.erase()
        kept.finish()
        assertFalse(dir().exists())
    }

    @Test
    fun aFullPhoneIsNoticed() {
        val kept = open()
        dir().writeText("in the way")
        kept.put("n", draft("one"))
        kept.finish()
        assertFalse(kept.put("n", draft("two")))
        dir().delete()
        kept.put("n", draft("three"))
        kept.finish()
        assertTrue(kept.put("n", draft("four")))
    }
}
