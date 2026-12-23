package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EventEntity
import app.arza.data.NewEvent
import app.arza.data.Unfinished
import app.arza.data.attempt
import app.arza.data.newId
import app.arza.data.userMessage
import java.time.LocalDate
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

@Serializable
data class EventTarget(val id: String? = null, val key: String = id ?: newId(), val blank: EventForm? = null, val typed: EventForm? = null)

@Composable
fun EventSheet(target: EventTarget, onDirty: (String?) -> Unit, onCancel: () -> Unit, onDone: () -> Unit, onAdded: (Entity) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val id = target.id
    val left = remember(target.key) { app.events.all.value[target.key] }
    var before by rememberSaveable(stateSaver = eventFormSaver) { mutableStateOf(left?.before ?: target.blank) }
    var form by rememberSaveable(stateSaver = eventFormSaver) { mutableStateOf(left?.form ?: target.typed ?: target.blank) }
    val answer = rememberAnswer(app.questions.item(target.key), asks = id != null)
    val there by answer.now.collectAsState()
    val event = there.value as? EventEntity
    val gone = there.problem?.gone == true || (there.value != null && event == null)
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val dirty = before?.let { was -> form?.let { was.changesTo(it) } } != null

    LaunchedEffect(form, before) {
        val (was, now) = before to form
        if (was != null && now != null && was.changesTo(now) != null) {
            app.events.put(target.key, Unfinished(id, was, now))
            onDirty(now.title)
        } else {
            app.events.drop(target.key)
            onDirty(null)
        }
    }

    LaunchedEffect(event) {
        val now = EventForm.from(event ?: return@LaunchedEffect)
        val (was, mine) = before to form
        form = if (was != null && mine != null) now.withChanges(was, mine) else now
        before = now
    }

    fun done() {
        app.events.drop(target.key)
        onDone()
    }

    fun save() {
        val (was, now) = before to form
        if (now == null || busy) return
        busy = true
        error = null
        scope.launch {
            attempt {
                if (id == null) {
                    val title = now.title.trim()
                    val made =
                        app.api.createEntity(NewEvent(id = target.key, title = title, body = now.notes, properties = now.properties()))
                    val later = (made as? EventEntity)?.let { EventForm.from(it).changesTo(now.copy(title = title)) }
                    if (later == null) made else app.api.updateEntity(made.id, later)
                } else {
                    (was ?: now).changesTo(now)?.let { app.api.updateEntity(id, it) }
                }
            }
                .onSuccess { made ->
                    made?.let { app.answers.changed(it) }
                    done()
                    if (id == null && made != null) onAdded(made)
                    if (event != null && made is EventEntity) app.sayMoved(event, made)
                }
                .onFailure { error = it.userMessage() }
            busy = false
        }
    }

    val f = form
    Column(
        Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (f == null || gone) {
            if (gone) Text("This event no longer exists.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
            else NotYet(answer, there)
            return@Column
        }
        var title by remember { mutableStateOf(TextFieldValue(f.title, TextRange(f.title.length))) }
        val focus = remember { FocusRequester() }
        LaunchedEffect(Unit) { if (id == null && f.title.isEmpty()) runCatching { focus.requestFocus() } }
        SheetTitle(
            if (title.text == f.title) title else TextFieldValue(f.title, TextRange(f.title.length)),
            {
                title = it
                form = f.copy(title = it.text)
            },
            if (id != null) "Untitled" else "New event",
            Modifier.focusRequester(focus),
        )
        if (event != null && f.repeat == null && !dirty)
            FlowRow(Modifier.offset(x = (-12).dp)) {
                val today = LocalDate.now()
                listOf("Today" to today, "Tomorrow" to today.plusDays(1), "Next week" to nextWeek(today))
                    .filter { (_, day) -> "$day" != f.startDate }
                    .forEach { (label, day) ->
                        QuietButton(
                            {
                                app.move(event, day)
                                done()
                            },
                            color = colors.mutedText,
                        ) {
                            Text("To ${if (label == "Next week") "next week" else label.lowercase()}")
                        }
                    }
            }
        FormRow("From") {
            FormFlow {
                DateField("First day", f.startDate, { form = f.copy(startDate = it, endDate = maxOf(f.endDate, it)) })
                if (!f.allDay) TimeField("Starts at", f.startTime, { form = f.copy(startTime = it) })
                Row(
                    Modifier.heightIn(min = 48.dp).clip(RowShape).toggleable(f.allDay, role = Role.Switch) { form = f.switched(it) },
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OnOff(f.allDay, onChange = null)
                    Text("All day", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(end = 4.dp))
                }
            }
        }
        FormRow("To") {
            FormFlow {
                DateField("Last day", f.endDate, { form = f.copy(endDate = maxOf(f.startDate, it)) })
                if (!f.allDay) TimeField("Ends at", f.endTime, { form = f.copy(endTime = it) })
            }
        }
        FormRow("Where") { Field(f.location, { form = f.copy(location = it) }, "Location", Modifier.fillMaxWidth(), placeholder = "") }
        FormRow("Reminder") {
            PickField("Reminder", reminderChoices(f.allDay, f.remind, before?.remind), f.remind, { form = f.copy(remind = it) })
        }
        FormRow("Repeat") {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                RepeatFields(
                    f.repeat,
                    f.repeatEvery,
                    f.repeatUntil,
                    onRepeat = { form = f.copy(repeat = it) },
                    onEvery = { form = f.copy(repeatEvery = it) },
                    onUntil = { form = f.copy(repeatUntil = it) },
                )
                if (id != null && f.repeat != null)
                    Text(
                        "What you change applies to every time it repeats.",
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                    )
            }
        }
        FormRow("Notes") {
            Field(
                f.notes,
                { form = f.copy(notes = it) },
                "Notes",
                Modifier.fillMaxWidth(),
                placeholder = "",
                singleLine = false,
                minLines = 3,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
            )
        }
        error?.let { Text("Not saved: $it", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error) }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            event?.let { e ->
                QuietButton(
                    { scope.launch { if (remove(app, e.id, e.title)) done() } },
                    Modifier.offset(x = (-12).dp),
                    enabled = !busy,
                    color = MaterialTheme.colorScheme.error,
                ) {
                    Text("Delete")
                }
            }
            Spacer(Modifier.weight(1f))
            OutlineButton(onCancel) { Text("Cancel") }
            MainButton(::save, enabled = !busy) { Text(if (id != null) "Save" else "Create") }
        }
    }
}

private val eventFormSaver =
    Saver<EventForm?, String>(
        save = { it?.let { f -> Json.encodeToString(EventForm.serializer(), f) } ?: "" },
        restore = { s -> if (s.isBlank()) null else runCatching { Json.decodeFromString(EventForm.serializer(), s) }.getOrNull() },
    )
