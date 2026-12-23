package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import app.arza.page.FromPage
import app.arza.page.Insertion
import app.arza.page.ToPage

val INSERT_BAR = 49.dp

@Composable
fun InsertBar(
    writing: FromPage.Writing,
    onSend: ((doc: Int) -> ToPage) -> Unit,
    onPictures: () -> Unit,
    onFiles: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val ink = MaterialTheme.colorScheme.onBackground

    fun insert(what: Insertion) = onSend { ToPage.Insert(it, what) }

    Column(modifier.imePadding().fillMaxWidth().background(MaterialTheme.colorScheme.background)) {
        HorizontalDivider(color = LocalArzaColors.current.border)
        Sideways(Modifier.fillMaxWidth().height(INSERT_BAR - 1.dp), padding = PaddingValues(horizontal = 4.dp)) {
            BarIcon(Lucide.ListChecks, "Checklist", tint = ink) { insert(Insertion.Checklist) }
            BarIcon(Lucide.Image, "Pictures", tint = ink, onClick = onPictures)
            BarIcon(Lucide.Paperclip, "Files", tint = ink, onClick = onFiles)
            BarIcon(Lucide.Link2, "Link to something here", tint = ink) { insert(Insertion.Link) }
            BarIcon(Lucide.Heading, "Heading", tint = ink) { insert(Insertion.Heading) }
            BarIcon(Lucide.Table2, "Table", tint = ink) { insert(Insertion.Table) }
            BarIcon(Lucide.CodeXml, "Code", tint = ink) { insert(Insertion.Code) }
            BarIcon(Lucide.Sigma, "Maths", tint = ink) { insert(Insertion.Maths) }
            BarIcon(Lucide.Undo2, "Undo", enabled = writing.undo, tint = ink) { onSend { ToPage.Undo(it) } }
            BarIcon(Lucide.Redo2, "Redo", enabled = writing.redo, tint = ink) { onSend { ToPage.Redo(it) } }
        }
    }
}
