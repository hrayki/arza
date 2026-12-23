package app.arza.ui

import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.arza
import app.arza.data.BookEntity
import app.arza.data.Entity
import app.arza.data.EntityType
import app.arza.data.SeriesView
import app.arza.data.ShowEntity
import app.arza.data.TitleKind
import app.arza.data.TitleStatus
import app.arza.data.UpNextItem
import app.arza.data.after
import app.arza.data.asA
import app.arza.data.finished

private val tabs = listOf(null to "All") + mixedKinds.map { it to kindInfo(it).plural }

private const val AT_FIRST = 3
private val CARD = 300.dp
private val TILE = 100.dp
private val LARGE_TILE = 150.dp

private fun settings(context: Context) = context.getSharedPreferences("library", Context.MODE_PRIVATE)

fun lastKind(context: Context): TitleKind? = settings(context).getString("kind", null).let { last -> mixedKinds.find { it.value == last } }

fun keepKind(context: Context, kind: TitleKind?) = settings(context).edit { putString("kind", kind?.value ?: "all") }

private enum class Shown(val status: TitleStatus? = null) {
    All,
    Want(TitleStatus.Want),
    InProgress(TitleStatus.InProgress),
    Done(TitleStatus.Done),
    Dropped(TitleStatus.Dropped),
    Series,
}

private class ShelfPart(val heading: String?, val note: String, val entries: List<ShelfEntry>)

private fun partsOf(shown: Shown, sort: ShelfSort, items: List<ShelfItem>, series: List<SeriesView>): List<ShelfPart> =
    when {
        shown == Shown.Series -> listOf(ShelfPart(null, "", allSeries(series, items, sort).map(ShelfEntry::Series)))
        shown == Shown.Done && sort == ShelfSort.Finished ->
            byYearFinished(items).map { (year, on) ->
                ShelfPart(year.ifEmpty { "Some other time" }, howMany(on), on.map(ShelfEntry::Title))
            }
        else -> listOf(ShelfPart(null, "", buildShelf(items, series, shown.status, sort)))
    }

@Composable
private fun rememberSort(name: String, first: ShelfSort): MutableState<ShelfSort> {
    val context = LocalContext.current
    return remember(name) {
        val kept = settings(context).getString("sort.$name", null)
        mutableStateOf(ShelfSort.entries.find { it.name == kept } ?: first)
    }
}

