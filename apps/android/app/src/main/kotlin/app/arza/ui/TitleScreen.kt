package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshots.SnapshotStateMap
import androidx.compose.runtime.toMutableStateMap
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.BookEntity
import app.arza.data.Edit
import app.arza.data.Edits
import app.arza.data.Entity
import app.arza.data.EpisodeEntity
import app.arza.data.GameEntity
import app.arza.data.ItemSeriesContext
import app.arza.data.LiveEvent
import app.arza.data.LiveTopic
import app.arza.data.MovieEntity
import app.arza.data.PodcastEntity
import app.arza.data.ShowEntity
import app.arza.data.TitleEntity
import app.arza.data.TitleStatus
import app.arza.data.UnknownTitleEntity
import app.arza.data.after
import app.arza.data.asA
import app.arza.data.attempt
import app.arza.data.bookChange
import app.arza.data.titleChange
import app.arza.data.userMessage
import app.arza.data.with
import java.time.LocalDate
import java.util.Locale
import kotlin.math.roundToInt
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

private const val MOST_GENRES = 4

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

private fun languageName(code: String?): String? =
    code?.take(2)?.let { Locale.forLanguageTag(it).getDisplayLanguage(Locale.ENGLISH) }?.takeIf { it.isNotEmpty() }

private fun factsOf(title: TitleEntity): List<String> {
    val m = title.metadata
    val year = m.year?.toString()
    val authors = m.authors.joinToString(", ")
    fun minutes(n: Int?) = n?.let { "$it min" }
    return when (title) {
            is MovieEntity -> listOf(year, minutes(title.metadata.runtime))
            is ShowEntity -> listOf(year, minutes(title.metadata.runtime), title.metadata.network, title.metadata.airStatus)
            is BookEntity -> listOf(authors, year, title.metadata.pages?.let { plural(it, "page") })
            is GameEntity -> listOf(title.metadata.developers.joinToString(", "), year)
            is PodcastEntity ->
                listOf(
                    authors,
                    year,
                    title.metadata.episodeCount?.let { plural(it, "episode") },
                    languageName(title.metadata.language),
                    dateIn(title.metadata.latestEpisode)?.let { "latest ${fullDay(it)}" },
                )
            is ArticleEntity -> listOf(authors, year, title.metadata.site, title.metadata.readingMinutes?.let { "$it min read" })
            is UnknownTitleEntity -> listOf(authors, year)
        }
        .filterNotNull()
        .filter { it.isNotBlank() }
}

private fun linksOf(title: TitleEntity): List<Pair<String, String>> =
    when (title) {
        is MovieEntity -> listOf("On Wikipedia" to title.metadata.wikipedia)
        is GameEntity ->
            listOf(
                "On Wikipedia" to title.metadata.wikipedia,
                "On Steam" to title.metadata.steamAppId?.let { "https://store.steampowered.com/app/$it" },
            )
        is PodcastEntity -> listOf("Website" to title.metadata.website)
        is ArticleEntity -> listOf("Open article" to title.metadata.url)
        is ShowEntity,
        is BookEntity,
        is UnknownTitleEntity -> emptyList()
    }.mapNotNull { (label, address) -> address?.takeIf { it.toHttpUrlOrNull() != null }?.let { label to it } }

private enum class Picking {
    Edition,
    Series,
}

