package app.arza.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Edits
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.LiveTopic
import app.arza.data.NewSeries
import app.arza.data.SeriesEntry
import app.arza.data.SeriesKind
import app.arza.data.SeriesProperties
import app.arza.data.SeriesView
import app.arza.data.SetSeriesItemsRequest
import app.arza.data.TitleEntity
import app.arza.data.TitleKind
import app.arza.data.TitleStatus
import app.arza.data.asA
import app.arza.data.attempt
import app.arza.data.finished
import app.arza.data.seriesChange
import app.arza.data.userMessage
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

private const val MOST_LISTED = 100
private val TILE = 100.dp
private val LARGE_TILE = 150.dp

private fun entriesOf(series: SeriesView) = series.items.mapIndexed { i, it -> SeriesEntry(it.item.id, it.label, i + 1.0) }

private fun List<SeriesEntry>.numbered() = mapIndexed { i, it -> it.copy(position = i + 1.0) }

private val turn = Mutex()

private suspend fun ArzaApp.changeSeries(id: String, change: (List<SeriesEntry>) -> List<SeriesEntry>): SeriesView? = attempt {
    turn.withLock { api.setSeriesItems(id, SetSeriesItemsRequest(change(entriesOf(api.getSeries(id))).numbered())) }
}
    .onSuccess { now ->
        answers.edit(questions.oneSeries(id)) { now }
        answers.changed(LiveTopic.Series)
    }
    .onFailure { notify("The series wasn't changed: ${it.userMessage()}") }
    .getOrNull()

private fun without(id: String) = { entries: List<SeriesEntry> -> entries.filterNot { it.id == id } }

private fun withLast(id: String) = { entries: List<SeriesEntry> -> without(id)(entries) + SeriesEntry(id) }

private fun called(id: String, label: String) = { entries: List<SeriesEntry> ->
    entries.map { if (it.id == id) it.copy(label = label) else it }
}

private fun moved(id: String, by: Int) = { entries: List<SeriesEntry> ->
    val from = entries.indexOfFirst { it.id == id }
    val to = from + by
    if (from < 0 || to !in entries.indices) entries else entries.toMutableList().apply { add(to, removeAt(from)) }
}

private suspend fun ArzaApp.makeSeries(title: String, kind: SeriesKind, with: Entity?): Entity? {
    val made = editing.create(NewSeries(title = title, properties = SeriesProperties(kind = kind))) ?: return null
    if (with != null) changeSeries(made.id, withLast(with.id)) ?: return null
    answers.changed(LiveTopic.Series)
    return made
}

