package app.arza.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class StackTest {
    private fun Stack.back() = generateSequence(this) { if (it.atHome) null else it.without() }.map { it.top }.toList()

    @Test
    fun backLeavesThroughHomeAndNeverTwice() {
        val note = Screen.Note("n")
        assertEquals(listOf(note, Screen.Calendar(), Screen.Home), Stack().with(Screen.Calendar()).with(note).with(note).back())
        assertEquals(listOf(Screen.Photos(), Screen.Home), Stack().with(Screen.Calendar()).with(note).startingAt(Screen.Photos()).back())
        assertEquals(listOf(Screen.Home), Stack().with(note).startingAt(Screen.Home).back())
    }

    @Test
    fun goingUpFromAFolderEndsWhereItIsKept() {
        val inside = Stack().startingAt(Screen.Files()).with(Screen.Files("trips"))
        assertEquals(listOf(Screen.Files(), Screen.Home), inside.outOf(Screen.Files()).back())
        val found = Stack().with(Screen.Files("trips"))
        assertEquals(listOf(Screen.Files("holidays"), Screen.Home), found.outOf(Screen.Files("holidays")).back())
    }

    @Test
    fun aSettingFoundFromSettingsTakesItsPlace() {
        val asked = Screen.Settings(SettingRow.Backup, asked = 1)
        assertEquals(listOf(asked, Screen.Home), Stack().with(Screen.Settings()).with(asked).back())
        val inside = Screen.Files("trips")
        assertEquals(listOf(inside, Screen.Files(), Screen.Home), Stack().with(Screen.Files()).with(inside).back())
    }
}
