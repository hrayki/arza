package app.arza.ui

import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EntityType
import app.arza.data.LinkEntitiesRequest
import app.arza.data.LiveEvent
import app.arza.data.attempt
import app.arza.data.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val SETTLES = 150L
private const val ENOUGH = 2
private const val LATELY = 20

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LinkSheet(id: String, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val focus = remember { FocusRequester() }
    var words by rememberSaveable { mutableStateOf("") }
    var label by rememberSaveable { mutableStateOf("") }
    var found by remember { mutableStateOf<List<Entity>?>(null) }
    var problem by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) { runCatching { focus.requestFocus() } }
    LaunchedEffect(words) {
        val asked = words.trim()
        if (asked.isNotEmpty()) delay(SETTLES)
        attempt { if (asked.length >= ENOUGH) app.api.searchEntities(q = asked) else app.api.listEntities(limit = LATELY) }
            .onSuccess { all ->
                found = all.filter { it.id != id && it.type != EntityType.Folder && it.type != EntityType.FileFolder }
                problem = null
            }
            .onFailure { problem = it.userMessage() }
    }

    fun link(item: Entity) {
        app.scope.launch {
            attempt { app.api.linkEntities(LinkEntitiesRequest(label = label.trim().ifEmpty { null }, sourceId = id, targetId = item.id)) }
                .onSuccess {
                    app.answers.changed(LiveEvent(id = id))
                    app.notify("Linked")
                }
                .onFailure { app.notify("“${item.title}” wasn't linked: ${it.userMessage()}") }
        }
        scope.launch { state.hide() }.invokeOnCompletion { onClose() }
    }

    BottomSheet(onClose, state) {
        LazyColumn(
            Modifier.imePadding().heightIn(min = 420.dp),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 20.dp),
        ) {
            item {
                Text(
                    "Link something",
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.padding(bottom = 12.dp).semantics { heading() },
                )
                Field(
                    words,
                    { words = it },
                    "Search",
                    Modifier.fillMaxWidth().focusRequester(focus),
                    placeholder = "Search notes, files, books, movies…",
                    icon = Lucide.Search,
                    onClear = { words = "" },
                )
                Field(
                    label,
                    { label = it },
                    "Label",
                    Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 8.dp),
                    placeholder = "How it belongs, if you like: receipt, recipe…",
                )
            }
            val shown = found
            when {
                problem != null -> item { InlineNotice("$problem.") }
                shown == null -> item { Quiet("Looking…") }
                shown.isEmpty() -> item { Quiet("Nothing found.") }
                else -> items(shown, key = { it.id }) { item -> LinkedRow(item, typeName(item.type)) { link(item) } }
            }
        }
    }
}