@Composable
fun TitleScreen(
    id: String,
    today: LocalDate,
    onBack: () -> Unit,
    onSearch: () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
    onGo: (Place) -> Unit,
) {
    val app = LocalContext.current.arza
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val answer = rememberAnswer(app.questions.item(id))
    val there by answer.now.collectAsState()
    LaunchedEffect(there.value) { there.value?.let(edits::seen) }
    val title = (now.item as? TitleEntity)?.with(now.properties)
    var picking by rememberSaveable { mutableStateOf<Picking?>(null) }
    val gone = there.problem?.gone == true || (now.item != null && title == null)

    Column(Modifier.fillMaxSize().imePadding(), horizontalAlignment = Alignment.CenterHorizontally) {
        ThingBar(onBack) {
            if (title != null && !gone) {
                SaveIndicator(now.state, Modifier.padding(end = 4.dp), quiet = true)
                if (title is ShowEntity || title is PodcastEntity) LookForEpisodes(title)
                if (title is BookEntity && title.metadata.providerId != null)
                    BarIcon(Lucide.BookCopy, "Edition") { picking = Picking.Edition }
                MoreMenu("More") {
                    if (title !is ArticleEntity) Item("Add to a series", Lucide.Layers) { picking = Picking.Series }
                    HideOrDelete(title, onGone = onBack)
                }
            }
            BarIcon(Lucide.Search, "Search or add", onClick = onSearch)
        }
        when {
            gone -> Missing("title", Place.Media, onGo)
            title == null -> NotYet(answer, there)
            else -> TitlePage(title, today, edits, { OutOfDate(answer, there) }, onOpen, onOpenId)
        }
    }
    when (picking) {
        Picking.Edition -> (title as? BookEntity)?.let { EditionSheet(it) { picking = null } }
        Picking.Series -> title?.let { AddToSeries(it) { picking = null } }
        null -> {}
    }
}

@Composable
private fun LookForEpisodes(title: TitleEntity) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    var looking by remember { mutableStateOf(false) }
    if (looking) {
        Box(Modifier.size(48.dp), contentAlignment = Alignment.Center) {
            CircularProgressIndicator(Modifier.size(18.dp), color = LocalArzaColors.current.mutedText, strokeWidth = 2.dp)
        }
        return
    }
    BarIcon(Lucide.RefreshCw, "Look for new episodes") {
        looking = true
        scope.launch {
            attempt { app.api.refreshTitle(title.id) }
                .onSuccess {
                    app.notify(if (it.added > 0) plural(it.added, "new episode") else "No new episodes")
                    app.answers.changed(LiveEvent(type = LiveTopic.Episode, parentId = title.id))
                }
                .onFailure { app.notify("Couldn't look for new episodes: ${it.userMessage()}") }
            looking = false
        }
    }
}

