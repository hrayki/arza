package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import app.arza.data.NewTask
import java.time.LocalDate
import kotlinx.coroutines.launch

fun readsMore(task: NewTask): Boolean = task.properties?.let { it.dueDate != null || it.priority != null || it.repeat != null } ?: false

@Composable
fun Understood(task: NewTask) {
    val p = task.properties ?: return
    p.dueDate?.let { Part(Lucide.CalendarDays, dueLabel(it, p.dueTime)) }
    if (p.repeat != null) Part(Lucide.Repeat, repeatLabel(p.repeat, p.repeatEvery))
    p.priority?.let { Part(Lucide.Flag, it.name) }
}

@Composable
private fun Part(icon: ImageVector, text: String) {
    val colors = LocalArzaColors.current
    Row(
        modifier = Modifier.clip(PictureShape).background(colors.muted).padding(horizontal = 6.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(icon, null, tint = colors.mutedText, modifier = Modifier.size(12.dp))
        Text(text, style = MaterialTheme.typography.labelMedium, color = colors.mutedText)
    }
}

@Composable
fun QuickAddField(day: LocalDate?, placeholder: String, onAdd: (NewTask) -> Unit, modifier: Modifier = Modifier) {
    var text by rememberSaveable { mutableStateOf("") }
    val inView = remember { BringIntoViewRequester() }
    val scope = rememberCoroutineScope()
    val task = remember(text, day) { text.takeIf { it.isNotBlank() }?.let { parseQuickAdd(it, day = day) } }

    fun submit() {
        if (task == null || task.title.isBlank()) return
        text = ""
        onAdd(task)
    }

    Column(
        modifier.fillMaxWidth().bringIntoViewRequester(inView).onSizeChanged {
            if (text.isNotEmpty()) scope.launch { inView.bringIntoView() }
        }
    ) {
        Field(
            text,
            { text = it },
            "New task",
            Modifier.fillMaxWidth(),
            placeholder = placeholder,
            icon = Lucide.Plus,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { submit() }),
        )
        if (task != null && readsMore(task)) {
            FlowRow(
                Modifier.padding(horizontal = 4.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
                itemVerticalAlignment = Alignment.CenterVertically,
            ) {
                Understood(task)
                Text("→ “${task.title}”", style = MaterialTheme.typography.labelMedium, color = LocalArzaColors.current.mutedText)
            }
        }
    }
}
