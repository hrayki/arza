package app.arza.ui

import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.MenuBook
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.ArticleEntity
import app.arza.data.BookEntity
import app.arza.data.Edit
import app.arza.data.Entity
import app.arza.data.EntityLinks
import app.arza.data.EpisodeEntity
import app.arza.data.GameEntity
import app.arza.data.ItemSeriesContext
import app.arza.data.MovieEntity
import app.arza.data.PodcastEntity
import app.arza.data.ShowEntity
import app.arza.data.SyncState
import app.arza.data.TitleEntity
import app.arza.data.TitleStatus
import app.arza.data.UnknownTitleEntity
import app.arza.data.bookChange
import app.arza.data.titleChange
import app.arza.data.userMessage
import app.arza.data.with
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject

private val en = Locale.ENGLISH

fun plainText(text: String): String {
    val m = setOf(RegexOption.MULTILINE)
    return text
        .replace(Regex("""^\s*\[[^\]]+\]:\s*\S+.*$""", m), "")
        .replace(Regex("""\[([^\]]+)\]\([^)]*\)"""), "$1")
        .replace(Regex("""\(?\[([^\]]+)\]\[[^\]]*\]\)?"""), "$1")
        .replace(Regex("""(\*\*|__)(.+?)\1"""), "$2")
        .replace(Regex("""(^|[\s(])[*_]([^*_\n]+)[*_](?=[\s).,;:!?]|$)""", m), "$1$2")
        .replace(Regex("""^-{3,}\s*$""", m), "")
        .replace(Regex("""\n{3,}"""), "\n\n")
        .trim()
}

private fun airsIn(day: LocalDate, today: LocalDate): String {
    val days = ChronoUnit.DAYS.between(today, day)
    val months = ChronoUnit.MONTHS.between(today, day)
    return when {
        days <= 1 -> "Airs in 1 day"
        days < 45 -> "Airs in $days days"
        months < 12 -> "Airs in ${maxOf(months, 1)} ${if (months <= 1) "month" else "months"}"
        else -> ChronoUnit.YEARS.between(today, day).let { y -> "Airs in about ${maxOf(y, 1)} ${if (y <= 1) "year" else "years"}" }
    }
}

private fun mediumDate(iso: String): String = runCatching {
    LocalDate.parse(iso.take(10)).format(DateTimeFormatter.ofPattern("MMM d, yyyy", en))
}
    .getOrDefault(iso)

