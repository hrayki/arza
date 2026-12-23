package app.arza.ui

import android.content.ClipData
import android.content.Context
import android.os.Build
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.toClipEntry
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.ArticleHighlights
import app.arza.data.TitleKind
import app.arza.data.TitleStatus
import app.arza.data.finished
import app.arza.data.guessed
import coil3.compose.AsyncImage
import kotlinx.coroutines.launch

private fun settings(context: Context) = context.getSharedPreferences("library", Context.MODE_PRIVATE)

@Composable
fun ArticlesScreen(
    shown: ArticlesShown,
    onTurn: (ArticlesShown) -> Unit,
    onRead: (id: String, quote: Int?) -> Unit,
    onSheet: (Sheet) -> Unit,
) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.shelf(TitleKind.Article))
    val now by answer.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val articles =
        remember(now.value, pending) {
            val guesses = guessed(pending).filterIsInstance<ArticleEntity>().associateBy { it.id }
            now.value?.titles?.filterIsInstance<ArticleEntity>()?.map { guesses[it.id] ?: it }
        }

    fun save() = onSheet(Sheet.LookUp(TitleKind.Article))
    Adds(PageAct(SAVE_ARTICLE, "Save an article", Lucide.Newspaper, LocalArzaColors.current.slate, ::save))

    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
        PageTabs(ArticlesShown.entries.map { it to it.label }, shown, onTurn, Modifier.padding(top = 4.dp))
        if (shown == ArticlesShown.Highlights) {
            Highlights(onRead)
            return@Column
        }
        when {
            articles == null -> NotYet(answer, now)
            articles.isEmpty() ->
                Teach(
                    "No articles yet",
                    "Paste the link of something you want to read. Arza keeps a clean copy, which stays when the page changes or goes away.",
                    Modifier.padding(horizontal = PageMargin),
                ) {
                    TeachButton(Lucide.Newspaper, "Save an article", ::save)
                }
            shown == ArticlesShown.Read -> Read(articles, { OutOfDate(answer, now) }) { onRead(it, null) }
            else -> ToReadList(articles, { OutOfDate(answer, now) }) { onRead(it, null) }
        }
    }
}

@Composable
private fun ToReadList(articles: List<ArticleEntity>, notice: @Composable () -> Unit, onRead: (String) -> Unit) {
    val context = LocalContext.current
    var sort by remember {
        val kept = settings(context).getString("sort.article", null)
        mutableStateOf(ArticleSort.entries.find { it.name == kept } ?: ArticleSort.Newest)
    }
    var length by rememberSaveable { mutableStateOf(ArticleLength.Any) }
    val waiting = remember(articles) { articles.filterNot { it.finished() } }
    val chips =
        remember(waiting) {
            ArticleLength.entries
                .map { Chip(it, it.label, waiting.count(it::has)) }
                .filter { it.id == ArticleLength.Any || (it.count ?: 0) > 0 }
        }
    val chosen = length.takeIf { l -> chips.any { it.id == l } } ?: ArticleLength.Any
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    val parts = remember(articles, chosen, sort) { toRead(articles, chosen, sort) }
    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize(), contentPadding = pagePadding(4)) {
        top { notice() }
        if (waiting.isEmpty()) {
            item(key = "none") { Quiet("You've read everything you saved.") }
            return@LazyColumn
        }
        item(key = "tools") {
            PageTools(
                Modifier.bleed(PageMargin),
                right = {
                    SortBy(ArticleSort.entries.map { it to it.label }, sort) {
                        sort = it
                        settings(context).edit { putString("sort.article", it.name) }
                    }
                },
            ) {
                if (chips.size > 1) FilterChips(chips, chosen, { length = it })
                else Quiet(plural(waiting.size, "article"), Modifier.padding(horizontal = PageMargin))
            }
        }
        section("Reading", "", parts.begun, onRead)
        section("Read later", sayTime(parts.later.sumOf { it.minutes }), parts.later, onRead)
    }
}

private fun LazyListScope.section(title: String, note: String, articles: List<ArticleEntity>, onRead: (String) -> Unit) {
    if (articles.isEmpty()) return
    item(key = "head $title") { SectionTitle(title, Modifier.padding(top = 10.dp), note = note) }
    items(articles, key = { it.id }) { ArticleRow(it) { onRead(it.id) } }
}

@Composable
private fun Read(articles: List<ArticleEntity>, notice: @Composable () -> Unit, onRead: (String) -> Unit) {
    val years = remember(articles) { readByYear(articles) }
    val archived = remember(articles) { articles.filter { it.properties.status == TitleStatus.Dropped } }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize(), contentPadding = pagePadding(4)) {
        top { notice() }
        if (years.isEmpty() && archived.isEmpty()) item(key = "none") { Quiet("What you've read ends up here, by year. Nothing yet.") }
        for ((year, items) in years) {
            val note = listOf(plural(items.size, "article"), sayTime(items.sumOf { it.minutes })).filter { it.isNotEmpty() }
            section(year.ifEmpty { "Some other time" }, note.joinToString(", "), items, onRead)
        }
        section("Archived", plural(archived.size, "article"), archived, onRead)
    }
}

