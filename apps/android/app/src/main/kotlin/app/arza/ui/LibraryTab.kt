package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.CatalogResult
import app.arza.data.EntitySummary
import app.arza.data.SeriesView
import app.arza.data.UpNextItem
import kotlinx.coroutines.launch

private val libraryKinds =
    listOf(
        "book" to "Books",
        "movie" to "Movies",
        "show" to "Shows",
        "game" to "Games",
        "podcast" to "Podcasts",
        "article" to "Articles",
    )

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryTab(
    refreshSignal: Int,
    onOpenTitle: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var kind by remember { mutableStateOf("book") }
    var statusFilter by remember { mutableStateOf("all") }
    var items by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var seriesList by remember { mutableStateOf<List<SeriesView>>(emptyList()) }
    var upNext by remember { mutableStateOf<List<UpNextItem>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var showAdd by remember { mutableStateOf(false) }
    var openSeries by remember { mutableStateOf<SeriesView?>(null) }

    fun reload() {
        scope.launch {
            loading = true
            runCatching { app.api.listAll(kind) }.onSuccess { items = it }
            if (kind == "article") {
                seriesList = emptyList()
            } else {
                runCatching { app.api.listSeries(kind) }.onSuccess { seriesList = it }
            }
            runCatching { app.api.upNext() }.onSuccess { upNext = it }
            loading = false
        }
    }

    LaunchedEffect(refreshSignal, kind) { reload() }

    val collapsedSeries =
        remember(seriesList, statusFilter) {
            if (statusFilter == "all") seriesList.filter { it.collapse && it.items.isNotEmpty() } else emptyList()
        }
    val expandedSeries =
        remember(seriesList, statusFilter) {
            if (statusFilter == "all") seriesList.filter { !it.collapse && it.items.isNotEmpty() } else emptyList()
        }
    val collapsedItemIds = remember(collapsedSeries) { collapsedSeries.flatMap { s -> s.items.map { it.item.id } }.toSet() }
    val visible =
        remember(items, statusFilter, collapsedItemIds) {
            items.filter { (statusFilter == "all" || it.properties.str("status") == statusFilter) && it.id !in collapsedItemIds }
        }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 104.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        if (upNext.isNotEmpty()) {
            item(key = "up-next-section") {
                Column(modifier = Modifier.fillMaxWidth()) {
                    SectionLabel("Up next", accent = colors.ochre)
                    LazyRow(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        items(upNext, key = { it.nextEpisode.id }) { entry ->
                            val ep = entry.nextEpisode
                            val s = ep.properties.intVal("season")
                            val n = ep.properties.intVal("number")
                            val code =
                                if (s > 0 && n > 0) "S${s.toString().padStart(2, '0')}E${n.toString().padStart(2, '0')}"
                                else if (n > 0) "Ep $n" else ""
                            val cover = posterUrlFor(entry.item.metadata, app.api, large = false)
                            ArzaCard(
                                onClick = { onOpenTitle(entry.item.id) },
                                padding = PaddingValues(12.dp),
                                modifier = Modifier.width(268.dp),
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                    ArtworkBox(
                                        imageUrl = cover,
                                        title = entry.item.title,
                                        cornerRadius = 8.dp,
                                        modifier = Modifier.size(width = 48.dp, height = 66.dp),
                                    )
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                        Text(
                                            entry.item.title,
                                            style = MaterialTheme.typography.titleSmall,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Text(
                                            listOf(code, ep.title).filter { it.isNotBlank() }.joinToString(" · "),
                                            style = MaterialTheme.typography.bodySmall,
                                            color = colors.mutedText,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        if (entry.total > 0) {
                                            LinearProgressIndicator(
                                                progress = { (entry.watched.toFloat() / entry.total.toFloat()).coerceIn(0f, 1f) },
                                                modifier = Modifier.fillMaxWidth().height(4.dp).clip(RoundedCornerShape(2.dp)),
                                                color = colors.ochre,
                                                trackColor = colors.surfaceRaised,
                                            )
                                            Text(
                                                "${entry.watched}/${entry.total} · ${entry.remaining} left",
                                                style = MaterialTheme.typography.labelSmall,
                                                color = colors.subtleText,
                                            )
                                        }
                                    }
                                    Box(
                                        modifier =
                                            Modifier.size(34.dp)
                                                .clip(CircleShape)
                                                .background(colors.earth.copy(alpha = 0.14f))
                                                .border(1.dp, colors.earth.copy(alpha = 0.45f), CircleShape)
                                                .clickable {
                                                    scope.launch {
                                                        runCatching { app.api.toggleEpisode(ep.id, true) }
                                                        reload()
                                                    }
                                                },
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(
                                            Icons.Default.Check,
                                            contentDescription = "Mark episode done",
                                            tint = colors.earth,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "kind-pills") {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                    items(libraryKinds, key = { it.first }) { (k, label) ->
                        FilterChip(
                            selected = kind == k,
                            onClick = {
                                kind = k
                                statusFilter = "all"
                            },
                            label = { Text(label) },
                        )
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    LazyRow(
                        modifier = Modifier.weight(1f),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        items(
                            listOf("all" to "All", "in_progress" to "Active", "want" to "Want", "done" to "Done"),
                            key = { it.first },
                        ) { (st, lbl) ->
                            FilterChip(selected = statusFilter == st, onClick = { statusFilter = st }, label = { Text(lbl) })
                        }
                    }
                    IconButton(onClick = { showAdd = true }) {
                        Icon(Icons.Default.Add, contentDescription = "Add title", tint = colors.rubric)
                    }
                }
            }
        }

        if (expandedSeries.isNotEmpty()) {
            item(key = "series-strip") {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(expandedSeries, key = { it.series.id }) { s ->
                        ArzaCard(
                            onClick = { openSeries = s },
                            padding = PaddingValues(horizontal = 12.dp, vertical = 8.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Icon(
                                    Icons.Default.Layers,
                                    contentDescription = null,
                                    tint = colors.indigo,
                                    modifier = Modifier.size(15.dp),
                                )
                                Text(
                                    s.series.title,
                                    style = MaterialTheme.typography.labelLarge,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    "${s.done}/${s.total}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = colors.mutedText,
                                )
                            }
                        }
                    }
                }
            }
        }

        if (!loading && visible.isEmpty() && collapsedSeries.isEmpty()) {
            item(key = "empty") {
                val label = libraryKinds.firstOrNull { it.first == kind }?.second?.lowercase() ?: "items"
                EmptyPlaceholder(
                    icon = Icons.AutoMirrored.Filled.LibraryBooks,
                    title = "No $label here",
                    subtitle = "Search the catalog or save a link to build your shelf.",
                    action = { Button(onClick = { showAdd = true }) { Text("Add to library") } },
                )
            }
        } else {
            items(collapsedSeries, key = { "series:${it.series.id}" }) { s ->
                val nextUp = s.items.firstOrNull { it.item.properties.str("status") != "done" }?.item ?: s.items.firstOrNull()?.item
                val cover = nextUp?.let { posterUrlFor(it.metadata, app.api, large = false) }
                ArzaCard(onClick = { openSeries = s }, padding = PaddingValues(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        Box(modifier = Modifier.size(width = 56.dp, height = if (s.kind == "podcast") 56.dp else 78.dp)) {
                            Box(
                                modifier =
                                    Modifier.align(Alignment.TopEnd)
                                        .size(width = 50.dp, height = if (s.kind == "podcast") 50.dp else 72.dp)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(colors.surfaceRaised)
                                        .border(1.dp, colors.border, RoundedCornerShape(8.dp))
                            )
                            ArtworkBox(
                                imageUrl = cover,
                                title = s.series.title,
                                cornerRadius = 8.dp,
                                modifier =
                                    Modifier.align(Alignment.BottomStart)
                                        .size(width = 50.dp, height = if (s.kind == "podcast") 50.dp else 72.dp),
                            )
                        }
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                s.series.title,
                                style = MaterialTheme.typography.titleLarge.copy(fontSize = 19.sp, lineHeight = 23.sp),
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                StatusPill("Series", colors.indigo)
                                Text(
                                    "${s.done}/${s.total} finished",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = colors.mutedText,
                                )
                            }
                            if (s.total > 0) {
                                LinearProgressIndicator(
                                    progress = { (s.done.toFloat() / s.total.toFloat()).coerceIn(0f, 1f) },
                                    modifier = Modifier.fillMaxWidth().height(3.dp).clip(RoundedCornerShape(2.dp)),
                                    color = colors.indigo,
                                    trackColor = colors.surfaceRaised,
                                )
                            }
                        }
                    }
                }
            }

            items(visible, key = { it.id }) { item ->
                val status = item.properties.str("status")
                val cover = posterUrlFor(item.metadata, app.api, large = false)
                val authors =
                    when (item.type) {
                        "game" -> item.metadata.strList("developers").joinToString(", ")
                        else -> item.metadata.strList("authors").joinToString(", ")
                    }
                val year = item.metadata.str("year").ifBlank { item.metadata.intVal("year").takeIf { it > 0 }?.toString().orEmpty() }
                val sub = listOf(authors, year, item.properties.str("platform")).filter { it.isNotBlank() }.joinToString(" · ")
                val pages = if (item.type == "book") bookPagesFor(item.metadata) else 0
                val curPage = if (item.type == "book") item.properties.intVal("current_page") else 0

                ArzaCard(onClick = { onOpenTitle(item.id) }, padding = PaddingValues(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        ArtworkBox(
                            imageUrl = cover,
                            title = item.title,
                            cornerRadius = 8.dp,
                            modifier = Modifier.size(width = 50.dp, height = if (item.type == "podcast") 50.dp else 72.dp),
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                item.title,
                                style = MaterialTheme.typography.titleLarge.copy(fontSize = 19.sp, lineHeight = 23.sp),
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (sub.isNotBlank()) {
                                Text(
                                    sub,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = colors.mutedText,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                if (status.isNotBlank()) {
                                    StatusPill(mediaStatusLabel(status, item.type), mediaStatusColor(status))
                                }
                                if (pages > 0 && curPage > 0) {
                                    Text("$curPage / $pages p.", style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
                                }
                            }
                            if (pages > 0 && curPage > 0) {
                                LinearProgressIndicator(
                                    progress = { (curPage.toFloat() / pages.toFloat()).coerceIn(0f, 1f) },
                                    modifier = Modifier.fillMaxWidth().height(3.dp).clip(RoundedCornerShape(2.dp)),
                                    color = colors.indigo,
                                    trackColor = colors.surfaceRaised,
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
                kind = kind,
                onAdded = { id ->
                    showAdd = false
                    reload()
                    onOpenTitle(id)
                },
            )
        }
    }

    openSeries?.let { series ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { openSeries = null },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            SeriesDetailSheet(
                series = series,
                onOpenTitle = { id ->
                    openSeries = null
                    onOpenTitle(id)
                },
            )
        }
    }
}

@Composable
fun SeriesDetailSheet(series: SeriesView, onOpenTitle: (String) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val kindPlural = libraryKinds.firstOrNull { it.first == series.kind }?.second?.lowercase() ?: series.kind

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Icon(Icons.Default.Layers, contentDescription = null, tint = colors.indigo, modifier = Modifier.size(20.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(series.series.title, style = MaterialTheme.typography.titleLarge)
                Text(
                    "$kindPlural series · ${series.done} of ${series.total} finished",
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                )
            }
        }
        if (series.total > 0) {
            LinearProgressIndicator(
                progress = { (series.done.toFloat() / series.total.toFloat()).coerceIn(0f, 1f) },
                modifier = Modifier.fillMaxWidth().height(4.dp).clip(RoundedCornerShape(2.dp)),
                color = colors.indigo,
                trackColor = colors.surfaceRaised,
            )
        }
        HorizontalDivider(color = colors.border)
        if (series.items.isEmpty()) {
            Text("No volumes in this series yet.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxWidth().height((series.items.size.coerceAtMost(6) * 76).dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                items(series.items.withIndex().toList(), key = { it.value.item.id }) { (idx, entry) ->
                    val cover = posterUrlFor(entry.item.metadata, app.api, large = false)
                    val status = entry.item.properties.str("status")
                    val badge = entry.label.ifBlank { "#${idx + 1}" }
                    ArzaCard(
                        onClick = { onOpenTitle(entry.item.id) },
                        padding = PaddingValues(10.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            Text(
                                badge,
                                style = MaterialTheme.typography.labelMedium,
                                color = colors.indigo,
                                modifier = Modifier.width(52.dp),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            ArtworkBox(
                                imageUrl = cover,
                                title = entry.item.title,
                                cornerRadius = 6.dp,
                                modifier = Modifier.size(width = 36.dp, height = if (series.kind == "podcast") 36.dp else 52.dp),
                            )
                            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(
                                    entry.item.title,
                                    style = MaterialTheme.typography.titleSmall,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                if (status.isNotBlank()) {
                                    StatusPill(mediaStatusLabel(status, entry.item.type), mediaStatusColor(status))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AddCatalogSheet(kind: String, onAdded: (String) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val isArticle = kind == "article"

    var query by remember { mutableStateOf("") }
    var results by remember { mutableStateOf<List<CatalogResult>>(emptyList()) }
    var searching by remember { mutableStateOf(false) }
    var addingId by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf("") }

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        val plural = libraryKinds.firstOrNull { it.first == kind }?.second?.lowercase() ?: kind
        Text(
            if (isArticle) "Save an article" else "Add to $plural",
            style = MaterialTheme.typography.titleLarge,
        )
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                label = { Text(if (isArticle) "Article URL" else "Search $plural") },
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            if (isArticle) {
                Button(
                    enabled = query.trim().startsWith("http") && addingId == null,
                    onClick = {
                        addingId = "url"
                        error = ""
                        scope.launch {
                            runCatching { app.api.addTitle("article", query.trim()) }
                                .onSuccess { onAdded(it.entity.id) }
                                .onFailure { error = it.message ?: "Couldn't save article" }
                            addingId = null
                        }
                    },
                ) {
                    Text(if (addingId != null) "..." else "Save")
                }
            } else {
                IconButton(
                    enabled = query.trim().length >= 2 && !searching,
                    onClick = {
                        searching = true
                        error = ""
                        scope.launch {
                            runCatching { app.api.searchCatalog(kind, query.trim()) }
                                .onSuccess { results = it }
                                .onFailure { error = it.message ?: "Search failed" }
                            searching = false
                        }
                    },
                ) {
                    Icon(Icons.Default.Search, contentDescription = "Search", tint = colors.azurite)
                }
            }
        }
        if (searching) {
            Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.azurite, modifier = Modifier.size(28.dp))
            }
        }
        if (error.isNotBlank()) {
            Text(error, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
        }
        if (!isArticle && results.isNotEmpty()) {
            LazyColumn(
                modifier = Modifier.fillMaxWidth().height(360.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                items(results, key = { "${it.provider}:${it.id}" }) { r ->
                    ArzaCard(
                        onClick = {
                            if (addingId != null) return@ArzaCard
                            addingId = r.id
                            scope.launch {
                                runCatching { app.api.addTitle(kind, r.id) }
                                    .onSuccess { onAdded(it.entity.id) }
                                    .onFailure { error = it.message ?: "Couldn't add title" }
                                addingId = null
                            }
                        },
                        padding = PaddingValues(10.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            ArtworkBox(
                                imageUrl = r.image.takeIf { it.isNotBlank() },
                                title = r.title,
                                cornerRadius = 6.dp,
                                modifier = Modifier.size(width = 44.dp, height = 62.dp),
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(r.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                val sub = listOf(r.byline, r.year).filter { it.isNotBlank() }.joinToString(" · ")
                                if (sub.isNotBlank()) {
                                    Text(sub, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 1)
                                }
                            }
                            if (addingId == r.id) {
                                CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                            } else {
                                Icon(Icons.Default.Add, contentDescription = "Add", tint = colors.azurite)
                            }
                        }
                    }
                }
            }
        }
    }
}