suspend fun markTitleDone(app: ArzaApp, title: TitleEntity): Boolean {
    val status = title.properties.status
    return status == TitleStatus.Done || status == TitleStatus.Dropped || setMediaStatus(app, title.id, TitleStatus.Done)
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TitleDetailScreen(
    entityId: String,
    onBack: () -> Unit,
    onOpenEntityId: (String) -> Unit,
    onOpenEntity: (Entity) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val uri = LocalUriHandler.current
    val sync = remember(entityId) { app.sync(entityId) }
    val state by sync.state.collectAsState()
    val entity by sync.entity.collectAsState()

    var episodes by remember(entityId) { mutableStateOf<List<EpisodeEntity>?>(null) }
    var episodesError by remember(entityId) { mutableStateOf<String?>(null) }
    var links by remember(entityId) { mutableStateOf<EntityLinks?>(null) }
    var series by remember(entityId) { mutableStateOf<List<ItemSeriesContext>>(emptyList()) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var gone by remember { mutableStateOf(false) }
    var reloads by remember { mutableIntStateOf(0) }
    var episodeReloads by remember { mutableIntStateOf(0) }
    var refreshing by remember { mutableStateOf(false) }
    var reading by rememberSaveable(entityId) { mutableStateOf(false) }
    var menu by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }

    BackHandler(enabled = reading) { reading = false }

    LaunchedEffect(entityId, reloads) {
        runCatching { app.api.getItem(entityId) }
            .onSuccess { e ->
                sync.open(e)
                loadError = null
                if (e is TitleEntity && e !is ArticleEntity) runCatching { app.api.listSeriesOf(e.id) }.onSuccess { series = it }
            }
            .onFailure { if (it is ApiException && it.code == 404) gone = true else loadError = it.userMessage() }
        runCatching { app.api.getEntityLinks(entityId) }.onSuccess { links = it }
    }

    val hasEpisodes = entity is ShowEntity || entity is PodcastEntity
    LaunchedEffect(entityId, hasEpisodes, episodeReloads, reloads) {
        if (!hasEpisodes) return@LaunchedEffect
        runCatching { app.api.listAll<EpisodeEntity>(parentId = entityId) }
            .onSuccess { eps ->
                episodes = eps.sortedWith(compareBy({ it.properties.season }, { it.properties.number }, { it.metadata.aired }))
                episodesError = null
            }
            .onFailure { if (episodes == null) episodesError = it.userMessage() else app.notify(it.userMessage()) }
    }

    LaunchedEffect(state) {
        when (state) {
            SyncState.Pending -> {
                delay(600)
                app.scope.launch { sync.flush() }
            }
            is SyncState.Failed -> {
                delay(5000)
                app.scope.launch { sync.flush() }
            }
            else -> {}
        }
    }

    DisposableEffect(entityId) {
        onDispose {
            if (sync.unsaved && sync.state.value !is SyncState.Conflict) {
                app.scope.launch { if (!sync.flush()) app.notify("Your last change couldn't be saved. Open the title again to save it.") }
            }
        }
    }

    fun set(props: JsonObject) {
        sync.edit(Edit(properties = props))
        app.scope.launch { sync.flush() }
    }

    fun episodesDone(ids: List<String>, done: Boolean, toast: String?) {
        if (ids.isEmpty()) return
        busy = true
        scope.launch {
            if (markEpisodes(app, ids, done, entityId) && toast != null) app.notify(toast)
            busy = false
            episodeReloads++
        }
    }

    val e = entity as? TitleEntity
    if (reading && e is ArticleEntity) {
        ArticleReader(e, onBack = { reading = false }, onOpenEntityId = onOpenEntityId)
        return
    }

    Column(modifier = Modifier.fillMaxSize().imePadding()) {
        DetailTopBar(
            title = e?.title.orEmpty(),
            subtitle = e?.kind?.let(::kindLabel).orEmpty(),
            onBack = onBack,
            actions = {
                if (e != null && hasEpisodes) {
                    IconButton(
                        enabled = !refreshing,
                        onClick = {
                            refreshing = true
                            scope.launch {
                                runCatching { app.api.refreshTitle(e.id) }
                                    .onSuccess { r ->
                                        app.notify(
                                            if (r.added > 0) "Added ${r.added} new ${if (r.added == 1) "episode" else "episodes"}"
                                            else "Up to date"
                                        )
                                        reloads++
                                    }
                                    .onFailure { app.notify(it.userMessage()) }
                                refreshing = false
                            }
                        },
                    ) {
                        if (refreshing)
                            CircularProgressIndicator(strokeWidth = 2.dp, modifier = Modifier.size(18.dp), color = colors.mutedText)
                        else Icon(Icons.Default.Refresh, contentDescription = "Refresh episodes")
                    }
                }
                if (e != null) {
                    Box {
                        IconButton(onClick = { menu = true }) { Icon(Icons.Default.MoreVert, contentDescription = "More") }
                        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                            DropdownMenuItem(
                                text = { Text("Delete", color = colors.rubric) },
                                leadingIcon = { Icon(Icons.Default.Delete, null, tint = colors.rubric) },
                                onClick = {
                                    menu = false
                                    scope.launch {
                                        if (deleteWithUndo(app, e.id, e.title)) {
                                            sync.useTheirs(e)
                                            onBack()
                                        }
                                    }
                                },
                            )
                        }
                    }
                }
            },
        )
        HorizontalDivider(color = colors.border)

        when {
            gone || (entity != null && e == null) -> {
                Text(
                    "This title doesn’t exist (or was deleted).",
                    style = MaterialTheme.typography.bodyMedium,
                    color = colors.mutedText,
                    modifier = Modifier.padding(24.dp),
                )
                return@Column
            }
            e == null && loadError != null -> {
                ErrorState(loadError!!, onRetry = { reloads++ })
                return@Column
            }
            e == null -> {
                LoadingState()
                return@Column
            }
        }
        val t = e.with(sync.pending?.properties)
        val status = t.properties.status
        val kind = t.kind
        val facts = factsOf(t).filterNotNull().filter { it.isNotBlank() }
        val genres = t.metadata.genres
        val overview = remember(t.metadata) { plainText(t.metadata.overview.orEmpty()) }
        val pages = (t as? BookEntity)?.metadata?.pages ?: 0
        val page = (t as? BookEntity)?.properties?.currentPage ?: 0
        val readingBook = t is BookEntity && status != TitleStatus.Done && (status == TitleStatus.InProgress || page > 0)
        val verb = doneVerb(kind).lowercase()

        fun setPage(n: Int) {
            set(
                bookChange {
                    currentPage = n
                    if (n > 0 && (status == null || status == TitleStatus.Want || status == TitleStatus.Dropped))
                        this.status = TitleStatus.InProgress
                }
            )
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 96.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            if (loadError != null) item(key = "stale") { InlineNotice(loadError!!) { reloads++ } }
            if (state is SyncState.Failed) {
                item(key = "unsaved") { InlineNotice("Your last change isn't saved yet.") { app.scope.launch { sync.flush() } } }
            }
            (state as? SyncState.Conflict)?.let { c ->
                item(key = "conflict") {
                    ConflictBanner(
                        "This title was changed somewhere else while you were editing.",
                        onUseTheirs = { sync.useTheirs(c.theirs) },
                        onKeepMine = { app.scope.launch { sync.keepMine(c.theirs) } },
                    )
                }
            }
            item(key = "hero") {
                Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.Top) {
                    ArtworkBox(
                        imageUrl = app.api.coverUrl(t.metadata, large = true),
                        title = t.title,
                        cornerRadius = 3.dp,
                        modifier = Modifier.width(if (t is ArticleEntity) 132.dp else 96.dp).aspectRatio(posterRatio(kind)),
                    )
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(t.title, style = MaterialTheme.typography.titleLarge.copy(fontStyle = FontStyle.Italic))
                        if (facts.isNotEmpty())
                            Text(facts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                        if (genres.isNotEmpty()) {
                            FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                genres.forEach { g -> Tag(g) }
                            }
                        }
                    }
                }
            }

            item(key = "actions") {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    StatusPicker(status, kind?.let { kindInfo(it).statuses } ?: mixedStatuses) { set(titleChange { this.status = it }) }
                    if (t is ArticleEntity) {
                        Button(onClick = { reading = true }, modifier = Modifier.fillMaxWidth()) {
                            Icon(Icons.AutoMirrored.Filled.MenuBook, null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(8.dp))
                            Text("Read it")
                        }
                    }
                    if (!hasEpisodes && status != TitleStatus.Done) {
                        val mark = {
                            busy = true
                            scope.launch {
                                if (sync.flush() && markTitleDone(app, sync.entity.value as? TitleEntity ?: t)) app.notify("Marked $verb")
                                busy = false
                            }
                        }
                        if (t is ArticleEntity) {
                            OutlinedButton(enabled = !busy, onClick = { mark() }, modifier = Modifier.fillMaxWidth()) {
                                Icon(Icons.Default.Check, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("Mark $verb")
                            }
                        } else {
                            Button(enabled = !busy, onClick = { mark() }, modifier = Modifier.fillMaxWidth()) {
                                Icon(Icons.Default.Check, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("Mark $verb")
                            }
                        }
                    }
                    val external = externalLinks(t)
                    if (external.isNotEmpty()) {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            external.forEach { (label, href) ->
                                OutlinedButton(
                                    onClick = { runCatching { uri.openUri(href) } },
                                    contentPadding = PaddingValues(horizontal = 12.dp),
                                ) {
                                    Text(label, style = MaterialTheme.typography.labelLarge)
                                    Spacer(Modifier.width(4.dp))
                                    Icon(Icons.AutoMirrored.Filled.OpenInNew, null, modifier = Modifier.size(14.dp))
                                }
                            }
                        }
                    }
                }
            }

            if (t is BookEntity && (readingBook || status != TitleStatus.Done)) {
                item(key = "page") { PageProgress(page = page, pages = pages, started = readingBook, onChange = ::setPage) }
            }
            if (t is GameEntity && t.metadata.publishers.size + t.metadata.platforms.size > 0) {
                item(key = "game") {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (t.metadata.publishers.isNotEmpty()) Fact("Publisher", t.metadata.publishers.joinToString(", "))
                        if (t.metadata.platforms.isNotEmpty()) Fact("Platforms", t.metadata.platforms.joinToString(", "))
                    }
                }
            }
            if (overview.isNotBlank()) item(key = "overview") { Clamp(overview) }

            items(series, key = { "series:${it.series.id}" }) { ctx -> SeriesBlock(ctx, t.id, onOpenEntityId) }

            if (t is ShowEntity) {
                item(key = "episodes") {
                    ShowEpisodes(
                        episodes,
                        episodesError,
                        { episodeReloads++ },
                        busy,
                        onMark = { ids, done, toast -> episodesDone(ids, done, toast) },
                    )
                }
            }
            if (t is PodcastEntity) {
                item(key = "episodes") {
                    PodcastEpisodes(
                        episodes,
                        episodesError,
                        { episodeReloads++ },
                        busy,
                        onMark = { ids, done -> episodesDone(ids, done, null) },
                    )
                }
            }

            item(key = "links") { EntityLinksCard(links = links, onOpenEntity = onOpenEntity) }
        }
    }
}

