package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.takeOrElse
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.BODY
import app.arza.data.Edit
import app.arza.data.Priority
import app.arza.data.TITLE
import app.arza.data.TaskEntity
import app.arza.data.after
import app.arza.data.taskChange
import app.arza.data.with
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject

private val priorities = listOf(null to "None", Priority.Low to "Low", Priority.Medium to "Medium", Priority.High to "High")

@Composable
fun SheetTitle(
    value: TextFieldValue,
    onChange: (TextFieldValue) -> Unit,
    placeholder: String,
    modifier: Modifier = Modifier,
    style: TextStyle = MaterialTheme.typography.headlineSmall,
) {
    val ink = MaterialTheme.colorScheme.onBackground
    val focus = LocalFocusManager.current
    BasicTextField(
        value = value,
        onValueChange = { onChange(it.copy(text = it.text.replace("\n", " "))) },
        textStyle = style.copy(color = style.color.takeOrElse { ink }),
        cursorBrush = SolidColor(ink),
        keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Done),
        keyboardActions = KeyboardActions(onDone = { focus.clearFocus() }),
        modifier = modifier.fillMaxWidth(),
        decorationBox = { inner ->
            Box(Modifier.fieldLabel("Title"), propagateMinConstraints = true) {
                if (value.text.isEmpty()) Text(placeholder, style = style, color = LocalArzaColors.current.mutedText)
                inner()
            }
        },
    )
}

@Composable
fun TaskSheet(id: String, today: LocalDate, onClose: () -> Unit, onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val title = rememberWords(edits, TITLE)
    val notes = rememberWords(edits, BODY)
    val answer = rememberAnswer(app.questions.item(id))
    val there by answer.now.collectAsState()
    LaunchedEffect(there.value) { there.value?.let(edits::seen) }
    DisposableEffect(edits) { onDispose { if (title.text.isBlank()) edits.takeBack(TITLE) } }

    fun set(change: JsonObject) {
        edits.edit(Edit(properties = change), hold = true)
        edits.flush()
    }

    Column(
        Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        val task = now.item as? TaskEntity
        if (task == null) {
            NotYet(answer, there, gone = "This task no longer exists.")
            return@Column
        }
        val p = task.with(now.properties).after(pending).properties
        val shown = task.copy(title = title.text, properties = p)

        fun moveTo(day: LocalDate?) {
            val back = plannedAs(p)
            set(
                taskChange {
                    dueDate = day?.toString()
                    if (day == null) {
                        dueTime = null
                        repeat = null
                    }
                }
            )
            val to = day?.let { dayName(it, today) } ?: "Someday"
            val name = "“${title.text.ifBlank { "Untitled" }}”"
            app.notify("Moved $name to ${if (day != null && to.startsWith("To")) to.lowercase() else to}", "Undo") {
                app.editing.of(id).run {
                    edit(Edit(properties = back), hold = true)
                    flush()
                }
            }
        }

        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            TaskCheck(shown) { app.complete(shown) }
            val style = MaterialTheme.typography.headlineSmall
            SheetTitle(
                title.value,
                { title.type(it, required = true) },
                "Untitled",
                Modifier.weight(1f),
                if (p.done) style.copy(color = colors.mutedText, textDecoration = TextDecoration.LineThrough) else style,
            )
            SaveIndicator(now.state, quiet = true)
        }
        SaveNotice(edits, onOpenId)
        FormRow("When") {
            Column {
                FormFlow {
                    DateField("Due date", p.dueDate, { dateIn(it)?.let(::moveTo) }, placeholder = "Someday")
                    if (p.dueDate != null)
                        TimeField(
                            "Due time",
                            p.dueTime,
                            {
                                set(
                                    taskChange {
                                        dueTime = it
                                        timeZone = ZoneId.systemDefault().id
                                    }
                                )
                            },
                            placeholder = "No time",
                            onClear = {
                                set(
                                    taskChange {
                                        dueTime = null
                                        timeZone = null
                                    }
                                )
                            },
                        )
                }
                FlowRow(Modifier.offset(x = (-12).dp)) {
                    listOf("Today" to today, "Tomorrow" to today.plusDays(1), "Next week" to nextWeek(today), "Someday" to null)
                        .filter { (_, day) -> day?.toString() != p.dueDate }
                        .forEach { (label, day) -> QuietButton({ moveTo(day) }, color = colors.mutedText) { Text(label) } }
                }
            }
        }
        if (p.dueDate != null)
            FormRow("Repeat") {
                RepeatFields(
                    p.repeat,
                    p.repeatEvery ?: 1,
                    p.repeatUntil,
                    onRepeat = { set(taskChange { repeat = it }) },
                    onEvery = { set(taskChange { repeatEvery = it }) },
                    onUntil = { set(taskChange { repeatUntil = it }) },
                )
            }
        FormRow("Priority") { Segments(priorities, p.priority, { set(taskChange { priority = it }) }) }
        HorizontalDivider(Modifier.padding(top = 4.dp), color = colors.border)
        Field(
            notes.value,
            { notes.type(it) },
            "Notes",
            Modifier.fillMaxWidth(),
            placeholder = "Details, links…",
            singleLine = false,
            minLines = 3,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
        )
        Row(verticalAlignment = Alignment.CenterVertically) {
            QuietButton(
                { scope.launch { if (remove(app, task.id, title.text)) onClose() } },
                Modifier.offset(x = (-12).dp),
                color = MaterialTheme.colorScheme.error,
            ) {
                Text("Delete")
            }
            if (p.done && p.completedAt != null)
                Text(
                    "Done ${momentInWords(p.completedAt)}",
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    modifier = Modifier.weight(1f),
                    textAlign = TextAlign.End,
                )
        }
    }
}