@Composable
fun NewSeriesDialog(kind: TitleKind, name: String = "", with: TitleEntity? = null, onClose: () -> Unit, onMade: (Entity) -> Unit) {
    val app = LocalContext.current.arza
    var chosen by rememberSaveable { mutableStateOf(kind) }
    MakeDialog(
        "New series",
        name,
        "Make series",
        onClose,
        { title -> chosen.asA<SeriesKind>()?.let { app.makeSeries(title, it, with) } },
        onMade,
        under = {
            if (with == null)
                FilterChips(mixedKinds.map { Chip(it, kindInfo(it).plural) }, chosen, { chosen = it }, Modifier.bleed(PageMargin))
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddToSeries(title: TitleEntity, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val kind = title.kind ?: return onClose()
    val mineAnswer = rememberAnswer(app.questions.seriesOf(title.id))
    val mine by mineAnswer.now.collectAsState()
    val everyAnswer = rememberAnswer(app.questions.series(kind))
    val every by everyAnswer.now.collectAsState()
    var making by rememberSaveable { mutableStateOf(false) }
    val name = title.metadata.series.orEmpty()
    if (making) return NewSeriesDialog(kind, name, title, onClose) { app.notify("Made the series “${it.title}”") }
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()

    fun close(then: () -> Unit = {}) {
        scope
            .launch { state.hide() }
            .invokeOnCompletion {
                onClose()
                then()
            }
    }

    fun join(series: SeriesView) = close {
        app.scope.launch {
            app.changeSeries(series.series.id, withLast(title.id)) ?: return@launch
            app.notify("Added to “${series.series.title}”", "Undo") { app.changeSeries(series.series.id, without(title.id)) }
        }
    }
    val inIt = mine.value?.map { it.series.id }
    val joinable = if (inIt == null) null else every.value?.filterNot { it.series.id in inIt }
    BottomSheet(onClose, state) {
        LazyColumn(contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp)) {
            item(key = "title") { SheetHeading("Add to a series") }
            if (inIt == null) item(key = "waiting") { NotYet(mineAnswer, mine) }
            else if (joinable == null) item(key = "waiting") { NotYet(everyAnswer, every) }
            items(joinable.orEmpty(), key = { it.series.id }) { series ->
                Row(
                    Modifier.fillMaxWidth().clip(RowShape).clickable { join(series) }.heightIn(min = 52.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        series.series.title.ifBlank { "Untitled" },
                        style = MaterialTheme.typography.bodyLarge,
                        modifier = Modifier.weight(1f),
                    )
                    Text(counted(series.total), style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                }
            }
            item(key = "new") {
                OutlineButton({ making = true }, Modifier.padding(top = 10.dp)) {
                    ButtonIcon(Lucide.Plus)
                    Text(if (name.isEmpty()) "New series" else "New series “$name”")
                }
            }
        }
    }
}

@Composable
fun SeriesScreen(
    id: String,
    onBack: () -> Unit,
    onSearch: () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
    onGo: (Place) -> Unit,
) {
    val app = LocalContext.current.arza
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val item by rememberAnswer(app.questions.item(id)).now.collectAsState()
    LaunchedEffect(item.value) { item.value?.let(edits::seen) }
    val answer = rememberAnswer(app.questions.oneSeries(id))
    val there by answer.now.collectAsState()
    val series = there.value
    val gone = there.problem?.gone == true || item.problem?.gone == true
    var arranging by rememberSaveable { mutableStateOf(false) }
    var adding by rememberSaveable { mutableStateOf(false) }
    BackHandler(enabled = arranging) { arranging = false }
    val info = series?.titleKind?.let(::kindInfo)

    Column(Modifier.fillMaxSize().imePadding(), horizontalAlignment = Alignment.CenterHorizontally) {
        ThingBar(if (arranging) ({ arranging = false }) else onBack) {
            if (series != null && !gone) {
                SaveIndicator(now.state, Modifier.padding(end = 4.dp), quiet = true)
                if (arranging) return@ThingBar QuietButton({ arranging = false }) { Text("Done") }
                BarIcon(Lucide.Plus, "Add ${info?.noun ?: "a title"}") { adding = true }
                if (series.total > 0) BarIcon(Lucide.ListOrdered, "Rearrange") { arranging = true }
                MoreMenu("More") {
                    Item("Show as one stack on the shelf", checked = series.collapse) {
                        app.scope.launch { app.change(id, EntityChange(properties = seriesChange { collapse = !series.collapse })) }
                    }
                    HideOrDelete(series.series, onGone = onBack)
                }
            }
            BarIcon(Lucide.Search, "Search or add", onClick = onSearch)
        }
        when {
            gone -> Missing("series", Place.Media, onGo)
            series == null -> NotYet(answer, there)
            else -> {
                val head: @Composable () -> Unit = {
                    OutOfDate(answer, there)
                    SaveNotice(edits, onOpenId)
                    SeriesHead(series, edits)
                }
                if (arranging) Arrange(series, head) else Volumes(series, head, onAdd = { adding = true }, onOpen)
            }
        }
    }
    if (adding && series != null)
        AddMember(series, onClose = { adding = false }) { title -> app.scope.launch { app.changeSeries(id, withLast(title.id)) } }
}

@Composable
private fun SeriesHead(series: SeriesView, edits: Edits) {
    val kind = series.titleKind
    val verb = doneVerb(kind).lowercase()
    val small = MaterialTheme.typography.bodyMedium
    val muted = LocalArzaColors.current.mutedText
    Column(Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 18.dp)) {
        TitleField(edits, MaterialTheme.typography.headlineMedium)
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            itemVerticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.padding(top = 4.dp),
        ) {
            Text(plural(series.total, kind?.let { kindInfo(it).noun } ?: "title"), style = small, color = muted)
            if (series.total > 0) {
                ShelfProgressBar(series.done, series.total, Modifier.width(128.dp))
                Text(if (series.done == series.total) "all $verb" else "${series.done} $verb", style = small, color = muted)
            }
        }
    }
}

@Composable
private fun Volumes(series: SeriesView, head: @Composable () -> Unit, onAdd: () -> Unit, onOpen: (Entity) -> Unit) {
    val info = series.titleKind?.let(::kindInfo)
    val next =
        series.items.firstOrNull { it.item.properties.status == TitleStatus.InProgress } ?: series.items.firstOrNull { !it.item.finished() }
    LazyVerticalGrid(
        GridCells.Adaptive(if (textIsLarge()) LARGE_TILE else TILE),
        Modifier.fillMaxSize(),
        contentPadding = pagePadding(4),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item(key = "head", span = { GridItemSpan(maxLineSpan) }) { Column { head() } }
        items(series.items.size, key = { series.items[it].item.id }) { i ->
            val (item, label) = series.items[i]
            Column(Modifier.clip(RowShape).clickable { onOpen(item) }) {
                Box(Modifier.fillMaxWidth().aspectRatio(2f / 3f), contentAlignment = Alignment.BottomCenter) {
                    Poster(item, Modifier.ringed(series.done > 0 && item.id == next?.item?.id))
                }
                Text(
                    numbered(label, i, item.title),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(start = 4.dp, end = 4.dp, top = 6.dp),
                )
                Row(
                    Modifier.padding(start = 4.dp, top = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Standing(item.properties.status, item.kind, item.metadata.year)
                }
            }
        }
        if (series.items.isEmpty())
            item(key = "none", span = { GridItemSpan(maxLineSpan) }) {
                Column {
                    Quiet("Nothing in it yet. Put the ${info?.plural?.lowercase() ?: "titles"} that belong together here, in their order.")
                    TeachButton(Lucide.Plus, "Add ${info?.noun ?: "a title"}", onAdd)
                }
            }
    }
}

@Composable
private fun Arrange(series: SeriesView, head: @Composable () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val id = series.series.id
    var saving by remember { mutableIntStateOf(0) }
    val busy = saving > 0

    fun save(change: (List<SeriesEntry>) -> List<SeriesEntry>) {
        saving++
        app.scope.launch {
            app.changeSeries(id, change)
            saving--
        }
    }
    LazyColumn(Modifier.widthIn(max = PageWidth).fillMaxSize(), contentPadding = pagePadding(4)) {
        item(key = "head") { Column { head() } }
        itemsIndexed(series.items, key = { _, it -> it.item.id }) { i, (item, label) ->
            Column(Modifier.animateItem()) {
                Row(Modifier.fillMaxWidth().padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.width(36.dp)) { Poster(item) }
                    Column(Modifier.weight(1f).padding(horizontal = 12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(item.title, style = MaterialTheme.typography.bodyMedium)
                        VolumeNumber(label.orEmpty(), "${i + 1}", "Number of ${item.title}") { save(called(item.id, it)) }
                    }
                    BarIcon(Lucide.ArrowUp, "Move ${item.title} up", enabled = i > 0 && !busy) { save(moved(item.id, -1)) }
                    BarIcon(Lucide.ArrowDown, "Move ${item.title} down", enabled = i < series.items.lastIndex && !busy) {
                        save(moved(item.id, 1))
                    }
                    BarIcon(Lucide.X, "Take ${item.title} out of the series", enabled = !busy) { save(without(item.id)) }
                }
                HorizontalDivider(color = colors.border)
            }
        }
    }
}

@Composable
private fun VolumeNumber(label: String, place: String, name: String, onLabel: (String) -> Unit) {
    val colors = LocalArzaColors.current
    val focus = LocalFocusManager.current
    val ink = MaterialTheme.colorScheme.onBackground
    val style = MaterialTheme.typography.bodySmall.copy(fontFeatureSettings = "lnum, tnum")
    var typed by rememberSaveable(label) { mutableStateOf(label) }
    val save by rememberUpdatedState(onLabel)
    val was by rememberUpdatedState(label)

    fun commit() {
        if (typed.trim() != was.trim()) save(typed.trim())
    }
    DisposableEffect(Unit) { onDispose(::commit) }
    BasicTextField(
        value = typed,
        onValueChange = { typed = it },
        textStyle = style.copy(color = ink),
        singleLine = true,
        cursorBrush = SolidColor(ink),
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
        keyboardActions = KeyboardActions(onDone = { focus.clearFocus() }),
        modifier = Modifier.width(grown(72.dp)).onFocusChanged { if (!it.isFocused) commit() },
        decorationBox = { inner ->
            Box(Modifier.fieldLabel(name).clip(RowShape).background(colors.muted).padding(horizontal = 10.dp, vertical = 6.dp)) {
                if (typed.isEmpty()) Text(place, style = style, color = colors.mutedText)
                inner()
            }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AddMember(series: SeriesView, onClose: () -> Unit, onAdd: (TitleEntity) -> Unit) {
    val app = LocalContext.current.arza
    val kind = series.titleKind ?: return onClose()
    val info = kindInfo(kind)
    val answer = rememberAnswer(app.questions.shelf(kind))
    val now by answer.now.collectAsState()
    var words by rememberSaveable { mutableStateOf("") }
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    val inIt = remember(series) { series.items.mapTo(hashSetOf()) { it.item.id } }
    val left =
        remember(now.value, inIt, words) {
            now.value?.titles?.filter { it.id !in inIt && it.title.contains(words.trim(), ignoreCase = true) }?.sortedWith(byTitle)
        }
    BottomSheet(onClose, state) {
        LazyColumn(
            Modifier.imePadding().heightIn(min = 420.dp),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 20.dp),
        ) {
            item(key = "title") {
                SheetHeading("Add ${info.noun} to ${series.series.title}")
                FindField(
                    words,
                    { words = it },
                    "Find one of your ${info.plural.lowercase()}",
                    Modifier.fillMaxWidth().padding(bottom = 8.dp),
                )
            }
            if (left == null) return@LazyColumn item(key = "waiting") { NotYet(answer, now) }
            if (left.isEmpty())
                item(key = "none") {
                    Quiet("No other ${info.plural.lowercase()} ${if (words.isBlank()) "" else "like that "}in your library.")
                }
            items(left.take(MOST_LISTED), key = { it.id }) { title ->
                Row(
                    Modifier.fillMaxWidth()
                        .clip(RowShape)
                        .clickable {
                            onAdd(title)
                            scope.launch { state.hide() }.invokeOnCompletion { onClose() }
                        }
                        .padding(vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Box(Modifier.width(36.dp)) { Poster(title) }
                    Text(title.title, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    title.metadata.year?.let {
                        Text("$it", style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
                    }
                }
            }
        }
    }
}