private fun factsOf(t: TitleEntity): List<String?> {
    val m = t.metadata
    val year = m.year?.toString()
    val authors = m.authors.joinToString(", ")
    fun minutes(n: Int?) = n?.let { "$it min" }
    return when (t) {
        is MovieEntity -> listOf(year, minutes(t.metadata.runtime))
        is ShowEntity -> listOf(year, minutes(t.metadata.runtime), t.metadata.network, t.metadata.airStatus)
        is BookEntity -> listOf(authors, year, t.metadata.pages?.let { "$it pages" })
        is GameEntity -> listOf(t.metadata.developers.joinToString(", "), year)
        is PodcastEntity ->
            listOf(
                authors,
                year,
                t.metadata.episodeCount?.let { "$it episodes" },
                t.metadata.latestEpisode?.let { "latest ${mediumDate(it)}" },
            )
        is ArticleEntity -> listOf(authors, year, t.metadata.site, t.metadata.readingMinutes?.let { "$it min read" })
        is UnknownTitleEntity -> listOf(authors, year)
    }
}

private fun externalLinks(t: TitleEntity): List<Pair<String, String>> =
    when (t) {
        is ArticleEntity -> listOf("Open article" to t.metadata.url)
        is MovieEntity -> listOf("On Wikipedia" to t.metadata.wikipedia)
        is GameEntity ->
            listOf(
                "On Wikipedia" to t.metadata.wikipedia,
                "On Steam" to t.metadata.steamAppId?.let { "https://store.steampowered.com/app/$it" },
            )
        is PodcastEntity -> listOf("Website" to t.metadata.website)
        is ShowEntity,
        is BookEntity,
        is UnknownTitleEntity -> emptyList()
    }.mapNotNull { (label, href) -> href?.let { label to it } }

