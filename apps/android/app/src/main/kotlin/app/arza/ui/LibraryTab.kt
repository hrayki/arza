package app.arza.ui

import android.content.Context
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SwapVert
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.CatalogResult
import app.arza.data.Edit
import app.arza.data.EntitySummary
import app.arza.data.SeriesView
import app.arza.data.UpNextItem
import app.arza.data.userMessage
import java.time.LocalDate
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private val shelfTabs = listOf("all" to "All") + mixedKinds.map { it to kindInfo(it).plural } + ("article" to "Articles")

private fun settings(context: Context) = context.getSharedPreferences("library", Context.MODE_PRIVATE)

suspend fun setMediaStatus(app: ArzaApp, id: String, status: String): Boolean =
    app.change(id, Edit(properties = buildJsonObject { put("status", status) }))

private suspend fun settleShow(app: ArzaApp, showId: String) {
    val show = app.api.getEntity(showId)
    if (show.type != "show" && show.type != "podcast") return
    val on = LocalDate.now().toString()
    val regular = app.api.listAll("episode", parentId = showId).filter { it.properties.intVal("season") > 0 }
    val aired = regular.filter { it.metadata.str("aired").let { a -> a.isNotEmpty() && a <= on } }
    val want = if (aired.isNotEmpty() && aired.all { it.properties.bool("done") }) "done" else "in_progress"
    if (show.properties.str("status") != want) setMediaStatus(app, showId, want)
}