@Composable
private fun TitlePage(
    title: TitleEntity,
    today: LocalDate,
    edits: Edits,
    notice: @Composable () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val status = title.properties.status
    val done = status == TitleStatus.Done
    val episodic = title is ShowEntity || title is PodcastEntity
    val podcast = title is PodcastEntity
    val overview = remember(title.metadata) { plainText(title.metadata.overview.orEmpty()) }
    val episodesAnswer = rememberAnswer(app.questions.episodes(title.id), asks = episodic)
    val episodesNow by episodesAnswer.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val episodes = remember(episodesNow.value, pending) { episodesNow.value?.after(pending) }
    val series by rememberAnswer(app.questions.seriesOf(title.id)).now.collectAsState()
    val links by rememberAnswer(app.questions.links(title.id)).now.collectAsState()
    var linking by rememberSaveable { mutableStateOf(false) }
    val seasons = rememberSeasons(episodes, podcast)

    fun set(change: JsonObject) {
        edits.edit(Edit(properties = change))
        edits.flush()
    }

    if (podcast) LaunchedEffect(title.id) { lookQuietly(app, title.id) }

    LazyColumn(
        Modifier.widthIn(max = PageWidth).fillMaxSize(),
        contentPadding = pagePadding(12),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        top { notice() }
        item(key = "unsaved") { SaveNotice(edits, onOpenId, Modifier.padding(bottom = 12.dp)) }
        item(key = "head") { Head(title, edits) }
        item(key = "next") {
            val book = title as? BookEntity
            val reading = book != null && !done && (status == TitleStatus.InProgress || (book.properties.currentPage ?: 0) > 0)
            when {
                episodic ->
                    episodes?.let { all -> NextEpisode(all, podcast, today, busy = pending.any { act -> act.guess.any(all::contains) }) }
                reading ->
                    NextPage(book, onPage = { set(bookChange { currentPage = it }) }) {
                        set(titleChange { this.status = TitleStatus.Done })
                    }
                !done -> NextSteps(title) { set(titleChange { this.status = it }) }
            }
        }
        item(key = "standing") {
            Column(Modifier.padding(top = 14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                StatusPicker(status, title.kind?.let { kindInfo(it).statuses } ?: mixedStatuses) { set(titleChange { this.status = it }) }
                if (done)
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("On", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                        DateField(
                            "Day you finished it",
                            title.properties.finishedOn,
                            { set(titleChange { finishedOn = it }) },
                            placeholder = "No day",
                            onClear = { set(titleChange { finishedOn = null }) },
                        )
                    }
                ExternalLinks(linksOf(title))
            }
        }
        if (overview.isNotEmpty()) item(key = "about") { Clamp(overview, Modifier.fillMaxWidth().padding(top = 18.dp)) }
        if (episodic) episodes(title, episodes, podcast, today, seasons) { NotYet(episodesAnswer, episodesNow) }
        if (title is GameEntity && title.metadata.publishers.size + title.metadata.platforms.size > 0)
            item(key = "facts") {
                Column(Modifier.padding(top = 14.dp)) {
                    if (title.metadata.publishers.isNotEmpty()) FactRow("Publisher", title.metadata.publishers.joinToString(", "))
                    if (title.metadata.platforms.isNotEmpty()) FactRow("Platforms", title.metadata.platforms.joinToString(", "))
                }
            }
        items(series.value.orEmpty(), key = { "series ${it.series.id}" }) { InSeries(it, title.id, onOpen) }
        if (series.value?.isEmpty() == true) item(key = "of a series") { OfASeries(title) }
        linked(links.value, title.id, onOpen) { linking = true }
        item(key = "source") { Attribution(title.metadataSource, title.kind, Modifier.fillMaxWidth().padding(top = 18.dp)) }
    }
    if (linking) LinkSheet(title.id) { linking = false }
}

private suspend fun lookQuietly(app: ArzaApp, podcast: String) {
    attempt { app.api.refreshPodcast(podcast) }
        .onSuccess { if (it.added > 0) app.answers.changed(LiveEvent(type = LiveTopic.Episode, parentId = podcast)) }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Head(title: TitleEntity, edits: Edits) {
    val colors = LocalArzaColors.current
    val facts = factsOf(title)
    val genres = title.metadata.genres.take(MOST_GENRES)
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        Poster(title, Modifier.width(144.dp).shadow(6.dp, PictureShape), large = true)
        TitleField(
            edits,
            MaterialTheme.typography.headlineSmall.copy(fontStyle = FontStyle.Italic, textAlign = TextAlign.Center),
            Modifier.padding(top = 16.dp),
        )
        if (facts.isNotEmpty())
            Text(
                facts.joinToString(" · "),
                style = MaterialTheme.typography.bodyMedium,
                color = colors.mutedText,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = 2.dp),
            )
        if (genres.isNotEmpty())
            FlowRow(
                Modifier.padding(top = 12.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                genres.forEach { Tag(it) }
            }
        Spacer(Modifier.height(18.dp))
    }
}

@Composable
private fun Panel(content: @Composable ColumnScope.() -> Unit) {
    val colors = LocalArzaColors.current
    Column(
        Modifier.fillMaxWidth().clip(CardShape).background(colors.card).border(1.dp, colors.border, CardShape).padding(16.dp),
        content = content,
    )
}

@Composable
private fun NextPage(book: BookEntity, onPage: (Int) -> Unit, onDone: () -> Unit) {
    val colors = LocalArzaColors.current
    val page = book.properties.currentPage ?: 0
    val pages = book.metadata.pages ?: 0
    Panel {
        FlowRow(
            horizontalArrangement = Arrangement.SpaceBetween,
            itemVerticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Row {
                val small = MaterialTheme.typography.bodyMedium
                Text("Page", style = small, color = colors.mutedText, modifier = Modifier.alignByBaseline().padding(end = 8.dp))
                PageNumber(page, "Page of ${book.title}", MaterialTheme.typography.headlineMedium, Modifier.alignByBaseline(), onPage)
                val part = if (pages > 0) minOf(100, (page * 100f / pages).roundToInt()) else 0
                val says = listOfNotNull("of $pages".takeIf { pages > 0 }, "$part%".takeIf { part > 0 })
                Text(
                    says.joinToString(" · "),
                    style = small,
                    color = colors.mutedText,
                    modifier = Modifier.alignByBaseline().padding(start = 8.dp),
                )
            }
            OutlineButton(onDone) {
                ButtonIcon(Lucide.Check)
                Text("Mark read")
            }
        }
        if (pages > 0) ShelfProgressBar(page, pages, Modifier.padding(top = 12.dp))
    }
}

private fun startsWith(title: TitleEntity) =
    when (title) {
        is BookEntity -> "Start reading"
        is GameEntity -> "Start playing"
        else -> null
    }.takeIf { title.properties.status != TitleStatus.InProgress }

@Composable
private fun NextSteps(title: TitleEntity, onStatus: (TitleStatus) -> Unit) {
    val start = startsWith(title)
    val mark: @Composable RowScope.() -> Unit = {
        ButtonIcon(Lucide.Check)
        Text("Mark ${doneVerb(title.kind).lowercase()}")
    }
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        if (start != null) {
            MainButton({ onStatus(TitleStatus.InProgress) }) {
                ButtonIcon(Lucide.PlayFilled)
                Text(start)
            }
            OutlineButton({ onStatus(TitleStatus.Done) }, content = mark)
        } else MainButton({ onStatus(TitleStatus.Done) }, content = mark)
    }
}

