package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.push.await
import kotlinx.coroutines.async
import kotlinx.coroutines.launch

@Composable
fun NameDialog(
    title: String,
    initial: String,
    action: String,
    onDismiss: () -> Unit,
    onDone: (String) -> Unit,
    label: String = "Name",
    busy: Boolean = false,
    under: (@Composable () -> Unit)? = null,
) {
    var name by
        rememberSaveable(stateSaver = TextFieldValue.Saver) { mutableStateOf(TextFieldValue(initial, TextRange(0, initial.length))) }
    val focus = remember { FocusRequester() }
    val typed = name.text.trim()

    fun done() {
        if (typed.isNotEmpty() && !busy) onDone(typed)
    }
    LaunchedEffect(Unit) { focus.requestFocus() }
    AlertDialog(
        onDismissRequest = onDismiss,
        shape = CardShape,
        containerColor = LocalArzaColors.current.popover,
        title = { Text(title, style = MaterialTheme.typography.titleLarge) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Field(
                    name,
                    { name = it },
                    label,
                    Modifier.fillMaxWidth().focusRequester(focus),
                    keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { done() }),
                )
                under?.invoke()
            }
        },
        confirmButton = {
            MainButton(enabled = typed.isNotEmpty() && !busy, onClick = ::done) {
                if (busy) CircularProgressIndicator(Modifier.padding(end = 8.dp).size(16.dp), strokeWidth = 2.dp)
                Text(action)
            }
        },
        dismissButton = { QuietButton(onClick = onDismiss) { Text(if (busy) "Close" else "Cancel") } },
    )
}

@Composable
fun MakeDialog(
    title: String,
    initial: String,
    action: String,
    onClose: () -> Unit,
    make: suspend (String) -> Entity?,
    onMade: (Entity) -> Unit,
    under: (@Composable () -> Unit)? = null,
) {
    val app = LocalContext.current.arza
    val here = rememberCoroutineScope()
    var making by remember { mutableStateOf(false) }
    NameDialog(
        title,
        initial,
        action,
        onClose,
        { name ->
            making = true
            here.launch {
                val made = app.scope.async { make(name) }.await()
                onClose()
                if (made != null) onMade(made)
            }
        },
        busy = making,
        under = under,
    )
}

@Composable
fun RenameDialog(item: Entity, title: String, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    NameDialog(
        title,
        item.title,
        "Rename",
        onClose,
        { name ->
            onClose()
            if (name != item.title) app.scope.launch { app.change(item.id, EntityChange(title = name)) }
        },
    )
}

@Composable
fun SheetHeading(text: String, modifier: Modifier = Modifier) =
    Text(text, style = MaterialTheme.typography.titleLarge, modifier = modifier.padding(bottom = 12.dp).semantics { heading() })
