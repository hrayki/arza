package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.BookEdition
import app.arza.data.BookEntity
import app.arza.data.SetBookEditionRequest
import app.arza.data.TitleKind
import app.arza.data.attempt
import app.arza.data.userMessage
import kotlinx.coroutines.launch

private const val ENOUGH_TO_FIND = 6
private val spaces = Regex("""\s+""")

private fun said(edition: BookEdition) =
    listOfNotNull(edition.title, edition.publisher, edition.published, edition.format, edition.isbn, edition.pages?.toString())
        .joinToString(" ")
        .lowercase()

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun EditionSheet(book: BookEntity, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.editions(book.id))
    val now by answer.now.collectAsState()
    var words by rememberSaveable { mutableStateOf("") }
    var choosing by remember { mutableStateOf(false) }
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    val yours = book.properties.editionId
    val editions = now.value.orEmpty()
    val shown =
        remember(editions, words, yours) {
            val looked = words.lowercase().split(spaces).filter { it.isNotEmpty() }
            editions.filter { one -> looked.all { it in said(one) } }.sortedByDescending { it.id == yours }
        }

    fun choose(edition: BookEdition) {
        choosing = true
        app.scope.launch {
            attempt { app.api.setBookEdition(book.id, SetBookEditionRequest(edition.id)) }
                .onSuccess {
                    app.editing.seen(it)
                    app.answers.changed(it)
                    app.notify(listOfNotNull("Edition changed", it.metadata.pages?.let { n -> plural(n, "page") }).joinToString(" · "))
                    scope.launch { state.hide() }.invokeOnCompletion { onClose() }
                }
                .onFailure { app.notify("The edition wasn't changed: ${it.userMessage()}") }
            choosing = false
        }
    }
    BottomSheet(onClose, state) {
        LazyColumn(
            Modifier.imePadding().heightIn(min = 420.dp),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp),
        ) {
            item(key = "ask") {
                SheetHeading("Which edition do you have?")
                Text(
                    "Its cover and its number of pages are used from then on.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = LocalArzaColors.current.mutedText,
                    modifier = Modifier.padding(bottom = 10.dp),
                )
                if (editions.size > ENOUGH_TO_FIND)
                    FindField(words, { words = it }, "Find a year, publisher or ISBN", Modifier.fillMaxWidth().padding(bottom = 8.dp))
            }
            item(key = "says") {
                when {
                    now.value == null && now.problem == null -> Quiet("Asking Open Library…")
                    now.value == null -> NotYet(answer, now)
                    editions.isEmpty() -> Quiet("Open Library knows no other edition.")
                    shown.isEmpty() -> Quiet("None like that.")
                }
            }
            items(shown, key = { it.id }) { EditionRow(it, it.id == yours, enabled = !choosing) { choose(it) } }
        }
    }
}

@Composable
private fun EditionRow(edition: BookEdition, yours: Boolean, enabled: Boolean, onChoose: () -> Unit) {
    val colors = LocalArzaColors.current
    val small = MaterialTheme.typography.bodySmall
    val facts =
        listOf(
                listOfNotNull(edition.published, edition.publisher),
                listOfNotNull(edition.format, edition.pages?.let { plural(it, "page") }),
            )
            .map { it.joinToString(" · ") }
            .filter { it.isNotEmpty() }
    Row(
        Modifier.fillMaxWidth()
            .clip(RowShape)
            .selectable(selected = yours, enabled = enabled && !yours, onClick = onChoose)
            .padding(vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(Modifier.width(56.dp)) { Poster(edition.cover, edition.title, TitleKind.Book) }
        Column(Modifier.weight(1f)) {
            Text(edition.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            facts.forEach { Text(it, style = small, color = colors.mutedText, maxLines = 1, overflow = TextOverflow.Ellipsis) }
            if (yours)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    Icon(Lucide.Check, null, tint = colors.indigo, modifier = Modifier.size(14.dp))
                    Text("Yours", style = small, color = colors.indigo)
                }
        }
    }
}
