package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.BODY
import app.arza.data.Edit
import app.arza.data.Priority
import app.arza.data.TITLE
import app.arza.data.TaskEntity
import app.arza.data.attempt
import app.arza.data.taskChange
import app.arza.data.userMessage
import app.arza.data.with
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject

@Composable
fun TaskSheet(id: String, today: LocalDate, onClose: () -> Unit, onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val title = rememberWords(edits, TITLE)
    val notes = rememberWords(edits, BODY)
    var loadError by remember { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    LaunchedEffect(id, reloads) {
        attempt { app.api.getItem(id) }
            .onSuccess {
                edits.seen(it)
                loadError = null
            }
            .onFailure { loadError = if (it is ApiException && it.code == 404) "This task no longer exists." else it.userMessage() }
    }
    DisposableEffect(edits) { onDispose { if (title.text.isBlank()) edits.takeBack(TITLE) } }

    fun set(change: JsonObject) {
        edits.edit(Edit(properties = change), hold = true)
        edits.flush()
    }

    val task = now.item as? TaskEntity
    Column(
        modifier =
            Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("Task", style = MaterialTheme.typography.labelMedium, color = colors.mutedText, modifier = Modifier.weight(1f))
            SaveIndicator(now.state)
            if (task != null) {
                IconButton(onClick = { scope.launch { if (remove(app, task.id, title.text)) onClose() } }) {
                    Icon(Icons.Default.Delete, contentDescription = "Delete task", tint = colors.mutedText)
                }
            }
            IconButton(onClick = onClose) { Icon(Icons.Default.Close, contentDescription = "Close") }
        }
        if (task == null) {
            loadError?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
            return@Column
        }
        SaveNotice(edits, onOpenId)
        val p = task.with(now.properties).properties
        val done = p.done
        Row(verticalAlignment = Alignment.CenterVertically) {
            TaskCheck(done = done, priority = p.priority, repeating = p.repeat != null) {
                app.scope.launch { completeTaskAndTell(app, id, !done, p.dueDate) }
            }
            OutlinedTextField(
                value = title.value,
                onValueChange = { title.type(it.copy(text = it.text.replace("\n", " ")), required = true) },
                placeholder = { Text("Untitled task") },
                textStyle =
                    MaterialTheme.typography.titleMedium.copy(
                        textDecoration = if (done) TextDecoration.LineThrough else TextDecoration.None
                    ),
                modifier = Modifier.weight(1f),
            )
        }

        FieldLabel("Due")
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            DateField(
                label = "Date",
                value = p.dueDate,
                placeholder = "No date",
                onChange = { set(taskChange { dueDate = it }) },
                onClear = {
                    set(
                        taskChange {
                            dueDate = null
                            dueTime = null
                            repeat = null
                        }
                    )
                },
                modifier = Modifier.weight(1f),
            )
            if (p.dueDate != null) {
                TimeField(
                    label = "Remind at",
                    value = p.dueTime,
                    placeholder = "No time",
                    onChange = {
                        set(
                            taskChange {
                                dueTime = it
                                timeZone = ZoneId.systemDefault().id
                            }
                        )
                    },
                    onClear = { set(taskChange { dueTime = null }) },
                    modifier = Modifier.weight(1f),
                )
            }
        }
        if (p.dueDate == null) {
            ChoiceRow(
                options =
                    listOf(
                        today.toString() to "Today",
                        today.plusDays(1).toString() to "Tomorrow",
                        nextWeek(today).toString() to "Next week",
                    ),
                selected = null,
                onSelect = { set(taskChange { dueDate = it }) },
            )
        }

        FieldLabel("Priority")
        ChoiceRow(
            options = listOf(null to "None", Priority.Low to "Low", Priority.Medium to "Medium", Priority.High to "High"),
            selected = p.priority,
            onSelect = { v -> set(taskChange { priority = v }) },
        )

        FieldLabel("Repeat")
        if (p.dueDate == null) {
            Text("Set a due date first", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        } else {
            RepeatEditor(
                repeat = p.repeat,
                every = p.repeatEvery ?: 1,
                until = p.repeatUntil,
                never = "Never",
                onRepeat = { v -> set(taskChange { repeat = v }) },
                onEvery = { n -> set(taskChange { repeatEvery = n }) },
                onUntil = { v -> set(taskChange { repeatUntil = v }) },
            )
        }

        FieldLabel("Notes")
        OutlinedTextField(
            value = notes.value,
            onValueChange = { notes.type(it) },
            placeholder = { Text("Details, links…") },
            minLines = 3,
            modifier = Modifier.fillMaxWidth(),
        )
        val completed =
            p.completedAt?.let { runCatching { OffsetDateTime.parse(it).atZoneSameInstant(ZoneId.systemDefault()) }.getOrNull() }
        if (done && completed != null) {
            Text(
                "Completed ${completed.format(DateTimeFormatter.ofPattern("MMM d, yyyy, HH:mm", Locale.ENGLISH))}",
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
            )
        }
    }
}