@Composable
private fun StatusPicker(status: TitleStatus?, options: List<MediaStatus>, onChange: (TitleStatus) -> Unit) {
    val colors = LocalArzaColors.current
    var open by remember { mutableStateOf(false) }
    Box {
        Row(
            Modifier.fillMaxWidth()
                .heightIn(min = 48.dp)
                .clip(RowShape)
                .border(1.dp, MaterialTheme.colorScheme.outline, RowShape)
                .clickable(onClickLabel = "change", role = Role.DropdownList) { open = true }
                .padding(horizontal = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            StatusDot(status)
            Text(
                options.firstOrNull { it.id == status }?.label ?: mediaStatusLabel(status),
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f),
            )
            Icon(Lucide.ChevronDown, null, tint = colors.mutedText, modifier = Modifier.size(16.dp))
        }
        Menu(open, onClose = { open = false }) {
            for (one in options.filter { !it.auto || it.id == status }) {
                if (one.id == TitleStatus.Dropped) Rule()
                Item(one.label, checked = one.id == status, before = { StatusDot(one.id) }) { if (one.id != status) onChange(one.id) }
            }
        }
    }
}

@Composable
private fun ExternalLinks(links: List<Pair<String, String>>) {
    if (links.isEmpty()) return
    val uri = LocalUriHandler.current
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        for ((label, address) in links) {
            OutlineButton({ runCatching { uri.openUri(address) } }) {
                Text(label)
                Icon(
                    Lucide.ExternalLink,
                    null,
                    tint = LocalArzaColors.current.mutedText,
                    modifier = Modifier.padding(start = 8.dp).size(15.dp),
                )
            }
        }
    }
}

private fun isOut(e: EpisodeEntity, today: LocalDate) = dateIn(e.metadata.aired)?.let { it <= today } ?: false

private fun seasonOf(e: EpisodeEntity) = e.properties.season ?: 0

private fun countsFor(episodes: List<EpisodeEntity>, today: LocalDate) = episodes.filter { seasonOf(it) > 0 && isOut(it, today) }

fun nextOf(episodes: List<EpisodeEntity>, podcast: Boolean, today: LocalDate = LocalDate.now()): EpisodeEntity? {
    if (podcast) return episodes.lastOrNull { isOut(it, today) && !it.properties.done }
    val out = countsFor(episodes, today)
    val last = out.indexOfLast { it.properties.done }
    return out.drop(last + 1).firstOrNull { !it.properties.done } ?: out.firstOrNull { !it.properties.done }
}