suspend fun markEpisodes(app: ArzaApp, ids: List<String>, done: Boolean, showId: String?): Boolean = runCatching {
    ids.forEach { app.api.toggleEpisode(it, done) }
    if (showId != null) settleShow(app, showId)
}
    .onFailure { app.notify(it.userMessage()) }
    .isSuccess

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryTab(refreshSignal: Int, onOpenTitle: (String) -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var kind by rememberSaveable { mutableStateOf(settings(context).getString("kind", "all") ?: "all") }
    val mixed = kind == "all"
    val media = kind != "article"
    var sort by
        remember(kind) {
            mutableStateOf(
                runCatching { ShelfSort.valueOf(settings(context).getString("sort.$kind", null) ?: "Added") }.getOrDefault(ShelfSort.Added)
            )
        }
    var status by rememberSaveable(kind) { mutableStateOf("all") }
    var openSeriesId by rememberSaveable(kind) { mutableStateOf<String?>(null) }
    var items by remember(kind) { mutableStateOf<List<ShelfItem>?>(null) }
    var series by remember(kind) { mutableStateOf<List<SeriesView>>(emptyList()) }
    var upNext by remember { mutableStateOf<List<UpNextItem>>(emptyList()) }
    var error by remember(kind) { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }
    var showAdd by rememberSaveable { mutableStateOf(false) }
    var seriesPage by remember { mutableStateOf<SeriesView?>(null) }
    var sortMenu by remember { mutableStateOf(false) }

    LaunchedEffect(refreshSignal, kind, reloads) {
        runCatching {
            coroutineScope {
                val kinds = if (mixed) mixedKinds else listOf(kind)
                val lists = kinds.map { k -> async { app.api.listAll(k) } }
                val episodes = async { if (kind == "show" || mixed) app.api.listAll("episode") else emptyList() }
                val s = async { if (media) app.api.listSeries(if (mixed) null else kind) else emptyList() }
                val u = async { if (media) runCatching { app.api.upNext() }.getOrDefault(emptyList()) else emptyList() }
                Triple(shelfItems(lists.awaitAll().flatten(), episodes.await()), s.await(), u.await())
            }
        }
            .onSuccess { (i, s, u) ->
                items = i
                series = s
                upNext = u
                error = null
            }
            .onFailure { error = it.userMessage() }
    }

    val all = items.orEmpty()
    val shelf = remember(all, series, status, sort) { buildShelf(all, series, status, sort) }
    val strip = remember(series, all) { seriesOnShelf(series, all).let { carded -> series.filter { it.series.id !in carded } } }
    val counts = remember(all) { all.groupingBy { it.status }.eachCount() }
    val shownUpNext =
        remember(upNext, kind) {
            (if (mixed) upNext else upNext.filter { it.item.type == kind }).filter { it.nextEpisode != null || it.series != null }
        }
    val openSeries = shelf.firstNotNullOfOrNull { e -> (e as? ShelfEntry.Series)?.series?.takeIf { it.view.series.id == openSeriesId } }
    val filtered = status != "all"

    BackHandler(enabled = openSeries != null) { openSeriesId = null }

    BoxWithConstraints(modifier = Modifier.fillMaxSize()) {
        val gap = 14.dp
        val inner = maxWidth - 32.dp
        val articlesOnly = shelf.isNotEmpty() && shelf.all { it is ShelfEntry.Title && it.item.entity.type == "article" }
        val cols = if (articlesOnly) columnsFor(inner, 250.dp, gap, 1) else columnsFor(inner, 140.dp, gap, 2)
        val rows = remember(shelf, cols) { shelf.chunked(cols) }
        val listState = rememberLazyListState()

        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 104.dp),
        ) {
            item(key = "kinds") {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    LazyRow(modifier = Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                        items(shelfTabs, key = { it.first }) { (k, label) ->
                            TabText(label, selected = kind == k) {
                                kind = k
                                settings(context).edit { putString("kind", k) }
                            }
                        }
                    }
                    IconButton(onClick = { showAdd = true }) {
                        Icon(Icons.Default.Add, contentDescription = if (mixed) "Add" else "Add ${kindInfo(kind).noun}")
                    }
                }
                HorizontalDivider(color = colors.border)
            }

            if (all.isNotEmpty()) {
                item(key = "tools") {
                    Row(modifier = Modifier.fillMaxWidth().padding(top = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                        val options =
                            listOf(MediaStatus("all", "All") to all.size) +
                                (if (mixed) mixedStatuses else kindInfo(kind).statuses)
                                    .map { it to (counts[it.id] ?: 0) }
                                    .filter { it.second > 0 }
                        LazyRow(modifier = Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            items(options, key = { it.first.id }) { (s, n) ->
                                CountChip(s.label, n, selected = status == s.id) { status = s.id }
                            }
                        }
                        Box {
                            TextButton(onClick = { sortMenu = true }, modifier = Modifier.heightIn(min = 40.dp)) {
                                Icon(Icons.Default.SwapVert, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(4.dp))
                                Text(sort.label, style = MaterialTheme.typography.labelMedium)
                            }
                            DropdownMenu(expanded = sortMenu, onDismissRequest = { sortMenu = false }) {
                                ShelfSort.entries.forEach { s ->
                                    DropdownMenuItem(
                                        text = { Text(s.label) },
                                        trailingIcon = { if (s == sort) Icon(Icons.Default.Check, null, modifier = Modifier.size(16.dp)) },
                                        onClick = {
                                            sort = s
                                            settings(context).edit { putString("sort.$kind", s.name) }
                                            sortMenu = false
                                        },
                                    )
                                }
                            }
                        }
                    }
                }
            }

            if (media && items != null && shownUpNext.isNotEmpty()) {
                item(key = "up-next") {
                    Column(modifier = Modifier.padding(top = 16.dp)) {
                        Text("Up next", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(bottom = 8.dp))
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            items(shownUpNext, key = { it.nextEpisode?.id ?: it.item.id }) { entry ->
                                UpNextCard(
                                    entry,
                                    onOpen = { onOpenTitle(entry.item.id) },
                                    onDone = {
                                        scope.launch {
                                            val ep = entry.nextEpisode
                                            if (ep == null) {
                                                val done = buildJsonObject { put("status", "done") }
                                                if (app.change(entry.item.id, Edit(properties = done))) {
                                                    app.notify("${doneVerb(entry.item.type)}: ${entry.item.title}")
                                                }
                                            } else if (markEpisodes(app, listOf(ep.id), true, entry.item.id)) {
                                                val s = ep.properties.intVal("season")
                                                val n = ep.properties.intVal("number")
                                                app.notify(
                                                    if (entry.item.type == "podcast") "Listened: ${ep.title}" else "Watched S${s}E$n"
                                                )
                                            }
                                            reloads++
                                        }
                                    },
                                )
                            }
                        }
                    }
                }
            }

            if (strip.isNotEmpty()) {
                item(key = "strip") {
                    Column(modifier = Modifier.padding(top = 16.dp)) {
                        Text("Series", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(bottom = 8.dp))
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            items(strip, key = { it.series.id }) { s ->
                                Row(
                                    modifier =
                                        Modifier.heightIn(min = 40.dp)
                                            .clip(RoundedCornerShape(12.dp))
                                            .background(colors.surfaceCard)
                                            .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                                            .clickable { seriesPage = s }
                                            .padding(horizontal = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Icon(Icons.Default.Layers, null, tint = colors.mutedText, modifier = Modifier.size(14.dp))
                                    Text(
                                        s.series.title,
                                        style = MaterialTheme.typography.labelLarge,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text("${s.done}/${s.total}", style = MaterialTheme.typography.labelMedium, color = colors.mutedText)
                                }
                            }
                        }
                    }
                }
            }

            item(key = "gap") { Spacer(Modifier.height(18.dp)) }

            when {
                items == null && error != null -> item(key = "error") { ErrorState(error!!, onRetry = { reloads++ }) }
                items == null -> item(key = "loading") { LoadingState() }
                all.isEmpty() -> {
                    item(key = "empty") {
                        val info = kindInfo(kind)
                        EmptyPlaceholder(
                            icon = Icons.AutoMirrored.Filled.LibraryBooks,
                            title = if (mixed) "Nothing here yet" else "No ${info.plural.lowercase()} yet",
                            subtitle = if (mixed) "The movies, shows, books, games and podcasts you keep track of." else info.teach,
                            action = {
                                OutlinedButton(onClick = { showAdd = true }) {
                                    Icon(Icons.Default.Add, null, modifier = Modifier.size(16.dp))
                                    Spacer(Modifier.width(6.dp))
                                    Text(if (mixed) "Add" else "Add ${info.noun}")
                                }
                            },
                        )
                    }
                }
                shelf.isEmpty() ->
                    item(key = "none") {
                        Text("Nothing with this status.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
                    }
                else -> {
                    if (error != null) item(key = "stale") { InlineNotice(error!!) { reloads++ } }
                    rows.forEachIndexed { r, row ->
                        item(key = "row-$r-${row.first().key()}") {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(bottom = 22.dp),
                                horizontalArrangement = Arrangement.spacedBy(gap),
                            ) {
                                row.forEach { e ->
                                    Box(Modifier.weight(1f)) {
                                        when (e) {
                                            is ShelfEntry.Title ->
                                                if (articlesOnly) ArticleCard(e.item.entity) { onOpenTitle(e.item.id) }
                                                else TitleCard(e.item) { onOpenTitle(e.item.id) }
                                            is ShelfEntry.Series -> {
                                                val id = e.series.view.series.id
                                                SeriesCard(e.series, filtered, open = openSeriesId == id) {
                                                    openSeriesId = if (openSeriesId == id) null else id
                                                    if (openSeriesId != null)
                                                        scope.launch { revealRow(listState, "row-$r-${row.first().key()}") }
                                                }
                                            }
                                        }
                                    }
                                }
                                repeat(cols - row.size) { Spacer(Modifier.weight(1f)) }
                            }
                        }
                        val here = openSeries?.takeIf { s ->
                            row.any { (it as? ShelfEntry.Series)?.series?.view?.series?.id == s.view.series.id }
                        }
                        if (here != null) {
                            item(key = "panel-${here.view.series.id}") {
                                SeriesPanel(
                                    here,
                                    filtered,
                                    columns = columnsFor(inner - 32.dp, 96.dp, 12.dp, 3),
                                    onOpenTitle = onOpenTitle,
                                    onSeriesPage = { seriesPage = here.view },
                                    onClose = { openSeriesId = null },
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    if (showAdd) {
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { showAdd = false },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            AddCatalogSheet(
                initialKind = if (mixed) "movie" else kind,
                kept = all.map { it.entity },
                onOpen = { id ->
                    showAdd = false
                    reloads++
                    onOpenTitle(id)
                },
            )
        }
    }

    seriesPage?.let { s ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { seriesPage = null },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            SeriesDetailSheet(
                series = s,
                onOpenTitle = { id ->
                    seriesPage = null
                    onOpenTitle(id)
                },
            )
        }
    }
}

private fun ShelfEntry.key(): String =
    when (this) {
        is ShelfEntry.Title -> item.id
        is ShelfEntry.Series -> series.view.series.id
    }

private suspend fun revealRow(state: LazyListState, key: String) {
    val info = state.layoutInfo
    val row = info.visibleItemsInfo.firstOrNull { it.key == key } ?: return
    if (row.offset > (info.viewportEndOffset - info.viewportStartOffset) * 2 / 5) state.animateScrollToItem(row.index)
}

private fun columnsFor(width: Dp, min: Dp, gap: Dp, fallback: Int): Int = maxOf(fallback, ((width + gap) / (min + gap)).toInt())

@Composable
private fun TabText(label: String, selected: Boolean, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    Column(
        modifier = Modifier.heightIn(min = 44.dp).clip(RoundedCornerShape(6.dp)).clickable(onClick = onClick).padding(horizontal = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text(
            label,
            style = MaterialTheme.typography.labelLarge.copy(fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium),
            color = if (selected) MaterialTheme.colorScheme.onBackground else colors.mutedText,
            modifier = Modifier.padding(top = 10.dp, bottom = 8.dp),
        )
        Box(
            Modifier.width(24.dp)
                .height(2.dp)
                .clip(RoundedCornerShape(1.dp))
                .background(if (selected) MaterialTheme.colorScheme.onBackground else Color.Transparent)
        )
    }
}

@Composable
fun CountChip(label: String, count: Int?, selected: Boolean, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    Box(modifier = Modifier.heightIn(min = 40.dp).clickable(onClick = onClick), contentAlignment = Alignment.Center) {
        Row(
            modifier =
                Modifier.clip(RoundedCornerShape(999.dp))
                    .background(if (selected) MaterialTheme.colorScheme.onBackground else colors.surfaceRaised)
                    .padding(horizontal = 12.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val fg = if (selected) MaterialTheme.colorScheme.background else colors.mutedText
            Text(label, style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal), color = fg)
            if (count != null)
                Text(
                    " $count",
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = fg.copy(alpha = 0.6f),
                )
        }
    }
}

@Composable
fun StatusDot(status: String, modifier: Modifier = Modifier) {
    Box(modifier.size(8.dp).clip(CircleShape).background(mediaStatusColor(status)))
}

private fun posterRatio(kind: String) =
    when (kind) {
        "podcast" -> 1f
        "article" -> 1.91f
        else -> 2f / 3f
    }

@Composable
private fun Poster(item: EntitySummary, modifier: Modifier = Modifier) {
    val app = LocalContext.current.arza
    ArtworkBox(
        imageUrl = posterUrlFor(item.metadata, app.api, large = false),
        title = item.title,
        cornerRadius = 3.dp,
        modifier = modifier.fillMaxWidth().aspectRatio(posterRatio(item.type)),
    )
}

@Composable
private fun TitleCard(it: ShelfItem, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val e = it.entity
    val authors = e.metadata.strList("authors").joinToString(", ")
    val pages = if (e.type == "book") bookPagesFor(e.metadata) else 0
    val page = e.properties.intVal("current_page")
    val year = e.metadata.str("year").ifBlank { e.metadata.intVal("year").takeIf { y -> y > 0 }?.toString().orEmpty() }
    Column(
        modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Poster(e)
        if (e.type == "show" && it.episodesAired > 0) ShelfProgressBar(it.episodesWatched, it.episodesAired)
        if (e.type == "book" && e.properties["current_page"] != null && pages > 0) ShelfProgressBar(page, pages)
        Column {
            Text(e.title, style = MaterialTheme.typography.labelLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (e.type == "book" && authors.isNotBlank()) {
                Text(
                    authors,
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (it.status.isNotBlank()) StatusDot(it.status)
                Text(
                    listOf(if (it.status.isNotBlank()) mediaStatusLabel(it.status, e.type) else "", year)
                        .filter { s -> s.isNotBlank() }
                        .joinToString(" · "),
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun ArticleCard(e: EntitySummary, onOpen: () -> Unit) {
    val colors = LocalArzaColors.current
    val site = e.metadata.str("site")
    val minutes = e.metadata.intVal("reading_minutes")
    val status = e.properties.str("status")
    Column(
        modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Poster(e)
        Column {
            Text(e.title, style = MaterialTheme.typography.labelLarge, maxLines = 2, overflow = TextOverflow.Ellipsis)
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.padding(top = 2.dp),
            ) {
                StatusDot(status)
                Text(
                    listOf(site, if (minutes > 0) "$minutes min read" else "", mediaStatusLabel(status, "article"))
                        .filter { it.isNotBlank() }
                        .joinToString(" · "),
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun SeriesCard(s: ShelfSeries, filtered: Boolean, open: Boolean, onToggle: () -> Unit) {
    val colors = LocalArzaColors.current
    val cover = s.current?.takeIf { it in s.matching } ?: s.matching.first()
    val at = s.members.indexOf(cover)
    val behind = (s.members.drop(at + 1) + s.members.take(at)).take(2)
    Column(
        modifier =
            Modifier.clip(RoundedCornerShape(6.dp))
                .clickable(onClickLabel = if (open) "Close ${s.view.series.title}" else "Open ${s.view.series.title}", onClick = onToggle),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(modifier = Modifier.padding(top = 12.dp)) {
            Poster(cover.item.entity, modifier = Modifier.alpha(0f))
            behind.asReversed().forEachIndexed { i, m ->
                val depth = behind.size - i
                Box(Modifier.matchParentSize().padding(horizontal = (6 * depth).dp).offset(y = (-6 * depth).dp)) {
                    Poster(m.item.entity, modifier = Modifier.matchParentSize())
                    Box(
                        Modifier.matchParentSize()
                            .clip(RoundedCornerShape(3.dp))
                            .background(Color.Black.copy(alpha = if (depth == 1) 0.1f else 0.25f))
                    )
                }
            }
            Box(Modifier.matchParentSize().offset(y = if (open) (-2).dp else 0.dp)) {
                Poster(cover.item.entity, modifier = Modifier.matchParentSize())
            }
        }
        ShelfProgressBar(s.done, s.members.size)
        Column {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    s.view.series.title,
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Icon(
                    Icons.Default.ExpandMore,
                    null,
                    tint = colors.mutedText,
                    modifier = Modifier.size(16.dp).rotate(if (open) 180f else 0f),
                )
            }
            Text(
                countLine(s, filtered),
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                color = colors.mutedText,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val (st, text) = nextLine(s)
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                StatusDot(st)
                Text(
                    text,
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun SeriesPanel(
    s: ShelfSeries,
    filtered: Boolean,
    columns: Int,
    onOpenTitle: (String) -> Unit,
    onSeriesPage: () -> Unit,
    onClose: () -> Unit,
) {
    val colors = LocalArzaColors.current
    Column(
        modifier =
            Modifier.fillMaxWidth()
                .padding(bottom = 22.dp)
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surfaceCard)
                .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                .padding(16.dp)
    ) {
        Row(verticalAlignment = Alignment.Top) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    s.view.series.title,
                    style = MaterialTheme.typography.titleLarge.copy(fontSize = 20.sp, lineHeight = 24.sp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    countLine(s, filtered),
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
            TextButton(onClick = onSeriesPage) {
                Text("Series page", style = MaterialTheme.typography.labelMedium, color = colors.mutedText)
                Icon(Icons.Default.ChevronRight, null, tint = colors.mutedText, modifier = Modifier.size(14.dp))
            }
            IconButton(onClick = onClose) {
                Icon(Icons.Default.Close, contentDescription = "Close ${s.view.series.title}", tint = colors.mutedText)
            }
        }
        Spacer(Modifier.height(12.dp))
        s.members.chunked(columns).forEach { row ->
            Row(modifier = Modifier.fillMaxWidth().padding(bottom = 16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                row.forEach { m ->
                    val st = m.item.status
                    val dim = filtered && m !in s.matching
                    Column(
                        modifier =
                            Modifier.weight(1f).alpha(if (dim) 0.5f else 1f).clip(RoundedCornerShape(6.dp)).clickable {
                                onOpenTitle(m.item.id)
                            },
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Poster(m.item.entity)
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(m.number, style = MaterialTheme.typography.labelMedium, color = colors.mutedText, maxLines = 1)
                            Text(
                                m.item.entity.title,
                                style = MaterialTheme.typography.labelMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            StatusDot(st)
                            Text(
                                if (st.isNotBlank()) mediaStatusLabel(st, m.item.entity.type) else "No status",
                                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Normal),
                                color = colors.mutedText,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
                repeat(columns - row.size) { Spacer(Modifier.weight(1f)) }
            }
        }
    }
}

@Composable
private fun UpNextCard(entry: UpNextItem, onOpen: () -> Unit, onDone: () -> Unit) {
    val colors = LocalArzaColors.current
    val ep = entry.nextEpisode
    val series = entry.series
    val season = ep?.properties?.intVal("season") ?: 0
    val num = ep?.properties?.intVal("number") ?: 0
    val heading = if (ep == null && series != null) series.title else entry.item.title
    val label =
        when {
            ep == null -> "${series?.number.orEmpty()} ${entry.item.title}".trim()
            entry.item.type == "show" && season > 0 -> "S${season}E$num · ${ep.title}"
            else -> ep.title
        }
    val doneLabel =
        when {
            ep == null && (entry.item.type == "show" || entry.item.type == "podcast") -> null
            ep == null -> "Mark ${entry.item.title} ${doneVerb(entry.item.type).lowercase()}"
            entry.item.type == "podcast" -> "Mark ${ep.title} listened"
            else -> "Mark ${ep.title} watched today"
        }
    Row(
        modifier =
            Modifier.width(288.dp)
                .clip(RoundedCornerShape(12.dp))
                .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                .clickable(onClick = onOpen)
                .padding(10.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(56.dp)) { Poster(entry.item) }
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(heading, style = MaterialTheme.typography.labelLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                label,
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                color = colors.mutedText,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (ep == null && series != null) {
                ShelfProgressBar(series.done, series.total, modifier = Modifier.padding(top = 6.dp))
            } else {
                ShelfProgressBar(entry.watched, entry.total, modifier = Modifier.padding(top = 6.dp))
            }
        }
        if (doneLabel != null) {
            Box(
                modifier = Modifier.size(40.dp).clip(CircleShape).clickable(onClickLabel = doneLabel, onClick = onDone),
                contentAlignment = Alignment.Center,
            ) {
                Box(Modifier.size(32.dp).border(1.dp, colors.border, CircleShape), contentAlignment = Alignment.Center) {
                    Icon(Icons.Default.Check, contentDescription = doneLabel, modifier = Modifier.size(16.dp))
                }
            }
        }
    }
}

@Composable
fun SeriesDetailSheet(series: SeriesView, onOpenTitle: (String) -> Unit) {
    val colors = LocalArzaColors.current
    val info = kindInfo(series.kind)
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column {
            Text(series.series.title, style = MaterialTheme.typography.titleLarge)
            Text(
                "${info.plural} series · ${series.done} of ${series.total} completed",
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
            )
        }
        if (series.total > 0) ShelfProgressBar(series.done, series.total)
        HorizontalDivider(color = colors.border)
        if (series.items.isEmpty()) {
            Text("No ${info.plural.lowercase()} in this series yet.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
        } else {
            LazyColumn(modifier = Modifier.fillMaxWidth().heightIn(max = 480.dp)) {
                val numbered = mutableListOf<Pair<String, EntitySummary>>()
                series.items.forEach { e ->
                    val label = e.label.trim().ifEmpty { (numbered.size + 1).toString() }
                    numbered += (if (label.all { it.isDigit() }) "#$label" else label) to e.item
                }
                items(numbered, key = { it.second.id }) { (number, item) ->
                    val st = item.properties.str("status")
                    Row(
                        modifier =
                            Modifier.fillMaxWidth()
                                .clip(RoundedCornerShape(6.dp))
                                .clickable { onOpenTitle(item.id) }
                                .padding(vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Text(
                            number,
                            style = MaterialTheme.typography.labelMedium,
                            color = colors.mutedText,
                            modifier = Modifier.width(44.dp),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Box(Modifier.width(40.dp)) { Poster(item) }
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(item.title, style = MaterialTheme.typography.labelLarge, maxLines = 2, overflow = TextOverflow.Ellipsis)
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                StatusDot(st)
                                Text(
                                    if (st.isNotBlank()) mediaStatusLabel(st, item.type) else "No status",
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                                    color = colors.mutedText,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AddCatalogSheet(initialKind: String, kept: List<EntitySummary>, onOpen: (String) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val articles = initialKind == "article"
    var kind by rememberSaveable { mutableStateOf(initialKind) }
    var query by rememberSaveable { mutableStateOf("") }
    var results by remember { mutableStateOf<List<CatalogResult>>(emptyList()) }
    var searched by remember { mutableStateOf("") }
    var searching by remember { mutableStateOf(false) }
    var adding by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    val info = kindInfo(kind)
    val inLibrary = { providerId: String -> kept.firstOrNull { it.type == kind && it.metadata.str("provider_id") == providerId }?.id }

    LaunchedEffect(query, kind) {
        val q = query.trim()
        if (q.length < 2) {
            results = emptyList()
            searched = ""
            error = null
            return@LaunchedEffect
        }
        delay(300)
        searching = true
        runCatching { app.api.searchCatalog(kind, q) }
            .onSuccess {
                results = it
                searched = q
                error = null
            }
            .onFailure { error = it.userMessage() }
        searching = false
    }

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(if (articles) "Save an article" else "Add to your library", style = MaterialTheme.typography.titleLarge)
        if (!articles) {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                items(mixedKinds) { k -> CountChip(kindLabel(k), null, selected = kind == k) { kind = k } }
            }
        }
        OutlinedTextField(
            value = query,
            onValueChange = { query = it },
            placeholder = { Text(searchHint(kind)) },
            leadingIcon = { Icon(Icons.Default.Search, null) },
            trailingIcon = { if (searching) CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        when {
            error != null -> Text(error!!, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
            query.trim().length < 2 ->
                Text(
                    if (kind == "article") "Paste the article's link; Arza reads its title, image and length."
                    else "Type a title to search ${sourceName(kind)}.",
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                )
            !searching && searched.isNotEmpty() && results.isEmpty() ->
                Text("No matches.", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        }
        if (results.isNotEmpty()) {
            LazyColumn(modifier = Modifier.fillMaxWidth().heightIn(max = 420.dp)) {
                items(results, key = { "${it.provider}:${it.id}" }) { r ->
                    val had = inLibrary(r.id)
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        ArtworkBox(
                            imageUrl = r.image.takeIf { it.isNotBlank() },
                            title = r.title,
                            cornerRadius = 3.dp,
                            modifier = Modifier.width(48.dp).aspectRatio(posterRatio(kind)),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                Text(
                                    r.title,
                                    style = MaterialTheme.typography.labelLarge,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                if (r.year.isNotBlank())
                                    Text(
                                        r.year,
                                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                                        color = colors.mutedText,
                                    )
                            }
                            if (r.byline.isNotBlank())
                                Text(
                                    r.byline,
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                                    color = colors.mutedText,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            if (r.overview.isNotBlank())
                                Text(
                                    r.overview,
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                                    color = colors.mutedText,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                        }
                        if (had != null) {
                            TextButton(onClick = { onOpen(had) }) {
                                Icon(Icons.Default.Check, null, modifier = Modifier.size(14.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("In library", style = MaterialTheme.typography.labelMedium)
                            }
                        } else {
                            OutlinedButton(
                                enabled = adding == null,
                                onClick = {
                                    adding = r.id
                                    scope.launch {
                                        runCatching { app.api.addTitle(kind, r.id) }
                                            .onSuccess {
                                                app.notify("Added “${it.entity.title}”")
                                                onOpen(it.entity.id)
                                            }
                                            .onFailure { app.notify(it.userMessage()) }
                                        adding = null
                                    }
                                },
                            ) {
                                if (adding == r.id) CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                                else Icon(Icons.Default.Add, null, modifier = Modifier.size(14.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("Add", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    }
                }
            }
        }
    }
}

fun kindLabel(kind: String) =
    when (kind) {
        "show" -> "TV show"
        else -> kindInfo(kind).noun.replaceFirstChar { it.uppercase() }
    }

private fun searchHint(kind: String) =
    when (kind) {
        "show" -> "Search TV shows…"
        "book" -> "Search books by title or author…"
        "article" -> "Paste a link to an article…"
        else -> "Search ${kindInfo(kind).plural.lowercase()}…"
    }

private fun sourceName(kind: String) =
    when (kind) {
        "show" -> "TVmaze"
        "book" -> "Open Library"
        "podcast" -> "Apple Podcasts"
        "article" -> "the web"
        else -> "Wikipedia"
    }