@Composable
private fun ArticleRow(article: ArticleEntity, onRead: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val readTo = article.properties.readTo ?: 0
    Column(Modifier.clip(RowShape).clickable(onClick = onRead)) {
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min).padding(top = 12.dp, bottom = 12.dp)) {
            Column(Modifier.weight(1f).fillMaxHeight(), verticalArrangement = Arrangement.SpaceBetween) {
                Text(
                    article.title.ifBlank { "Untitled" },
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                )
                Column(Modifier.padding(top = 6.dp)) {
                    Text(sayArticle(article), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                    if (article.begun && readTo > 0)
                        ShelfProgressBar(readTo, 100, Modifier.padding(top = 8.dp).widthIn(max = 240.dp), colors.slate)
                }
            }
            app.api.coverUrl(article.metadata)?.let {
                AsyncImage(
                    model = it,
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.padding(start = 12.dp).size(74.dp).clip(RowShape).background(colors.muted),
                )
            }
            Column(Modifier.offset(x = 2.dp, y = (-6).dp).width(48.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                if (article.properties.status != TitleStatus.Done)
                    MarkButton("Mark ${article.title} read", done = false) { app.finish(article) }
                MoreMenu("More for ${article.title}") {
                    WhereTo(article)
                    HideOrDelete(article)
                }
            }
        }
        HorizontalDivider(color = colors.border)
    }
}

@Composable
fun MenuScope.WhereTo(article: ArticleEntity) {
    val app = LocalContext.current.arza
    if (article.finished()) Item("Put back to read", Lucide.BookmarkPlus) { app.mark(article, TitleStatus.Want) }
    else Item("Archive without reading", Lucide.Archive) { app.mark(article, TitleStatus.Dropped) }
    if (article.properties.status == TitleStatus.Dropped) Item("Mark read", Lucide.Check) { app.finish(article) }
}

private class Quote(val at: Int, val words: String)

private fun finding(all: List<ArticleHighlights>, words: String): List<Pair<ArticleEntity, List<Quote>>> {
    val wanted = words.trim()
    return all.mapNotNull { (article, quotes) ->
        val numbered = quotes.mapIndexed(::Quote)
        val shown = if (article.title.contains(wanted, ignoreCase = true)) numbered else numbered.filter { it.words.contains(wanted, true) }
        (article to shown).takeIf { shown.isNotEmpty() }
    }
}

@Composable
private fun Highlights(onRead: (id: String, quote: Int?) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val answer = rememberAnswer(app.questions.highlights)
    val now by answer.now.collectAsState()
    var words by rememberSaveable { mutableStateOf("") }
    val all = now.value
    val shown = remember(all, words) { finding(all.orEmpty(), words) }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LazyColumn(state = list, modifier = Modifier.widthIn(max = PageWidth).fillMaxSize().imePadding(), contentPadding = pagePadding(4)) {
        top { OutOfDate(answer, now) }
        if (all == null) {
            item(key = "waiting") { NotYet(answer, now) }
            return@LazyColumn
        }
        if (all.isEmpty()) {
            item(key = "none") {
                Teach(
                    "No highlights yet",
                    "Select a passage while you read an article and press Highlight. All of them are gathered here, by article.",
                )
            }
            return@LazyColumn
        }
        item(key = "find") {
            FindField(words, { words = it }, "Find in your highlights", Modifier.fillMaxWidth().padding(top = 10.dp, bottom = 4.dp))
        }
        if (shown.isEmpty()) item(key = "nothing") { Quiet("No highlight says that.") }
        shown.forEachIndexed { n, (article, quotes) ->
            item(key = article.id) {
                if (n > 0) HorizontalDivider(Modifier.padding(top = 12.dp), color = colors.border)
                Column(Modifier.fillMaxWidth().clip(RowShape).clickable { onRead(article.id, null) }.padding(vertical = 12.dp)) {
                    Text(
                        article.title.ifBlank { "Untitled" },
                        style = MaterialTheme.typography.titleLarge,
                        modifier = Modifier.semantics { heading() },
                    )
                    Text(
                        listOfNotNull(article.metadata.site, plural(quotes.size, "highlight")).joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                    )
                }
            }
            itemsIndexed(quotes, key = { _, quote -> "${article.id} ${quote.at}" }) { _, quote ->
                QuoteRow(quote.words, article.title) { onRead(article.id, quote.at) }
            }
        }
    }
}

@Composable
private fun QuoteRow(words: String, from: String, onOpen: () -> Unit) {
    val app = LocalContext.current.arza
    val clipboard = LocalClipboard.current
    val scope = rememberCoroutineScope()
    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min).padding(bottom = 12.dp), verticalAlignment = Alignment.Top) {
        Box(Modifier.width(2.dp).fillMaxHeight().background(LocalArzaColors.current.ochre))
        Text(
            words,
            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Normal),
            modifier =
                Modifier.weight(1f).clickable(onClickLabel = "Open the article here", onClick = onOpen).padding(start = 14.dp, end = 4.dp),
        )
        BarIcon(Lucide.Copy, "Copy") {
            scope.launch {
                clipboard.setClipEntry(ClipData.newPlainText("", "“$words” ($from)").toClipEntry())
                if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) app.notify("Copied")
            }
        }
    }
}