@Composable
private fun Tag(text: String) {
    val colors = LocalArzaColors.current
    Text(
        text,
        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
        color = colors.mutedText,
        modifier =
            Modifier.clip(RoundedCornerShape(999.dp))
                .border(1.dp, colors.border, RoundedCornerShape(999.dp))
                .padding(horizontal = 8.dp, vertical = 2.dp),
    )
}

@Composable
private fun Fact(label: String, value: String) {
    val colors = LocalArzaColors.current
    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(label, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, modifier = Modifier.width(88.dp))
        Text(value, style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f))
    }
}

@Composable
private fun Clamp(text: String) {
    val colors = LocalArzaColors.current
    var open by rememberSaveable { mutableStateOf(false) }
    var long by remember { mutableStateOf(false) }
    Column {
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            color = colors.mutedText,
            maxLines = if (open) Int.MAX_VALUE else 6,
            overflow = TextOverflow.Ellipsis,
            onTextLayout = { if (!open) long = it.hasVisualOverflow },
        )
        if (long || open) {
            TextButton(onClick = { open = !open }, contentPadding = PaddingValues(horizontal = 0.dp)) {
                Text(if (open) "Less" else "More", style = MaterialTheme.typography.labelLarge)
            }
        }
    }
}

@Composable
fun StatusPicker(status: TitleStatus?, options: List<MediaStatus>, modifier: Modifier = Modifier, onChange: (TitleStatus) -> Unit) {
    val colors = LocalArzaColors.current
    var open by remember { mutableStateOf(false) }
    Box(modifier) {
        Row(
            modifier =
                Modifier.fillMaxWidth()
                    .heightIn(min = 44.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .border(1.dp, colors.border, RoundedCornerShape(6.dp))
                    .clickable(onClickLabel = "Change status") { open = true }
                    .padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            StatusDot(status)
            Text(
                options.firstOrNull { it.id == status }?.label ?: mediaStatusLabel(status),
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f),
            )
            Icon(Icons.Default.ExpandMore, null, tint = colors.mutedText, modifier = Modifier.size(18.dp))
        }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            options
                .filter { !it.auto || it.id == status }
                .forEach { s ->
                    if (s.id == TitleStatus.Dropped) HorizontalDivider(color = colors.border)
                    DropdownMenuItem(
                        text = { Text(s.label) },
                        leadingIcon = { StatusDot(s.id) },
                        trailingIcon = { if (s.id == status) Icon(Icons.Default.Check, null, modifier = Modifier.size(16.dp)) },
                        onClick = {
                            open = false
                            if (s.id != status) onChange(s.id)
                        },
                    )
                }
        }
    }
}

