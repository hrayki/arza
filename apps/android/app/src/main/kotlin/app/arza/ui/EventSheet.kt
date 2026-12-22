package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.Entity
import app.arza.data.EventEntity
import app.arza.data.NewEvent
import app.arza.data.Unfinished
import app.arza.data.attempt
import app.arza.data.newId
import app.arza.data.userMessage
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
    var event by remember { mutableStateOf<EventEntity?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var gone by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var reloads by remember { mutableIntStateOf(0) }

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

    LaunchedEffect(id, reloads) {
        if (id == null) return@LaunchedEffect
        attempt { app.api.getItem(id) as? EventEntity }
            .onSuccess { e ->
                event = e
                gone = e == null
                error = null
                if (e == null || (before != null && left == null)) return@onSuccess
                val there = EventForm.from(e)
                form = if (left != null) there.withChanges(left.before, form ?: left.form) else there
                before = there
            }
            .onFailure { if (it is ApiException && it.code == 404) gone = true else error = it.userMessage() }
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
                    done()
                    if (id == null && made != null) onAdded(made)
                }
                .onFailure { error = it.userMessage() }
            busy = false
        }
    }

    val f = form
    Column(
        modifier =
            Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        val problem = error
        if (f == null || gone) {
            when {
                gone -> Text("This event no longer exists.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
                problem != null -> ErrorState(problem, onRetry = { reloads++ })
                else -> LoadingState()
            }
            return@Column
        }
        OutlinedTextField(
            value = f.title,
            onValueChange = { form = f.copy(title = it.replace("\n", " ")) },
            placeholder = { Text(if (id != null) "Untitled" else "New event") },
            textStyle = MaterialTheme.typography.titleMedium,
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            OnOff(f.allDay, onChange = { form = f.switched(allDay = it) })
            Text("All day", style = MaterialTheme.typography.bodyMedium)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            DateField(
                label = "From",
                value = f.startDate,
                onChange = { v -> form = f.copy(startDate = v, endDate = if (f.endDate < v) v else f.endDate) },
                modifier = Modifier.weight(1f),
            )
            if (!f.allDay)
                TimeField(
                    label = "Time",
                    value = f.startTime,
                    onChange = { form = f.copy(startTime = it) },
                    modifier = Modifier.width(110.dp),
                )
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            DateField(
                label = "To",
                value = f.endDate,
                onChange = { v -> form = f.copy(endDate = if (v < f.startDate) f.startDate else v) },
                modifier = Modifier.weight(1f),
            )
            if (!f.allDay)
                TimeField(label = "Time", value = f.endTime, onChange = { form = f.copy(endTime = it) }, modifier = Modifier.width(110.dp))
        }
        PickField(
            label = "Remind me",
            options = reminderChoices(f.allDay, f.remind, before?.remind),
            selected = f.remind,
            onSelect = { form = f.copy(remind = it) },
            modifier = Modifier.fillMaxWidth(),
        )
        FieldLabel("Repeat")
        RepeatEditor(
            repeat = f.repeat,
            every = f.repeatEvery,
            until = f.repeatUntil,
            never = "Does not repeat",
            onRepeat = { form = f.copy(repeat = it) },
            onEvery = { form = f.copy(repeatEvery = it) },
            onUntil = { form = f.copy(repeatUntil = it) },
        )
        if (id != null && f.repeat != null) {
            Text(
                "This is a repeating event; changes apply to every occurrence.",
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
            )
        }
        OutlinedTextField(
            value = f.location,
            onValueChange = { form = f.copy(location = it) },
            placeholder = { Text("Location") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = f.notes,
            onValueChange = { form = f.copy(notes = it) },
            placeholder = { Text("Notes") },
            minLines = 3,
            modifier = Modifier.fillMaxWidth(),
        )
        if (problem != null) Text("Not saved: $problem", style = MaterialTheme.typography.bodySmall, color = colors.rubric)
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            event?.let { e ->
                TextButton(enabled = !busy, onClick = { scope.launch { if (remove(app, e.id, e.title)) done() } }) {
                    Text("Delete", color = colors.rubric)
                }
            }
            Spacer(Modifier.weight(1f))
            OutlinedButton(onClick = onCancel) { Text("Cancel") }
            Button(enabled = !busy, onClick = { save() }) { Text(if (id != null) "Save" else "Create") }
        }
    }
}

private val eventFormSaver =
    Saver<EventForm?, String>(
        save = { it?.let { f -> Json.encodeToString(EventForm.serializer(), f) } ?: "" },
        restore = { s -> if (s.isBlank()) null else runCatching { Json.decodeFromString(EventForm.serializer(), s) }.getOrNull() },
    )