private fun code(e: EpisodeEntity) = "S${seasonOf(e)}E${e.properties.number ?: 0}"

@Composable
private fun NextEpisode(episodes: List<EpisodeEntity>, podcast: Boolean, today: LocalDate, busy: Boolean) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    if (episodes.isEmpty()) return
    val counted = if (podcast) episodes else countsFor(episodes, today)
    val next = nextOf(episodes, podcast, today)
    val big = MaterialTheme.typography.titleLarge
    val small = MaterialTheme.typography.bodySmall
    Panel {
        if (next == null) {
            val verb = if (podcast) "heard" else "seen"
            Text(if (counted.isEmpty()) "No episode is out yet" else "You’ve $verb every episode that’s out", style = big)
            val coming = episodes.filter { it.metadata.aired != null && !isOut(it, today) }.minByOrNull { it.metadata.aired.orEmpty() }
            val day = dateIn(coming?.metadata?.aired)
            if (coming != null && day != null)
                Text(
                    "${if (podcast) coming.title else "${code(coming)}, ${coming.title},"} comes out on ${fullDay(day, today)}.",
                    style = small,
                    color = colors.mutedText,
                )
            return@Panel
        }
        Text(
            buildAnnotatedString {
                if (!podcast) withStyle(SpanStyle(color = colors.mutedText, fontFeatureSettings = "lnum")) { append("${code(next)}  ") }
                append(next.title)
            },
            style = big,
        )
        val about = listOfNotNull(dateIn(next.metadata.aired)?.let { fullDay(it, today) }, next.metadata.runtime?.let { "$it min" })
        if (about.isNotEmpty()) Text(about.joinToString(" · "), style = small, color = colors.mutedText)
        MainButton({ app.markEpisode(next, true) }, Modifier.fillMaxWidth().padding(top = 12.dp), enabled = !busy) {
            ButtonIcon(Lucide.Check)
            Text(if (podcast) "Mark listened" else "Mark watched")
        }
        if (!podcast && counted.isNotEmpty())
            ShelfProgressBar(counted.count { it.properties.done }, counted.size, Modifier.padding(top = 12.dp))
    }
}

class Seasons(private val begins: () -> Int?, private val turned: SnapshotStateMap<Int, Boolean>) {
    fun isOpen(season: Int) = turned[season] ?: (season == begins())

    fun turn(season: Int) {
        turned[season] = !isOpen(season)
    }
}

@Composable
private fun rememberSeasons(episodes: List<EpisodeEntity>?, podcast: Boolean): Seasons {
    var begins by rememberSaveable { mutableStateOf<Int?>(null) }
    val turned = rememberSaveable(saver = turnedSaver) { mutableStateMapOf() }
    if (begins == null && !podcast && !episodes.isNullOrEmpty())
        begins = nextOf(episodes, false)?.let(::seasonOf) ?: episodes.maxOf(::seasonOf)
    return remember { Seasons({ begins }, turned) }
}

private val turnedSaver =
    listSaver<SnapshotStateMap<Int, Boolean>, Int>(
        save = { map -> map.flatMap { (season, open) -> listOf(season, if (open) 1 else 0) } },
        restore = { all -> all.chunked(2).map { (season, open) -> season to (open == 1) }.toMutableStateMap() },
    )

