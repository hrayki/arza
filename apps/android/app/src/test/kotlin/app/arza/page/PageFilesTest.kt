package app.arza.page

import app.arza.upload.Sending
import app.arza.upload.Step
import app.arza.upload.Upload
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PageFilesTest {
    private val sent = mutableListOf<ToPage>()
    private val files = PageFiles { sent += it(1) }

    private fun upload(id: String, step: Step, size: Long = 0, why: String = "") =
        Upload(id, Sending("", "$id.png", "image/png", size), toPhotos = false, step, why, note = "n")

    private fun attached() = sent.filterIsInstance<ToPage.Attach>().flatMap { it.files }.map { it.key }

    @Test
    fun everyFileIsShownOnceInTheOrderItWasPickedHoweverOftenTheListChanges() {
        val picked = listOf("one", "two", "three").map { upload(it, Step.Reading) }
        files.now(picked)
        files.now(picked.map { it.copy(step = Step.Waiting, file = it.file.copy(size = 100)) })
        files.now(
            listOf(upload("one", Step.Sending, 100), upload("two", Step.Done, 100), upload("three", Step.Waiting, 100)),
            mapOf("one" to 40),
        )
        files.arrived(upload("two", Step.Done, 100))
        files.now(
            listOf(upload("one", Step.Sending, 100), upload("three", Step.Waiting, 100), upload("four", Step.Reading)),
            mapOf("one" to 40),
        )
        assertEquals(listOf("one", "two", "three", "four"), attached())
        assertEquals(listOf("one" to 0.4f), sent.filterIsInstance<ToPage.Sent>().map { it.key to it.fraction })
        assertEquals(listOf("two"), sent.filterIsInstance<ToPage.Attached>().map { it.key })
    }

    @Test
    fun aFileThatStoppedOrFailedSaysSoAndGoesOnWhenItIsTriedAgain() {
        files.now(listOf(upload("one", Step.Stopped), upload("two", Step.Failed, why = "The disk is full")))
        assertEquals(listOf("you stopped it", "The disk is full"), sent.filterIsInstance<ToPage.Failed>().map { it.why })
        sent.clear()
        files.now(listOf(upload("one", Step.Waiting), upload("two", Step.Failed, why = "The disk is full")))
        assertEquals(listOf<ToPage>(ToPage.Sent(1, "one", 0f)), sent)
    }

    @Test
    fun filesForANoteThatIsClosedKeepTheOrderTheyWerePickedIn() {
        val (one, two, three) = listOf(upload("one", Step.Sending), upload("two", Step.Failed), upload("three", Step.Done))
        assertTrue(three.waitsFor(listOf(one, two, three)))
        assertFalse(three.waitsFor(listOf(one.copy(note = "another"), two, three)))
        assertFalse(three.waitsFor(listOf(two, three, one)))
    }
}