@Composable
private fun PageProgress(page: Int, pages: Int, started: Boolean, onChange: (Int) -> Unit) {
    val colors = LocalArzaColors.current
    val focus = LocalFocusManager.current
    var draft by rememberSaveable(page) { mutableStateOf(if (page > 0) page.toString() else "") }
    fun commit() {
        val n = (draft.toIntOrNull() ?: 0).coerceAtLeast(0)
        if (started && n != page) onChange(n)
        if (!started && n > 0) onChange(n)
    }
    Column(
        modifier =
            Modifier.fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surfaceCard)
                .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("Page", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
            OutlinedTextField(
                value = draft,
                onValueChange = { v -> draft = v.filter { it.isDigit() }.take(6) },
                placeholder = { Text(if (started) "0" else "Not started") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { focus.clearFocus() }),
                modifier = Modifier.width(if (started) 110.dp else 150.dp).onFocusChanged { if (!it.isFocused) commit() },
            )
            if (pages > 0) Text("of $pages", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
            Spacer(Modifier.weight(1f))
            if (started && pages > 0) Text("${minOf(100, page * 100 / pages)}%", style = MaterialTheme.typography.titleSmall)
        }
        if (started && pages > 0) ShelfProgressBar(page, pages)
    }
}

@Composable
fun ShelfProgressBar(done: Int, total: Int, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    val f = if (total > 0) (done.toFloat() / total).coerceIn(0f, 1f) else 0f
    Box(modifier.fillMaxWidth().height(4.dp).clip(RoundedCornerShape(2.dp)).background(colors.surfaceRaised)) {
        Box(
            Modifier.fillMaxWidth(f)
                .height(4.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(if (f >= 1f) colors.indigo else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.7f))
        )
    }
}

