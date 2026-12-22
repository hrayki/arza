package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.data.CompleteTaskRequest
import app.arza.data.Priority
import app.arza.data.Repeat
import app.arza.data.TaskEntity
import app.arza.data.attempt
import app.arza.data.userMessage

suspend fun completeTaskAndTell(app: ArzaApp, id: String, done: Boolean, due: String? = null): TaskEntity? = attempt {
    app.editing.saveFirst(id)
    app.api.completeTask(id, CompleteTaskRequest(done = done, dueDate = due))
}
    .onSuccess { e ->
        app.editing.seen(e)
        val next = e.properties.dueDate
        if (done && !e.properties.done && next != null) app.notify("Done. Next: ${dueLabel(next)}")
    }
    .onFailure { app.notify(it.userMessage()) }
    .getOrNull()

@Composable
fun TaskCheck(done: Boolean, priority: Priority?, repeating: Boolean, onToggle: () -> Unit) {
    val colors = LocalArzaColors.current
    val ring =
        when (priority.takeUnless { done }) {
            Priority.High -> colors.rubric
            Priority.Medium -> colors.ochre
            Priority.Low -> colors.azurite
            null -> colors.mutedText
        }
    Box(
        modifier =
            Modifier.size(40.dp)
                .clip(CircleShape)
                .clickable(
                    onClickLabel = if (done) "Mark not done" else if (repeating) "Complete (moves to next date)" else "Complete",
                    onClick = onToggle,
                ),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier =
                Modifier.size(20.dp).clip(CircleShape).background(if (done) ring else Color.Transparent).border(1.5.dp, ring, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (done) Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.background, modifier = Modifier.size(13.dp))
        }
    }
}

@Composable
fun FieldLabel(text: String) {
    Text(text, style = MaterialTheme.typography.labelMedium, color = LocalArzaColors.current.mutedText)
}

@Composable
fun RepeatEditor(
    repeat: Repeat?,
    every: Int,
    until: String?,
    never: String,
    onRepeat: (Repeat?) -> Unit,
    onEvery: (Int) -> Unit,
    onUntil: (String?) -> Unit,
) {
    val colors = LocalArzaColors.current
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        ChoiceRow(
            options = listOf(null to never) + Repeat.entries.map { it to it.name },
            selected = repeat,
            onSelect = onRepeat,
        )
        if (repeat != null) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Text("Every", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
                IconButton(enabled = every > 1, onClick = { onEvery(every - 1) }) {
                    Icon(Icons.Default.Remove, contentDescription = "Fewer")
                }
                Text("$every ${repeat.unit}${if (every == 1) "" else "s"}", style = MaterialTheme.typography.bodyMedium)
                IconButton(enabled = every < 366, onClick = { onEvery(every + 1) }) { Icon(Icons.Default.Add, contentDescription = "More") }
            }
            DateField(
                label = "Until",
                value = until,
                placeholder = "Forever",
                onChange = onUntil,
                onClear = { onUntil(null) },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