private fun LazyListScope.episodes(
    title: TitleEntity,
    all: List<EpisodeEntity>?,
    podcast: Boolean,
    today: LocalDate,
    seasons: Seasons,
    waiting: @Composable () -> Unit,
) {
    val counts = if (podcast) all.orEmpty() else countsFor(all.orEmpty(), today)
    val seen = counts.count { it.properties.done }
    item(key = "episodes") {
        SectionTitle(
            "Episodes",
            Modifier.padding(top = 14.dp),
            note = if (counts.isEmpty()) "" else "${counted(seen)} of ${counted(counts.size)} ${if (podcast) "listened" else "watched"}",
        )
    }
    if (all == null) return item(key = "episodes waiting") { waiting() }
    if (all.isEmpty()) return item(key = "no episodes") { Quiet("No episodes known yet.", Modifier.fillMaxWidth()) }
    if (podcast) return items(all.asReversed(), key = { "episode ${it.id}" }, contentType = { "episode" }) { EpisodeRow(it, true, today) }
    val bySeason = all.groupBy(::seasonOf).toList().sortedBy { (season) -> if (season == 0) Int.MAX_VALUE else season }
    for ((season, own) in bySeason) {
        item(key = "season $season") { SeasonRow(title, season, own, seasons.isOpen(season), today) { seasons.turn(season) } }
        if (seasons.isOpen(season)) items(own, key = { "episode ${it.id}" }, contentType = { "episode" }) { EpisodeRow(it, false, today) }
    }
    item(key = "end of seasons") { HorizontalDivider(color = LocalArzaColors.current.border) }
}

@Composable
private fun SeasonRow(title: TitleEntity, season: Int, own: List<EpisodeEntity>, open: Boolean, today: LocalDate, onTurn: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val out = own.filter { isOut(it, today) }
    val left = out.filterNot { it.properties.done }
    val about =
        when {
            out.isEmpty() -> "Not out yet"
            left.isEmpty() -> "All watched"
            else -> "${out.size - left.size} of ${out.size}"
        }
    Column {
        HorizontalDivider(color = colors.border)
        FlowRow(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.End,
            itemVerticalAlignment = Alignment.CenterVertically,
            maxItemsInEachRow = if (textIsLarge()) 1 else 2,
        ) {
            Row(
                Modifier.weight(1f)
                    .clip(RowShape)
                    .clickable(onClickLabel = if (open) "close" else "open", onClick = onTurn)
                    .heightIn(min = 48.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(if (open) Lucide.ChevronDown else Lucide.ChevronRight, null, tint = colors.mutedText, modifier = Modifier.size(18.dp))
                Text(if (season == 0) "Specials" else "Season $season", style = MaterialTheme.typography.bodyMedium)
                Text(about, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 1)
            }
            if (open && left.isNotEmpty())
                QuietButton({ app.watchedAll(title, left) }, Modifier.offset(x = 12.dp), color = colors.mutedText) {
                    Text("Mark all watched")
                }
        }
    }
}

@Composable
private fun EpisodeRow(e: EpisodeEntity, podcast: Boolean, today: LocalDate) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val ticked = rememberTicked()
    var open by rememberSaveable { mutableStateOf(false) }
    val done = e.properties.done
    val day = dateIn(e.metadata.aired)
    val out = isOut(e, today)
    val verb = if (podcast) "listened" else "watched"
    val small = MaterialTheme.typography.bodySmall
    Column {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier.width(38.dp)
                    .requiredSize(48.dp)
                    .clip(CircleShape)
                    .toggleable(done, role = Role.Checkbox) {
                        ticked(it)
                        app.markEpisode(e, it)
                    }
                    .semantics {
                        contentDescription = e.title
                        onClick(if (done) "mark not $verb" else "mark $verb", null)
                    },
                contentAlignment = Alignment.Center,
            ) {
                val ring = if (done) colors.mutedText else colors.mutedText.copy(alpha = 0.7f)
                Box(
                    Modifier.size(20.dp)
                        .clip(CircleShape)
                        .background(if (done) ring else Color.Transparent)
                        .border(1.5.dp, ring, CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    if (done) Icon(Lucide.CheckBold, null, tint = MaterialTheme.colorScheme.background, modifier = Modifier.size(12.dp))
                }
            }
            Row(
                Modifier.weight(1f)
                    .clip(RowShape)
                    .clickable(onClickLabel = if (open) "close" else "read what it is about") { open = !open }
                    .heightIn(min = 48.dp)
                    .padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (!podcast)
                    Text(
                        e.properties.number?.toString().orEmpty(),
                        style = small,
                        color = colors.mutedText,
                        modifier = Modifier.widthIn(min = 18.dp),
                    )
                Text(
                    e.title.ifBlank { "Untitled" },
                    style = MaterialTheme.typography.bodyMedium,
                    color = if (done || !(out || podcast)) colors.mutedText else MaterialTheme.colorScheme.onBackground,
                    maxLines = if (open) Int.MAX_VALUE else 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    if (day == null) "No date yet" else if (out || podcast) shortDay(day, today) else "Out ${shortDay(day, today)}",
                    style = small,
                    color = colors.mutedText,
                )
            }
        }
        if (open) AboutEpisode(e, day.takeIf { out }, today)
    }
}