@Composable
private fun SeriesBlock(ctx: ItemSeriesContext, currentId: String, onOpenEntityId: (String) -> Unit) {
    val colors = LocalArzaColors.current
    Column(
        modifier =
            Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).border(1.dp, colors.border, RoundedCornerShape(12.dp)).padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier =
                Modifier.fillMaxWidth().heightIn(min = 40.dp).clip(RoundedCornerShape(6.dp)).clickable { onOpenEntityId(ctx.series.id) },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(Icons.Default.Layers, null, tint = colors.mutedText, modifier = Modifier.size(16.dp))
            Text(
                "Part of ${ctx.series.title}",
                style = MaterialTheme.typography.titleSmall,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
            Text(
                "${ctx.done}/${ctx.total}",
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                color = colors.mutedText,
            )
            Spacer(Modifier.weight(1f))
            Icon(Icons.Default.ChevronRight, null, tint = colors.mutedText, modifier = Modifier.size(16.dp))
        }
        if (ctx.prev != null || ctx.next != null) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                ctx.prev?.let { prev ->
                    OutlinedButton(
                        onClick = { onOpenEntityId(prev.item.id) },
                        contentPadding = PaddingValues(horizontal = 10.dp),
                        modifier = Modifier.weight(1f),
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, null, modifier = Modifier.size(14.dp))
                        Spacer(Modifier.width(4.dp))
                        Text(
                            prev.label ?: prev.item.title,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.labelLarge,
                        )
                    }
                }
                ctx.next?.let { next ->
                    OutlinedButton(
                        onClick = { onOpenEntityId(next.item.id) },
                        contentPadding = PaddingValues(horizontal = 10.dp),
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            next.label ?: next.item.title,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.labelLarge,
                        )
                        Spacer(Modifier.width(4.dp))
                        Icon(Icons.AutoMirrored.Filled.ArrowForward, null, modifier = Modifier.size(14.dp))
                    }
                }
            }
        }
        ctx.items.forEachIndexed { idx, entry ->
            val current = entry.item.id == currentId
            Row(
                modifier =
                    Modifier.fillMaxWidth()
                        .heightIn(min = 40.dp)
                        .clip(RoundedCornerShape(6.dp))
                        .clickable(enabled = !current) { onOpenEntityId(entry.item.id) }
                        .padding(horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    entry.label ?: "#${idx + 1}",
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.width(48.dp),
                )
                Text(
                    entry.item.title,
                    style = MaterialTheme.typography.bodyMedium.copy(fontWeight = if (current) FontWeight.SemiBold else FontWeight.Normal),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
private fun ShowEpisodes(
    episodes: List<EpisodeEntity>?,
    error: String?,
    onRetry: () -> Unit,
    busy: Boolean,
    onMark: (ids: List<String>, done: Boolean, toast: String?) -> Unit,
) {
    val colors = LocalArzaColors.current
    val on = LocalDate.now().toString()
    if (episodes == null) {
        if (error != null) ErrorState(error, onRetry = onRetry) else LoadingState()
        return
    }
    val regular = episodes.filter { seasonOf(it) > 0 && aired(it, on) }
    val watched = regular.count { it.properties.done }
    val seasons = remember(episodes) { episodes.groupBy(::seasonOf).toList() }
    val openSeasons = remember { mutableStateMapOf<Int, Boolean>() }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("Episodes", style = MaterialTheme.typography.titleSmall)
            Text(
                "$watched/${regular.size} watched",
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                color = colors.mutedText,
            )
            ShelfProgressBar(watched, regular.size, Modifier.width(96.dp))
        }
        if (episodes.isEmpty()) {
            Text("No episodes known yet.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
            return@Column
        }
        seasons.forEach { (season, eps) ->
            val airedEps = eps.filter { aired(it, on) }
            val seen = airedEps.count { it.properties.done }
            val complete = airedEps.isNotEmpty() && seen == airedEps.size
            val open = openSeasons[season] ?: (season > 0 && !complete)
            val unwatched = airedEps.filter { !it.properties.done }
            Column(
                modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).border(1.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier =
                        Modifier.fillMaxWidth()
                            .heightIn(min = 48.dp)
                            .clickable { openSeasons[season] = !open }
                            .padding(start = 12.dp, end = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(
                        if (open) Icons.Default.ExpandMore else Icons.Default.ChevronRight,
                        null,
                        tint = colors.mutedText,
                        modifier = Modifier.size(18.dp),
                    )
                    Text(if (season == 0) "Specials" else "Season $season", style = MaterialTheme.typography.titleSmall)
                    Text(
                        "$seen/${airedEps.size}",
                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                        color = colors.mutedText,
                    )
                    if (complete)
                        Icon(Icons.Default.Check, contentDescription = "Watched", tint = colors.indigo, modifier = Modifier.size(14.dp))
                    Spacer(Modifier.weight(1f))
                    if (unwatched.isNotEmpty()) {
                        TextButton(
                            enabled = !busy,
                            onClick = {
                                onMark(
                                    unwatched.map { it.id },
                                    true,
                                    "Marked ${unwatched.size} ${if (unwatched.size == 1) "episode" else "episodes"} watched",
                                )
                            },
                        ) {
                            Text("Mark season watched", style = MaterialTheme.typography.labelMedium)
                        }
                    }
                }
                if (open) {
                    eps.forEach { ep ->
                        HorizontalDivider(color = colors.border)
                        EpisodeRow(ep, aired(ep, on), podcast = false, busy = busy, onMark = { done -> onMark(listOf(ep.id), done, null) })
                    }
                }
            }
        }
    }
}

@Composable
private fun PodcastEpisodes(
    episodes: List<EpisodeEntity>?,
    error: String?,
    onRetry: () -> Unit,
    busy: Boolean,
    onMark: (ids: List<String>, done: Boolean) -> Unit,
) {
    val colors = LocalArzaColors.current
    val on = LocalDate.now().toString()
    var count by rememberSaveable { mutableIntStateOf(20) }
    if (episodes == null) {
        if (error != null) ErrorState(error, onRetry = onRetry) else LoadingState()
        return
    }
    val newest = remember(episodes) { episodes.asReversed() }
    val heard = episodes.count { it.properties.done }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("Episodes", style = MaterialTheme.typography.titleSmall)
            if (episodes.isNotEmpty())
                Text(
                    "$heard/${episodes.size} listened",
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                )
        }
        if (episodes.isEmpty()) {
            Text("No episodes known yet.", style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
            return@Column
        }
        Column(modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).border(1.dp, colors.border, RoundedCornerShape(12.dp))) {
            newest.take(count).forEachIndexed { i, ep ->
                if (i > 0) HorizontalDivider(color = colors.border)
                EpisodeRow(ep, aired(ep, on), podcast = true, busy = busy, onMark = { done -> onMark(listOf(ep.id), done) })
            }
        }
        if (newest.size > count) {
            TextButton(onClick = { count += 50 }) { Text("Show older", style = MaterialTheme.typography.labelLarge) }
        }
    }
}