@Composable
fun MediaScreen(kind: TitleKind?, onKind: (TitleKind?) -> Unit, onOpen: (Entity) -> Unit, onSheet: (Sheet) -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    val answer = rememberAnswer(app.questions.shelf(kind))
    val now by answer.now.collectAsState()
    val seriesAnswer = rememberAnswer(app.questions.series(kind))
    val seriesNow by seriesAnswer.now.collectAsState()
    var naming by remember { mutableStateOf(false) }
    var shown by rememberSaveable(kind) { mutableStateOf(Shown.All) }
    val ofShelf = rememberSort(kind?.value ?: "all", ShelfSort.Added)
    val ofDone = rememberSort("done", ShelfSort.Finished)

    fun add() = onSheet(Sheet.LookUp(kind ?: TitleKind.Movie))
    Adds(
        PageAct(
            ADD_TITLE,
            kind?.let { "Add ${kindInfo(it).noun}" } ?: "Add a movie, show, book…",
            typeIcon(kind?.asA() ?: EntityType.Movie),
            colors.indigo,
            ::add,
        ),
        PageAct("series", "New series", Lucide.Layers, colors.indigo) { naming = true },
    )

    val items = remember(now.value) { now.value?.let { shelfItems(it.titles, it.counts) } }
    val series = seriesNow.value.orEmpty()
    val counts = remember(items) { items.orEmpty().groupingBy { it.status }.eachCount() }
    val chips =
        remember(items, series, kind) {
            val labels = (kind?.let { kindInfo(it).statuses } ?: mixedStatuses).associate { it.id to it.label }
            Shown.entries
                .map { one ->
                    when (one) {
                        Shown.All -> Chip(one, "All", items.orEmpty().size)
                        Shown.Series -> Chip(one, "Series", series.size)
                        else -> Chip(one, one.status?.let(labels::get).orEmpty(), counts[one.status] ?: 0)
                    }
                }
                .filter { it.id == Shown.All || (it.count ?: 0) > 0 }
        }
    val view = shown.takeIf { one -> chips.any { it.id == one } } ?: Shown.All
    val sort = if (view == Shown.Done) ofDone else ofShelf
    val parts = remember(view, sort.value, items, series) { partsOf(view, sort.value, items.orEmpty(), series) }
    val upNext = rememberUpNext(kind)
    var allUpNext by rememberSaveable(kind) { mutableStateOf(false) }
    val grid = rememberSaveable(kind, saver = LazyGridState.Saver) { LazyGridState() }
    ToTop { grid.animateScrollToItem(0) }

    Column(Modifier.fillMaxSize().imePadding()) {
        PageTabs(tabs, kind, onKind, Modifier.padding(top = 4.dp))
        when {
            items == null || (seriesNow.value == null && seriesNow.problem == null) -> return@Column NotYet(answer, now)
            items.isEmpty() -> {
                val info = kind?.let(::kindInfo)
                return@Column Column(Modifier.padding(horizontal = PageMargin)) {
                    OutOfDate(answer, now)
                    Teach(
                        if (info == null) "Nothing here yet" else "No ${info.plural.lowercase()} yet",
                        info?.teach ?: "The movies, shows, books, games and podcasts you keep track of.",
                    ) {
                        TeachButton(Lucide.Plus, if (info == null) "Add a title" else "Add ${info.noun}", ::add)
                    }
                }
            }
        }
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val beside = maxOf(1, (maxWidth / CARD).toInt())
            LazyVerticalGrid(
                columns = GridCells.Adaptive(if (textIsLarge()) LARGE_TILE else TILE),
                state = grid,
                modifier = Modifier.fillMaxSize(),
                contentPadding = pagePadding(4),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                fun whole(key: String, content: @Composable () -> Unit) =
                    item(key = key, span = { GridItemSpan(maxLineSpan) }, contentType = key) { content() }

                top { OutOfDate(answer, now) }
                if (upNext.isNotEmpty()) whole("up next") { UpNext(upNext, beside, allUpNext, onAll = { allUpNext = !allUpNext }, onOpen) }
                whole("tools") {
                    PageTools(
                        Modifier.bleed(PageMargin).padding(top = if (upNext.isEmpty()) 6.dp else 14.dp, bottom = 10.dp),
                        right = {
                            SortBy((if (view == Shown.Done) ShelfSort.entries else shelfSorts).map { it to it.label }, sort.value) {
                                sort.value = it
                                val name = if (view == Shown.Done) "done" else kind?.value ?: "all"
                                settings(context).edit { putString("sort.$name", it.name) }
                            }
                        },
                    ) {
                        FilterChips(chips, view, { shown = it })
                    }
                }
                for (part in parts) {
                    if (part.heading != null) whole("year ${part.heading}") { SectionTitle(part.heading, note = part.note) }
                    items(part.entries, key = { it.key() }, contentType = { "tile" }) { entry ->
                        when (entry) {
                            is ShelfEntry.Title ->
                                TitleTile(entry.item, kind, finished = part.heading != null) { onOpen(entry.item.entity) }
                            is ShelfEntry.Series -> SeriesTile(entry.series, kind) { onOpen(entry.series.view.series) }
                        }
                    }
                }
                whole("sources") {
                    Column(Modifier.padding(top = 14.dp)) {
                        items.map { it.entity.kind }.distinct().filterNotNull().forEach { Attribution(sourceOf(it), it) }
                    }
                }
            }
        }
    }
    if (naming) NewSeriesDialog(kind ?: TitleKind.Book, onClose = { naming = false }, onMade = onOpen)
}

private fun ShelfEntry.key(): String =
    when (this) {
        is ShelfEntry.Title -> "title ${item.id}"
        is ShelfEntry.Series -> "series ${series.view.series.id}"
    }

@Composable
fun rememberUpNext(kind: TitleKind? = null): List<UpNextItem> {
    val app = LocalContext.current.arza
    val now by rememberAnswer(app.questions.upNext).now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val acted = remember(now.value, pending) { now.value?.after(pending).orEmpty().filterNot { it.item.finished() } }
    return steady(acted) { it.item.id }.filter { kind == null || it.item.kind == kind }
}

@Composable
private fun UpNext(all: List<UpNextItem>, beside: Int, open: Boolean, onAll: () -> Unit, onOpen: (Entity) -> Unit) {
    val colors = LocalArzaColors.current
    val most = maxOf(AT_FIRST, beside)
    val shown = if (open) all else all.take(most)
    Column(Modifier.padding(top = 6.dp)) {
        SectionTitle(
            "Up next",
            action =
                if (all.size <= most) null
                else ({ QuietButton(onAll, color = colors.mutedText) { Text(if (open) "Show fewer" else "Show all ${all.size}") } }),
        )
        shown.chunked(beside).forEachIndexed { at, row ->
            if (at > 0) HorizontalDivider(color = colors.border)
            Row(horizontalArrangement = Arrangement.spacedBy(24.dp)) {
                for (up in row) Next(up, Modifier.weight(1f), onOpen)
                repeat(beside - row.size) { Spacer(Modifier.weight(1f)) }
            }
        }
    }
}

