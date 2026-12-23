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
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.AddTitleRequest
import app.arza.data.ApiException
import app.arza.data.CatalogTitle
import app.arza.data.TitleKind
import app.arza.data.attempt
import app.arza.data.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val SHORTEST = 2
private const val PAUSE = 300L

private data class Finding(val kind: TitleKind, val words: String, val found: List<CatalogTitle>, val error: Throwable? = null)

@Composable
fun AddTitleSheet(asked: TitleKind, words: String, onClose: () -> Unit, onOpen: (String) -> Unit) {
    val app = LocalContext.current.arza
    val articles = asked == TitleKind.Article
    var kind by rememberSaveable { mutableStateOf(asked) }
    var query by rememberSaveable { mutableStateOf(words) }
    var finding by remember { mutableStateOf<Finding?>(null) }
    val kept by rememberAnswer(app.questions.shelf(kind)).now.collectAsState()
    var tries by remember { mutableIntStateOf(0) }
    var adding by remember { mutableStateOf<String?>(null) }
    val typed = query.trim()
    val focus = remember { FocusRequester() }
    val now = finding?.takeIf { it.kind == kind && it.words == typed }
    val shown = finding?.takeIf { it.kind == kind && typed.length >= SHORTEST }
    val looking = typed.length >= SHORTEST && now == null

    LaunchedEffect(Unit) { if (words.isEmpty()) runCatching { focus.requestFocus() } }
    LaunchedEffect(typed, kind, tries) {
        if (typed.length < SHORTEST) return@LaunchedEffect
        if (typed != words) delay(PAUSE)
        attempt { app.api.searchCatalog(kind, typed) }
            .onSuccess { finding = Finding(kind, typed, it) }
            .onFailure { finding = Finding(kind, typed, emptyList(), it) }
    }

    fun add(title: CatalogTitle) {
        adding = title.id
        app.scope.launch {
            attempt { app.api.addTitle(AddTitleRequest(kind = kind, providerId = title.id)) }
                .onSuccess {
                    app.answers.changed(it.entity)
                    onClose()
                    app.notify("Added “${it.entity.title}”", "Open") { onOpen(it.entity.id) }
                }
                .onFailure { app.notify("“${title.title}” wasn't added: ${it.userMessage()}") }
            adding = null
        }
    }

    LazyColumn(Modifier.imePadding().heightIn(min = 420.dp), contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp)) {
        item(key = "ask") {
            SheetHeading(if (articles) "Save an article" else "Add to your library")
            if (!articles) FilterChips(mixedKinds.map { Chip(it, kindLabel(it)) }, kind, { kind = it }, Modifier.bleed(20.dp))
            Field(
                query,
                { query = it },
                searchHint(kind),
                Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 8.dp).focusRequester(focus),
                icon = Lucide.Search,
                onClear = { query = "" },
                keyboardOptions = KeyboardOptions(keyboardType = if (articles) KeyboardType.Uri else KeyboardType.Text),
            )
        }
        item(key = "says") {
            when {
                typed.length < SHORTEST ->
                    Quiet(
                        if (articles) "Paste the article's link; Arza reads its title, image and length."
                        else "Type a title to search ${sourceName(kind)}."
                    )
                shown == null -> Quiet("Looking…")
                shown.error != null ->
                    Unanswered(shown.error, if (articles) "That page" else sourceName(kind)) {
                        finding = null
                        tries++
                    }
                shown.found.isEmpty() ->
                    Quiet(
                        when {
                            looking -> "Looking…"
                            articles -> "That isn't a link to a page."
                            else -> "${sourceName(kind)} knows no ${kindInfo(kind).noun} by that name."
                        }
                    )
            }
        }
        items(shown?.found.orEmpty().distinctBy { it.id }, key = { it.id }) { title ->
            val had = kept.value?.titles?.firstOrNull { it.metadata.providerId == title.id }
            Result(title, kind, had != null, adding, onOpen = { had?.let { onOpen(it.id) } }) { add(title) }
        }
        if (!articles) item(key = "source") { Attribution(sourceOf(kind), kind, Modifier.padding(top = 10.dp)) }
    }
}

@Composable
private fun Result(title: CatalogTitle, kind: TitleKind, had: Boolean, adding: String?, onOpen: () -> Unit, onAdd: () -> Unit) {
    val muted = LocalArzaColors.current.mutedText
    val small = MaterialTheme.typography.bodySmall
    val series = title.series?.let { listOfNotNull(it.name, it.position?.let { at -> "#$at" }).joinToString(" ") }
    val about = listOfNotNull(title.byline, title.subtitle, series).filter { it.isNotEmpty() }.joinToString(" · ")
    Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Box(Modifier.width(48.dp)) { Poster(title.image, title.title, kind) }
        Column(Modifier.weight(1f)) {
            Text(
                buildAnnotatedString {
                    append(title.title)
                    title.year?.let { withStyle(SpanStyle(color = muted, fontWeight = FontWeight.Normal)) { append("  $it") } }
                },
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (about.isNotEmpty()) Text(about, style = small, color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            title.overview?.let { Text(it, style = small, color = muted, maxLines = 2, overflow = TextOverflow.Ellipsis) }
            if (textIsLarge()) AddOrOpen(title, had, adding, onOpen, onAdd)
        }
        if (!textIsLarge()) AddOrOpen(title, had, adding, onOpen, onAdd)
    }
}

@Composable
private fun AddOrOpen(title: CatalogTitle, had: Boolean, adding: String?, onOpen: () -> Unit, onAdd: () -> Unit) {
    if (had)
        QuietButton(onOpen, Modifier.semantics { contentDescription = "Open ${title.title}, already in your library" }) {
            ButtonIcon(Lucide.Check)
            Text("In your library")
        }
    else
        OutlineButton(onAdd, Modifier.semantics { contentDescription = "Add ${title.title}" }, enabled = adding == null) {
            if (adding == title.id) CircularProgressIndicator(Modifier.padding(end = 8.dp).size(16.dp), strokeWidth = 2.dp)
            else ButtonIcon(Lucide.Plus)
            Text("Add")
        }
}

@Composable
fun Unanswered(error: Throwable, source: String, onAgain: () -> Unit) {
    val ours = error !is ApiException
    Column(Modifier.padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(if (ours) "${error.userMessage()}." else "$source can't be reached right now.", style = MaterialTheme.typography.bodyMedium)
        if (!ours) Text(error.userMessage(), style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
        OutlineButton(onClick = onAgain) { Text("Try again") }
    }
}

private fun searchHint(kind: TitleKind) =
    when (kind) {
        TitleKind.Show -> "Search TV shows…"
        TitleKind.Book -> "Search books by title or author…"
        TitleKind.Article -> "Paste a link to an article…"
        else -> "Search ${kindInfo(kind).plural.lowercase()}…"
    }

private fun sourceName(kind: TitleKind) =
    when (kind) {
        TitleKind.Show -> "TVmaze"
        TitleKind.Book -> "Open Library"
        TitleKind.Podcast -> "Apple Podcasts"
        TitleKind.Article -> "the web"
        else -> "Wikipedia"
    }