@Composable
private fun AboutEpisode(e: EpisodeEntity, day: LocalDate?, today: LocalDate) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.item(e.id))
    val now by answer.now.collectAsState()
    val words = now.value?.body?.trim()
    val says =
        when {
            words != null -> words.ifEmpty { "Nothing is written about this one." }
            now.problem != null -> "What it is about can't be loaded: ${now.problem?.why}."
            now.value != null -> "Nothing is written about this one."
            else -> "…"
        }
    val since = listOfNotNull(day?.let { "Out since ${fullDay(it, today)}." }, e.metadata.runtime?.let { "$it min." })
    Text(
        (listOf(says) + since.joinToString(" ")).filter { it.isNotEmpty() }.joinToString("\n"),
        style = MaterialTheme.typography.bodySmall,
        color = LocalArzaColors.current.mutedText,
        modifier = Modifier.padding(start = 38.dp, bottom = 12.dp),
    )
}

@Composable
private fun InSeries(at: ItemSeriesContext, here: String, onOpen: (Entity) -> Unit) {
    val index = at.items.indexOfFirst { it.item.id == here }
    val row = rememberLazyListState(initialFirstVisibleItemIndex = maxOf(0, index - 1))
    Column(Modifier.padding(top = 14.dp)) {
        SectionTitle(at.series.title, note = "${at.done} of ${at.total} ${doneVerb(at.kind?.asA()).lowercase()}") { onOpen(at.series) }
        LazyRow(
            Modifier.bleed(PageMargin),
            row,
            contentPadding = PaddingValues(horizontal = PageMargin, vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            itemsIndexed(at.items, key = { _, it -> it.item.id }) { i, (item, label) ->
                val current = item.id == here
                Column(Modifier.width(88.dp).clip(RowShape).selectable(selected = current) { if (!current) onOpen(item) }) {
                    Poster(item, Modifier.ringed(current))
                    Text(
                        numbered(label, i, item.title),
                        style = MaterialTheme.typography.bodySmall,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(top = 6.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun OfASeries(title: TitleEntity) {
    val app = LocalContext.current.arza
    val kind = title.kind ?: return
    val name = title.metadata.series?.ifBlank { null } ?: return
    val catalogId = title.metadata.seriesId?.ifBlank { null } ?: return
    val shelf by rememberAnswer(app.questions.shelf(kind)).now.collectAsState()
    val others = shelf.value?.titles.orEmpty().count { it.id != title.id && it.metadata.seriesId == catalogId }
    var making by rememberSaveable { mutableStateOf(false) }
    if (others == 0) return
    FlowRow(
        Modifier.fillMaxWidth().padding(top = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        Quiet("Part of $name, like ${plural(others, "other ${kindInfo(kind).noun}")} you have.")
        SmallButton("Make it a series") { making = true }
    }
    if (making) NewSeriesDialog(kind, name, title, { making = false }) {}
}

@Composable
fun numbered(label: String?, index: Int, title: String): AnnotatedString {
    val muted = LocalArzaColors.current.mutedText
    return buildAnnotatedString {
        withStyle(SpanStyle(color = muted, fontWeight = FontWeight.Normal)) { append(label?.trim()?.ifEmpty { null } ?: "${index + 1}") }
        append("  $title")
    }
}

@Composable
fun Modifier.ringed(on: Boolean): Modifier {
    val ink = MaterialTheme.colorScheme.onBackground
    return if (!on) padding(4.dp) else border(2.dp, ink, RowShape).padding(4.dp)
}
