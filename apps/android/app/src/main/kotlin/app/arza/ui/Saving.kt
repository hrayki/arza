package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Edit
import app.arza.data.Edited
import app.arza.data.Edits
import app.arza.data.NewNote
import app.arza.data.SaveState
import app.arza.data.TITLE
import app.arza.data.newId
import kotlinx.coroutines.launch

@Composable
fun rememberEdits(id: String): Edits {
    val app = LocalContext.current.arza
    val edits = remember(id) { app.editing.watch(id) }
    DisposableEffect(id) { onDispose { app.editing.unwatch(id) } }
    return edits
}

@Stable
class Words(private val edits: Edits, private val key: String) {
    var value by mutableStateOf(edits.now.value.words(key).let { TextFieldValue(it, TextRange(it.length)) })
        private set

    private var shown = edits.now.value.replaced

    val text: String
        get() = value.text

    fun show(now: Edited) {
        if (now.replaced == shown) return
        shown = now.replaced
        val text = now.words(key)
        if (text == value.text) return
        val at = value.selection
        value =
            TextFieldValue(text, if (value.text.isEmpty()) TextRange(text.length) else TextRange(at.start, at.end).coerceIn(0, text.length))
    }

    fun type(next: TextFieldValue, required: Boolean = false) {
        val now = edits.now.value
        if (now.replaced != shown) return show(now)
        val changed = next.text != value.text
        value = next
        if (changed && !(required && next.text.isBlank())) edits.edit(if (key == TITLE) Edit(title = next.text) else Edit(body = next.text))
    }

    fun type(text: String) = type(TextFieldValue(text, TextRange(text.length)))
}

private fun TextRange.coerceIn(from: Int, to: Int) = TextRange(start.coerceIn(from, to), end.coerceIn(from, to))

@Composable
fun rememberWords(edits: Edits, key: String): Words {
    val words = remember(edits, key) { Words(edits, key) }
    val now by edits.now.collectAsState()
    LaunchedEffect(words, now.replaced) { words.show(now) }
    return words
}

@Composable
fun SaveIndicator(state: SaveState, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    val (label, tint) =
        when (state) {
            SaveState.Saved -> "Saved" to colors.subtleText
            SaveState.Editing -> "Editing…" to colors.mutedText
            SaveState.Saving -> "Saving…" to colors.mutedText
            is SaveState.Failed,
            is SaveState.Conflict,
            SaveState.Gone -> "Not saved" to colors.rubric
        }
    Text(label, style = MaterialTheme.typography.labelMedium, color = tint, modifier = modifier)
}

@Composable
fun NoticeBox(text: String, modifier: Modifier = Modifier, actions: (@Composable () -> Unit)? = null) {
    val colors = LocalArzaColors.current
    val shape = RoundedCornerShape(12.dp)
    Column(
        modifier =
            modifier
                .fillMaxWidth()
                .clip(shape)
                .background(colors.ochre.copy(alpha = 0.12f))
                .border(1.dp, colors.ochre.copy(alpha = 0.4f), shape)
                .padding(horizontal = 14.dp, vertical = 10.dp)
    ) {
        NoticeWords(text, actions)
    }
}

@Composable
private fun ColumnScope.NoticeWords(text: String, actions: (@Composable () -> Unit)?) {
    Text(text, style = MaterialTheme.typography.bodyMedium)
    if (actions != null) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.align(Alignment.End).padding(top = 4.dp)) {
            actions()
        }
    }
}

private fun thing(now: Edited) = now.kind?.let { typeName(it).lowercase() } ?: "item"

private fun named(now: Edited) = if (now.label.isNotEmpty()) "“${now.label}”" else "An untitled ${thing(now)}"

private fun useTheirs(app: ArzaApp, edits: Edits) {
    val dropped = edits.useTheirs()
    app.notify("Your last words were dropped", "Undo") { app.editing.of(edits.id).putBack(dropped) }
}

private fun keepAsNote(app: ArzaApp, now: Edited, open: (String) -> Unit) {
    val note = NewNote(id = newId(), title = now.label, body = now.body)
    app.editing.letGoOf(now.id)
    app.scope.launch { app.editing.create(note)?.let { open(it.id) } }
}

@Composable
private fun DroppedActions(now: Edited, onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    OutlinedButton(onClick = { app.editing.letGoOf(now.id) }) { Text("Drop them") }
    if (now.body.isNotEmpty()) Button(onClick = { keepAsNote(app, now, onOpenId) }) { Text("Keep as a new note") }
}

@Composable
fun SaveNotice(edits: Edits, onOpenId: (String) -> Unit, modifier: Modifier = Modifier) {
    val app = LocalContext.current.arza
    val now by edits.now.collectAsState()
    val state = now.state
    when {
        state is SaveState.Conflict ->
            NoticeBox("This ${thing(now)} was changed somewhere else while you were editing.", modifier) {
                OutlinedButton(onClick = { useTheirs(app, edits) }) { Text("Use their version") }
                Button(onClick = { edits.keepMine() }) { Text("Keep mine") }
            }
        state == SaveState.Gone ->
            NoticeBox("This ${thing(now)} was deleted before your last words were saved.", modifier) { DroppedActions(now, onOpenId) }
        state is SaveState.Failed && now.keepsFailing ->
            NoticeBox(
                "Not saved: ${state.why}. " +
                    when {
                        now.onlyInMemory -> "This phone has no room to keep your words, so leave the app open."
                        state.again -> "Arza keeps trying, and your words are safe on this phone."
                        else -> "Your words are safe on this phone."
                    },
                modifier,
            ) {
                OutlinedButton(onClick = { edits.flush() }) { Text("Try now") }
            }
    }
}

@Composable
fun UnsavedBar(onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val rows by app.editing.waiting.collectAsState()
    if (rows.isEmpty()) return
    Column(modifier = Modifier.fillMaxWidth().heightIn(max = 200.dp).verticalScroll(rememberScrollState())) {
        for (now in rows) {
            val state = now.state
            HorizontalDivider(color = colors.border)
            Column(
                modifier =
                    Modifier.fillMaxWidth().background(colors.ochre.copy(alpha = 0.12f)).padding(horizontal = 16.dp, vertical = 10.dp)
            ) {
                NoticeWords(
                    "${named(now)} " +
                        when (state) {
                            is SaveState.Conflict -> "was changed somewhere else, so your last words aren't saved."
                            SaveState.Gone -> "was deleted before your last words were saved."
                            is SaveState.Failed -> "isn't saved yet: ${state.why}."
                            else -> "isn't saved yet: it's being sent."
                        }
                ) {
                    if (state == SaveState.Gone) {
                        DroppedActions(now, onOpenId)
                    } else {
                        if (state is SaveState.Failed) OutlinedButton(onClick = { app.editing.of(now.id).flush() }) { Text("Try now") }
                        if (now.isNew) OutlinedButton(onClick = { app.editing.letGoOf(now.id) }) { Text("Drop it") }
                        else OutlinedButton(onClick = { onOpenId(now.id) }) { Text("Open") }
                    }
                }
            }
        }
    }
}

fun wordsOf(now: Edited): String =
    listOfNotNull(
            "# ${now.label}",
            now.body.takeIf { it.isNotEmpty() },
            now.properties.takeIf { it.isNotEmpty() }?.toString(),
        )
        .joinToString("\n\n")