@Composable
private fun EpisodeRow(ep: EpisodeEntity, aired: Boolean, podcast: Boolean, busy: Boolean, onMark: (Boolean) -> Unit) {
    val colors = LocalArzaColors.current
    val app = LocalContext.current.arza
    val watched = ep.properties.done
    val airedOn = ep.metadata.aired
    var menu by remember { mutableStateOf(false) }
    var expanded by remember { mutableStateOf(false) }
    var overview by remember(ep.id) { mutableStateOf("") }
    LaunchedEffect(ep.id, expanded) {
        if (expanded) runCatching { app.api.getItem(ep.id) }.onSuccess { overview = it.body.orEmpty().trim() }
    }
    val dim = if (aired || podcast) MaterialTheme.colorScheme.onBackground else colors.mutedText
    Column {
        Row(modifier = Modifier.fillMaxWidth().padding(end = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Box {
                Box(
                    modifier =
                        Modifier.size(44.dp).clip(CircleShape).clickable(
                            enabled = !busy,
                            onClickLabel =
                                when {
                                    watched -> if (podcast) "Listened" else "Watched"
                                    podcast -> "Mark listened"
                                    aired -> "Mark watched today"
                                    else -> "Not aired yet"
                                },
                        ) {
                            if (watched) menu = true else onMark(true)
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier.size(24.dp)
                            .clip(CircleShape)
                            .background(
                                if (watched) MaterialTheme.colorScheme.onBackground else androidx.compose.ui.graphics.Color.Transparent
                            )
                            .border(1.dp, if (watched) MaterialTheme.colorScheme.onBackground else colors.border, CircleShape),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (watched)
                            Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.background, modifier = Modifier.size(14.dp))
                    }
                }
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    DropdownMenuItem(
                        text = { Text(if (podcast) "Mark not listened" else "Remove last viewing") },
                        onClick = {
                            menu = false
                            onMark(false)
                        },
                    )
                }
            }
            Row(
                modifier = Modifier.weight(1f).heightIn(min = 44.dp).clickable { expanded = !expanded },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (!podcast) {
                    Text(
                        ep.properties.number?.takeIf { it > 0 }?.toString().orEmpty(),
                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                        color = colors.mutedText,
                        modifier = Modifier.width(24.dp),
                    )
                }
                Text(
                    ep.title,
                    style = MaterialTheme.typography.bodyMedium,
                    color = dim,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    buildString {
                        append(
                            when {
                                airedOn == null -> "TBA"
                                aired -> mediumDate(airedOn)
                                else -> runCatching { airsIn(LocalDate.parse(airedOn.take(10)), LocalDate.now()) }.getOrDefault(airedOn)
                            }
                        )
                        if (podcast) ep.metadata.runtime?.let { append(" · $it min") }
                    },
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
                    color = colors.mutedText,
                )
            }
        }
        if (expanded && overview.isNotBlank()) {
            Text(
                overview,
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
                modifier =
                    Modifier.fillMaxWidth()
                        .background(colors.surfaceRaised)
                        .padding(start = 44.dp, end = 12.dp, top = 8.dp, bottom = 10.dp),
            )
        }
    }
}

