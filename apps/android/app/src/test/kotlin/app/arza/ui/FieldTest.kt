package app.arza.ui

import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.text.input.TextFieldValue
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class FieldTest {
    @get:Rule val screen = createComposeRule()

    @Test
    fun aFieldSaysItsNameBesideWhatIsTypedInIt() {
        screen.setContent {
            MaterialTheme {
                Column {
                    Field("Main street", {}, "Location", placeholder = "")
                    SheetTitle(TextFieldValue("Dinner"), {}, "New event")
                }
            }
        }
        val fields = screen.onAllNodes(hasSetTextAction(), useUnmergedTree = true).fetchSemanticsNodes()
        assertEquals(listOf("Main street", "Dinner"), fields.map { it.config[SemanticsProperties.EditableText].text })
        fields.forEach { assertFalse(SemanticsProperties.ContentDescription in it.config) }
        val names = fields.map { field ->
            field.children.flatMap { it.config.getOrElse(SemanticsProperties.ContentDescription) { emptyList() } }
        }
        assertEquals(listOf(listOf("Location"), listOf("Title")), names)
    }
}
