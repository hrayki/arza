package app.arza.ui

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertEquals
import org.junit.Test

class PageActsTest {
    private val acts = PageActs()

    private fun offering(page: String, label: String) =
        acts.offer(page) { listOf(PageAct(NEW_NOTE, label, Lucide.SquarePen, Color.Black) {}) }

    private fun offered(page: String) = acts.of(page).map { it.label }

    @Test
    fun aPageSeenUnderneathWhileSwipingBackDoesNotTakeOverWhatIsAdded() {
        val stack = Stack().with(Screen.Notes()).with(Screen.Notes(folder = "f"))
        offering(stack.keys.last(), "In the folder")
        val letGo = offering(stack.without().keys.last(), "At the top")
        assertEquals(listOf("In the folder"), offered(stack.keys.last()))
        letGo()
        assertEquals(listOf("In the folder"), offered(stack.keys.last()))
    }

    @Test
    fun aTabThatTakesOverKeepsItsOwnWhenTheOneBeforeLeaves() {
        val before = offering("Photos", "Upload photos")
        offering("Photos", "New album")
        before()
        assertEquals(listOf("New album"), offered("Photos"))
    }
}