@Composable
private fun ArticleReader(e: ArticleEntity, onBack: () -> Unit, onOpenEntityId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val uri = LocalUriHandler.current
    var blocks by remember(e.id) { mutableStateOf<List<MarkdownBlock>?>(null) }
    var missing by remember(e.id) { mutableStateOf<String?>(null) }
    var tries by remember { mutableIntStateOf(0) }
    LaunchedEffect(e.id, tries) {
        missing = null
        runCatching { app.api.getArticleCopy(e.id) }
            .onSuccess { blocks = MarkdownParser.htmlToBlocks(it.html) }
            .onFailure { missing = if (it is ApiException && it.code == 404) "" else it.userMessage() }
    }
    val url = e.metadata.url
    val facts =
        listOfNotNull(e.metadata.site, e.metadata.authors.joinToString(", "), e.metadata.readingMinutes?.let { "$it min read" }).filter {
            it.isNotBlank()
        }
    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(
            title = e.title,
            subtitle = "Article",
            onBack = onBack,
            actions = {
                if (url != null) {
                    IconButton(onClick = { runCatching { uri.openUri(url) } }) {
                        Icon(Icons.AutoMirrored.Filled.OpenInNew, contentDescription = "Open the original page")
                    }
                }
            },
        )
        HorizontalDivider(color = colors.border)
        Column(
            modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 22.dp, vertical = 18.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                e.title,
                style = MaterialTheme.typography.titleLarge.copy(fontSize = 24.sp, lineHeight = 30.sp, fontWeight = FontWeight.SemiBold),
            )
            if (facts.isNotEmpty()) Text(facts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
            val b = blocks
            when {
                b != null && b.isNotEmpty() -> MarkdownDocument(blocks = b, serifBody = true, onOpenArzaLink = onOpenEntityId)
                missing != null && missing!!.isNotBlank() -> ErrorState(missing!!, onRetry = { tries++ })
                missing != null || b != null -> {
                    Column(
                        modifier =
                            Modifier.fillMaxWidth()
                                .padding(top = 16.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                                .padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text("There’s no readable copy of this article.", style = MaterialTheme.typography.titleSmall)
                        Text(
                            "Arza keeps one when an article is saved. Some sites don’t let Arza read them, or show the article only after you sign in.",
                            style = MaterialTheme.typography.bodySmall,
                            color = colors.mutedText,
                        )
                        if (url != null) TextButton(onClick = { runCatching { uri.openUri(url) } }) { Text("Open the original") }
                    }
                }
                else ->
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(top = 24.dp),
                    ) {
                        CircularProgressIndicator(strokeWidth = 2.dp, modifier = Modifier.size(16.dp), color = colors.mutedText)
                        Text("Making a readable copy of the article…", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                    }
            }
            Spacer(Modifier.height(48.dp))
        }
    }
}