@Composable
private fun Next(up: UpNextItem, modifier: Modifier, onOpen: (Entity) -> Unit) {
    val colors = LocalArzaColors.current
    val told = told(up)
    Row(
        modifier.clip(RowShape).clickable { onOpen(up.item) }.padding(vertical = 14.dp).height(IntrinsicSize.Min),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Box(Modifier.width(80.dp).align(Alignment.CenterVertically)) { Poster(up.item) }
        Column(Modifier.weight(1f).fillMaxHeight()) {
            Text(told.name, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (told.book != null) BookPage(told.book)
            else
                Text(
                    told.about,
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            Spacer(Modifier.weight(1f))
            FlowRow(
                Modifier.fillMaxWidth().padding(top = 6.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                itemVerticalAlignment = Alignment.CenterVertically,
            ) {
                told.mark?.let { mark ->
                    OutlineButton(mark.run, Modifier.semantics { contentDescription = mark.label }, enabled = !mark.done) {
                        ButtonIcon(Lucide.Check)
                        Text(doneVerb(up.item.kind))
                    }
                }
                if (told.total > 0 && told.book == null)
                    Text("${told.done} of ${told.total}", style = MaterialTheme.typography.labelMedium, color = colors.mutedText)
            }
            if (told.total > 0) ShelfProgressBar(told.done, told.total, Modifier.padding(top = 6.dp))
        }
    }
}

@Composable
private fun OnPoster(frame: Float, content: @Composable BoxScope.() -> Unit) =
    Box(Modifier.fillMaxWidth().aspectRatio(frame), contentAlignment = Alignment.BottomCenter, content = content)

@Composable
private fun Words(title: String, by: String?, below: @Composable RowScope.() -> Unit) {
    val small = MaterialTheme.typography.bodySmall
    val muted = LocalArzaColors.current.mutedText
    Column(Modifier.padding(top = 8.dp, bottom = 14.dp)) {
        Text(
            title.ifBlank { "Untitled" },
            style = MaterialTheme.typography.labelLarge,
            maxLines = nameLines(),
            overflow = TextOverflow.Ellipsis,
        )
        if (by != null) Text(by, style = small, color = muted, maxLines = nameLines(), overflow = TextOverflow.Ellipsis)
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp), content = below)
    }
}

@Composable
private fun Fact(text: String) =
    Text(
        text,
        style = MaterialTheme.typography.bodySmall,
        color = LocalArzaColors.current.mutedText,
        maxLines = nameLines(),
        overflow = TextOverflow.Ellipsis,
    )

@Composable
fun Standing(status: TitleStatus?, kind: TitleKind?, year: Int?) {
    if (status == null) return Fact(year?.toString().orEmpty())
    StatusDot(status)
    Fact(mediaStatusLabel(status, kind))
}

private fun progressOf(item: ShelfItem): Pair<Int, Int>? {
    val title = item.entity
    return when {
        title is ShowEntity -> item.episodesWatched to item.episodesAired
        title is BookEntity && item.status == TitleStatus.InProgress -> (title.properties.currentPage ?: 0) to (title.metadata.pages ?: 0)
        else -> null
    }?.takeIf { (done, total) -> item.status != TitleStatus.Done && done > 0 && total > 0 }
}

@Composable
private fun TitleTile(item: ShelfItem, kind: TitleKind?, finished: Boolean, onOpen: () -> Unit) {
    val title = item.entity
    val year = title.metadata.year
    Column(Modifier.clip(RowShape).clickable(onClick = onOpen)) {
        OnPoster(posterRatio(kind)) {
            Poster(title)
            progressOf(item)?.let { (done, total) ->
                ShelfProgressBar(
                    done,
                    total,
                    Modifier.align(Alignment.BottomCenter).padding(5.dp),
                    color = Color.White,
                    track = Color.Black.copy(alpha = 0.45f),
                )
            }
        }
        Words(title.title, (title as? BookEntity)?.metadata?.authors?.joinToString(", ")?.ifEmpty { null }) {
            if (finished) Fact(dateIn(title.properties.finishedOn)?.let { shortDay(it) } ?: year?.toString().orEmpty())
            else Standing(item.status, title.kind, year)
        }
    }
}

@Composable
private fun SeriesTile(s: ShelfSeries, kind: TitleKind?, onOpen: () -> Unit) {
    val series = s.view.series
    val cover = s.current?.takeIf { it in s.matching } ?: s.matching.firstOrNull()
    val at = s.members.indexOf(cover)
    val behind = if (cover == null) emptyList() else (s.members.drop(at + 1) + s.members.take(at)).take(2)
    Column(Modifier.clip(RowShape).clickable(onClick = onOpen)) {
        OnPoster(posterRatio(kind)) {
            if (cover == null) {
                Box(
                    Modifier.fillMaxSize().clip(PictureShape).border(1.dp, LocalArzaColors.current.input, PictureShape),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Lucide.Layers, null, tint = LocalArzaColors.current.mutedText, modifier = Modifier.size(24.dp))
                }
                return@OnPoster
            }
            behind.withIndex().reversed().forEach { (i, member) ->
                Box(Modifier.padding(horizontal = (5 * (i + 1)).dp).graphicsLayer { translationY = -(5 * (i + 1)).dp.toPx() }) {
                    Poster(member.item.entity)
                    Box(Modifier.matchParentSize().clip(PictureShape).background(Color.Black.copy(alpha = 0.12f * (i + 1))))
                }
            }
            Poster(cover.item.entity)
        }
        Words(series.title, "${s.done} of ${s.members.size} ${doneVerb(s.view.titleKind).lowercase()}") { Fact(standing(s)) }
    }
}
