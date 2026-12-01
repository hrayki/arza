package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.MenuBook
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.EntityDetail
import app.arza.data.EntityLinks
import app.arza.data.EntitySummary
import app.arza.data.ItemSeriesContext
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TitleDetailScreen(
    entityId: String,
    onBack: () -> Unit,
    onOpenEntityId: (String) -> Unit,
    onOpenEntitySummary: (EntitySummary) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var entity by remember { mutableStateOf<EntityDetail?>(null) }
    var episodes by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var links by remember { mutableStateOf<EntityLinks?>(null) }
    var seriesContexts by remember { mutableStateOf<List<ItemSeriesContext>>(emptyList()) }
    var selectedSeason by remember { mutableIntStateOf(-1) }
    var notesText by remember { mutableStateOf("") }
    var notesDirty by remember { mutableStateOf(false) }
    var refreshing by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }
    var readingArticle by remember { mutableStateOf(false) }
    var articleBlocks by remember { mutableStateOf<List<MarkdownBlock>>(emptyList()) }
    var loadingArticle by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }

    fun reload() {
        scope.launch {
            runCatching { app.api.getEntity(entityId) }
                .onSuccess { e ->
                    entity = e
                    notesText = e.body.orEmpty()
                    notesDirty = false
                    if (e.type == "show" || e.type == "podcast") {
                        runCatching { app.api.listAll("episode", parentId = e.id) }
                            .onSuccess { eps ->
                                episodes =
                                    eps.sortedWith(
                                        compareBy({ it.properties.intVal("season") }, { it.properties.intVal("number") }, { it.title })
                                    )
                                if (selectedSeason == -1) {
                                    val seasons = episodes.map { it.properties.intVal("season") }.distinct().sorted()
                                    val firstUnwatched = episodes.firstOrNull { !it.properties.bool("done") }?.properties?.intVal("season")
                                    selectedSeason = firstUnwatched ?: seasons.firstOrNull() ?: 0
                                }
                            }
                    } else {
                        episodes = emptyList()
                    }
                    if (e.type in setOf("book", "movie", "show", "game", "podcast")) {
                        runCatching { app.api.entitySeries(e.id) }.onSuccess { seriesContexts = it }
                    } else {
                        seriesContexts = emptyList()
                    }
                }
            runCatching { app.api.entityLinks(entityId) }.onSuccess { links = it }
        }
    }

    LaunchedEffect(entityId) {
        seriesContexts = emptyList()
        selectedSeason = -1
        reload()
    }

    val e = entity
    if (readingArticle && e != null) {
        Column(modifier = Modifier.fillMaxSize()) {
            DetailTopBar(title = e.title, subtitle = "Article reader", onBack = { readingArticle = false })
            HorizontalDivider(color = colors.border)
            if (loadingArticle) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = colors.azurite) }
            } else {
                Column(
                    modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 22.dp, vertical = 18.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Text(e.title, style = MaterialTheme.typography.headlineMedium)
                    val authors = e.metadata.strList("authors").joinToString(", ")
                    if (authors.isNotBlank()) {
                        Text(authors, style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
                    }
                    HorizontalDivider(color = colors.border)
                    if (articleBlocks.isEmpty()) {
                        Text("No readable copy saved for this article.", color = colors.mutedText)
                    } else {
                        MarkdownDocument(blocks = articleBlocks, serifBody = true, onOpenArzaLink = onOpenEntityId)
                    }
                    Spacer(Modifier.height(48.dp))
                }
            }
        }
        return
    }

    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(
            title = e?.title ?: "Loading...",
            subtitle = e?.type?.replaceFirstChar { it.uppercase() }.orEmpty(),
            onBack = onBack,
            actions = {
                if (e != null && (e.type == "show" || e.type == "podcast")) {
                    IconButton(
                        enabled = !refreshing,
                        onClick = {
                            refreshing = true
                            message = ""
                            scope.launch {
                                runCatching { app.api.refreshMedia(e.id) }
                                    .onSuccess { res ->
                                        message = if (res.added > 0) "Added ${res.added} new episodes" else "Episodes up to date"
                                        reload()
                                    }
                                    .onFailure { message = it.message ?: "Refresh failed" }
                                refreshing = false
                            }
                        },
                    ) {
                        Icon(Icons.Default.Refresh, contentDescription = "Refresh episodes", tint = colors.azurite)
                    }
                }
                if (e != null) {
                    IconButton(onClick = { confirmDelete = true }) {
                        Icon(Icons.Default.Delete, contentDescription = "Delete", tint = colors.rubric)
                    }
                }
            },
        )
        HorizontalDivider(color = colors.border)

        if (e == null) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = colors.azurite) }
            return
        }

        val status = e.properties.str("status")
        val cover = posterUrlFor(e.metadata, app.api, large = true)
        val authors =
            when (e.type) {
                "game" -> e.metadata.strList("developers").joinToString(", ")
                else -> e.metadata.strList("authors").joinToString(", ")
            }
        val facts = buildList {
            if (authors.isNotBlank()) add(authors)
            val year = e.metadata.str("year").ifBlank { e.metadata.intVal("year").takeIf { it > 0 }?.toString().orEmpty() }
            if (year.isNotBlank()) add(year)
            val pages = if (e.type == "book") bookPagesFor(e.metadata) else 0
            if (pages > 0) add("$pages pages")
            val runtime = e.metadata.intVal("runtime")
            if (runtime > 0) add("$runtime min")
            e.metadata.str("network").takeIf { it.isNotBlank() }?.let { add(it) }
            e.metadata.str("air_status").takeIf { it.isNotBlank() }?.let { add(it) }
        }
        val genres = e.metadata.strList("genres")
        val overview = e.metadata.str("overview").ifBlank { e.metadata.str("description") }
        val seasons = remember(episodes) { episodes.map { it.properties.intVal("season") }.distinct().sorted() }
        val seasonEpisodes =
            remember(episodes, selectedSeason, e.type) {
                if (e.type == "podcast" || seasons.size <= 1) episodes
                else episodes.filter { it.properties.intVal("season") == selectedSeason }
            }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 96.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "hero") {
                Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.Top) {
                    ArtworkBox(
                        imageUrl = cover,
                        title = e.title,
                        cornerRadius = 10.dp,
                        modifier = Modifier.size(width = 96.dp, height = if (e.type == "podcast") 96.dp else 140.dp),
                    )
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(e.title, style = MaterialTheme.typography.headlineMedium.copy(fontSize = 25.sp, lineHeight = 30.sp))
                        if (facts.isNotEmpty()) {
                            Text(facts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                        }
                        if (genres.isNotEmpty()) {
                            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                genres.take(4).forEach { g -> StatusPill(g, colors.slate) }
                            }
                        }
                    }
                }
            }

            if (message.isNotBlank()) {
                item(key = "msg") { Text(message, style = MaterialTheme.typography.bodySmall, color = colors.earth) }
            }

            item(key = "status") {
                Column {
                    SectionLabel("Status")
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf("want", "in_progress", "done", "dropped").forEach { st ->
                            FilterChip(
                                selected = status == st,
                                onClick = {
                                    scope.launch {
                                        runCatching {
                                            app.api.updateEntity(e.id, properties = buildJsonObject { put("status", st) })
                                        }
                                            .onSuccess { entity = it }
                                    }
                                },
                                label = { Text(mediaStatusLabel(st, e.type)) },
                            )
                        }
                    }
                }
            }

            if (e.type == "article") {
                item(key = "article-btn") {
                    Button(
                        modifier = Modifier.fillMaxWidth(),
                        onClick = {
                            readingArticle = true
                            loadingArticle = true
                            scope.launch {
                                runCatching { app.api.articleCopy(e.id) }
                                    .onSuccess { html -> articleBlocks = MarkdownParser.htmlToBlocks(html) }
                                    .onFailure { articleBlocks = emptyList() }
                                loadingArticle = false
                            }
                        },
                    ) {
                        Icon(Icons.AutoMirrored.Filled.MenuBook, null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("Read article")
                    }
                }
            }

            if (e.type == "book") {
                item(key = "book-progress") {
                    val totalPages = bookPagesFor(e.metadata)
                    val curPage = e.properties.intVal("current_page")
                    fun setPage(next: Int) {
                        val clamped = next.coerceAtLeast(0).let { if (totalPages > 0) it.coerceAtMost(totalPages) else it }
                        scope.launch {
                            runCatching {
                                app.api.updateEntity(e.id, properties = buildJsonObject { put("current_page", clamped) })
                            }
                                .onSuccess { entity = it }
                        }
                    }
                    ArzaCard {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text("Reading progress", style = MaterialTheme.typography.titleSmall)
                            Text(
                                if (totalPages > 0) "Page $curPage of $totalPages" else "Page $curPage",
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.indigo,
                            )
                        }
                        if (totalPages > 0) {
                            Spacer(Modifier.height(8.dp))
                            LinearProgressIndicator(
                                progress = { (curPage.toFloat() / totalPages.toFloat()).coerceIn(0f, 1f) },
                                modifier = Modifier.fillMaxWidth().height(6.dp).clip(RoundedCornerShape(3.dp)),
                                color = colors.indigo,
                                trackColor = colors.surfaceRaised,
                            )
                        }
                        Spacer(Modifier.height(10.dp))
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf("-10" to -10, "-1" to -1, "+1" to 1, "+10" to 10).forEach { (lbl, delta) ->
                                OutlinedButton(
                                    onClick = { setPage(curPage + delta) },
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp),
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Text(lbl)
                                }
                            }
                        }
                    }
                }
            }

            if (seriesContexts.isNotEmpty()) {
                items(seriesContexts, key = { "series:${it.series.id}" }) { ctx ->
                    ArzaCard {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(Icons.Default.Layers, contentDescription = null, tint = colors.indigo, modifier = Modifier.size(18.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    ctx.series.title,
                                    style = MaterialTheme.typography.titleSmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                val posLabel =
                                    listOf(ctx.label.ifBlank { "#${ctx.index}" }, "${ctx.done}/${ctx.total} finished").joinToString(" · ")
                                Text(posLabel, style = MaterialTheme.typography.labelSmall, color = colors.mutedText)
                            }
                        }
                        if (ctx.prev != null || ctx.next != null) {
                            Spacer(Modifier.height(10.dp))
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                if (ctx.prev != null) {
                                    OutlinedButton(
                                        onClick = { onOpenEntityId(ctx.prev.item.id) },
                                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Icon(Icons.AutoMirrored.Filled.ArrowBack, null, modifier = Modifier.size(15.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text(
                                            ctx.prev.label.ifBlank { ctx.prev.item.title },
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                                if (ctx.next != null) {
                                    OutlinedButton(
                                        onClick = { onOpenEntityId(ctx.next.item.id) },
                                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Text(
                                            ctx.next.label.ifBlank { ctx.next.item.title },
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Spacer(Modifier.width(4.dp))
                                        Icon(Icons.AutoMirrored.Filled.ArrowForward, null, modifier = Modifier.size(15.dp))
                                    }
                                }
                            }
                        }
                        if (ctx.items.size > 1) {
                            Spacer(Modifier.height(10.dp))
                            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                ctx.items.forEachIndexed { idx, entry ->
                                    val isCurrent = entry.item.id == e.id
                                    Row(
                                        modifier =
                                            Modifier.fillMaxWidth()
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(if (isCurrent) colors.surfaceRaised else Color.Transparent)
                                                .clickable(enabled = !isCurrent) { onOpenEntityId(entry.item.id) }
                                                .padding(horizontal = 8.dp, vertical = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        Text(
                                            entry.label.ifBlank { "#${idx + 1}" },
                                            style = MaterialTheme.typography.labelSmall,
                                            color = if (isCurrent) colors.indigo else colors.subtleText,
                                            modifier = Modifier.width(44.dp),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Text(
                                            entry.item.title,
                                            style = MaterialTheme.typography.bodySmall,
                                            color = if (isCurrent) MaterialTheme.colorScheme.onBackground else colors.mutedText,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }

            if (overview.isNotBlank()) {
                item(key = "overview") {
                    Column {
                        SectionLabel("Overview")
                        Text(overview, style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
                    }
                }
            }

            if ((e.type == "show" || e.type == "podcast") && episodes.isNotEmpty()) {
                item(key = "episodes-hdr") {
                    val doneCount = episodes.count { it.properties.bool("done") }
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        SectionLabel("Episodes · $doneCount / ${episodes.size}")
                        if (e.type == "show" && seasons.size > 1) {
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                items(seasons, key = { it }) { s ->
                                    FilterChip(
                                        selected = selectedSeason == s,
                                        onClick = { selectedSeason = s },
                                        label = { Text(if (s == 0) "Specials" else "Season $s") },
                                    )
                                }
                            }
                        }
                    }
                }
                items(seasonEpisodes, key = { it.id }) { ep ->
                    val done = ep.properties.bool("done")
                    val epNum = ep.properties.intVal("number")
                    val aired = ep.metadata.str("aired")
                    ArzaCard(
                        onClick = {
                            scope.launch {
                                runCatching { app.api.toggleEpisode(ep.id, !done) }
                                reload()
                            }
                        },
                        padding = PaddingValues(horizontal = 12.dp, vertical = 10.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            Box(
                                modifier =
                                    Modifier.size(22.dp)
                                        .clip(CircleShape)
                                        .background(if (done) colors.earth else Color.Transparent)
                                        .border(1.5.dp, if (done) colors.earth else colors.mutedText, CircleShape),
                                contentAlignment = Alignment.Center,
                            ) {
                                if (done) Icon(Icons.Default.Check, null, tint = Color.White, modifier = Modifier.size(13.dp))
                            }
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    if (epNum > 0) "$epNum. ${ep.title}" else ep.title,
                                    style =
                                        MaterialTheme.typography.bodyMedium.copy(
                                            textDecoration = if (done) TextDecoration.LineThrough else TextDecoration.None
                                        ),
                                    color = if (done) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                if (aired.isNotBlank()) {
                                    Text(formatShortDate(aired), style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
                                }
                            }
                        }
                    }
                }
            }

            item(key = "notes") {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    SectionLabel("Notes")
                    OutlinedTextField(
                        value = notesText,
                        onValueChange = {
                            notesText = it
                            notesDirty = true
                        },
                        placeholder = { Text("Write thoughts, quotes, or review notes...") },
                        minLines = 3,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    if (notesDirty) {
                        Button(
                            onClick = {
                                scope.launch {
                                    runCatching { app.api.updateEntity(e.id, body = notesText) }
                                        .onSuccess {
                                            entity = it
                                            notesDirty = false
                                        }
                                }
                            }
                        ) {
                            Text("Save notes")
                        }
                    }
                }
            }

            item(key = "links") { EntityLinksCard(links = links, onOpenEntity = onOpenEntitySummary) }
        }
    }

    if (confirmDelete && e != null) {
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("Delete ${e.title}?", style = MaterialTheme.typography.titleLarge) },
            text = { Text("This moves it to Trash.") },
            confirmButton = {
                Button(
                    onClick = {
                        confirmDelete = false
                        scope.launch { runCatching { app.api.deleteEntity(e.id) }.onSuccess { onBack() } }
                    }
                ) {
                    Text("Delete")
                }
            },
            dismissButton = { TextButton(onClick = { confirmDelete = false }) { Text("Cancel") } },
        )
    }
}
