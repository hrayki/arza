package app.arza.ui

import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import androidx.lifecycle.compose.LifecycleStartEffect
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.Edit
import app.arza.data.TitleKind
import app.arza.data.TitleStatus
import app.arza.data.articleChange
import app.arza.data.finished
import app.arza.data.guessed
import app.arza.data.with
import app.arza.page.ArticleShown
import app.arza.page.FromPage
import app.arza.page.LinkRow
import app.arza.page.NextArticle
import app.arza.page.ReaderLook
import app.arza.page.ToPage
import app.arza.page.openOutside
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val STILL_FOR = 3_000L
private val sizes = listOf(16 to "Small", 18 to "Normal", 20 to "Large", 23 to "Largest")
private val widths = listOf(34 to "Narrow", 42 to "Normal", 54 to "Wide")

private fun settings(context: Context) = context.getSharedPreferences("reader", Context.MODE_PRIVATE)

private fun lookIn(context: Context) = settings(context).let { ReaderLook(it.getInt("size", 18), it.getInt("width", 42)) }

private fun nextAfter(id: String, articles: List<ArticleEntity>): NextArticle? {
    val waiting = articles.filter { it.id != id && !it.finished() }
    val next = waiting.firstOrNull { it.begun } ?: waiting.maxByOrNull { it.createdAt } ?: return null
    return NextArticle(next.id, next.title.ifBlank { "Untitled" }, sayLength(next))
}

@Composable
fun ArticleScreen(
    id: String,
    quote: Int?,
    onBack: () -> Unit,
    onSearch: () -> Unit,
    onOpenId: (String) -> Unit,
    onNext: (String) -> Unit,
    onGo: (Place) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val haptics = LocalHapticFeedback.current
    val ticked = rememberTicked()
    val tints = typeColors()
    val edits = rememberEdits(id)
    val now by edits.now.collectAsState()
    val pending by app.acts.pending.collectAsState()
    val article =
        (now.item as? ArticleEntity)?.with(now.properties)?.let { own ->
            guessed(pending).lastOrNull { it.id == id } as? ArticleEntity ?: own
        }
    val answer = rememberAnswer(app.questions.item(id))
    val there by answer.now.collectAsState()
    val copyAnswer = rememberAnswer(app.questions.articleCopy(id))
    val copy by copyAnswer.now.collectAsState()
    val linksNow by rememberAnswer(app.questions.links(id)).now.collectAsState()
    val links = linksNow.value
    val shelf by rememberAnswer(app.questions.shelf(TitleKind.Article)).now.collectAsState()
    var linking by remember { mutableStateOf(false) }
    var choosing by remember { mutableStateOf(false) }
    var look by remember { mutableStateOf(lookIn(context)) }
    var percent by rememberSaveable { mutableIntStateOf(-1) }
    var scrolls by remember { mutableIntStateOf(0) }
    LaunchedEffect(there.value) { there.value?.let(edits::seen) }

    val place =
        remember(edits) {
            ReadingPlace { to, begins ->
                edits.edit(
                    Edit(
                        properties =
                            articleChange {
                                readTo = to
                                if (begins) status = TitleStatus.InProgress
                            }
                    ),
                    hold = true,
                )
                edits.flush()
            }
        }
    LaunchedEffect(scrolls) {
        delay(STILL_FOR)
        place.keep()
    }
    DisposableEffect(place) { onDispose { place.keep() } }
    LifecycleStartEffect(place) { onStopOrDispose { place.keep() } }

    val url = article?.metadata?.url
    val session =
        rememberPageSession(edits, article = true) { message ->
            when (message) {
                is FromPage.OpenItem -> onOpenId(message.id)
                is FromPage.OpenAddress -> openOutside(context, app, message.address)
                is FromPage.Original -> url?.let { openOutside(context, app, it) }
                is FromPage.Next -> onNext(message.id)
                is FromPage.Finish -> article?.let(app::finish)
                is FromPage.Link -> linking = true
                is FromPage.Unlink ->
                    links?.relations?.firstOrNull { it.item.id == message.id }?.let { app.scope.launch { unlink(app, id, it) } }
                is FromPage.Highlighted -> {
                    edits.flush()
                    app.notify("Highlighted")
                }
                is FromPage.Read -> {
                    percent = message.percent
                    place.seen(message.percent, message.moved)
                    if (message.moved) scrolls++
                }
                FromPage.Ticked -> haptics.performHapticFeedback(HapticFeedbackType.ToggleOn)
                else -> {}
            }
        }

    LaunchedEffect(article?.properties?.readTo, article?.properties?.status) {
        val properties = article?.properties ?: return@LaunchedEffect
        place.known(properties.readTo ?: 0, properties.status)?.let { to -> session.send { ToPage.Go(it, to) } }
    }

    val gone = there.problem?.gone == true || (there.value != null && there.value !is ArticleEntity)
    val done = article?.properties?.status == TitleStatus.Done
    Column(Modifier.fillMaxSize()) {
        Box {
            ThingBar(onBack) {
                if (article == null) return@ThingBar
                val at = percent.takeIf { it >= 0 } ?: article.properties.readTo ?: 0
                val left = article.with(articleChange { readTo = at }).minutesLeft
                if (!article.finished() && copy.value?.html != null && at < 100 && left > 0)
                    Text(
                        "$left min left",
                        style = MaterialTheme.typography.bodySmall,
                        color = LocalArzaColors.current.mutedText,
                        modifier = Modifier.padding(end = 4.dp),
                    )
                val tint = if (done) LocalArzaColors.current.indigo else null
                BarIcon(
                    if (done) Lucide.CircleCheck else Lucide.Check,
                    if (done) "Read. Press to put it back" else "Mark read",
                    tint = tint,
                ) {
                    ticked(!done)
                    if (done) app.mark(article, TitleStatus.Want) else app.finish(article)
                }
                BarIcon(Lucide.ALargeSmall, "Size of the text") { choosing = true }
                MoreMenu("More") {
                    if (url != null) Item("Open the original page", Lucide.ExternalLink) { openOutside(context, app, url) }
                    WhereTo(article)
                    HideOrDelete(article, onGone = onBack)
                }
                BarIcon(Lucide.Search, "Search or add", onClick = onSearch)
            }
            if (percent > 0)
                Box(
                    Modifier.align(Alignment.BottomStart)
                        .fillMaxWidth(percent / 100f)
                        .height(2.dp)
                        .background(LocalArzaColors.current.rubric)
                        .semantics {
                            contentDescription = "Read"
                            progressBarRangeInfo = ProgressBarRangeInfo(percent.toFloat(), 0f..100f)
                        }
                )
        }
        SaveNotice(edits, onOpenId, Modifier.padding(horizontal = PageMargin, vertical = 8.dp))
        when {
            gone -> Missing("article", Place.Articles, onGo)
            article == null -> NotYet(answer, there)
            !app.pages.works -> NoEditor()
            copy.value == null && copy.problem == null -> LoadingState()
            else -> {
                val shown =
                    remember(copy.value) {
                        ArticleShown(
                            html = copy.value?.html,
                            why = copy.problem?.why?.let { "$it." },
                            overview = article.metadata.overview,
                            site = article.metadata.site,
                            hasPage = url != null,
                            readTo = if (article.finished()) 0 else article.properties.readTo ?: 0,
                            quote = quote,
                            look = look,
                        )
                    }
                val at = if (percent in 1..99) shown.copy(readTo = percent) else shown
                var bare by remember { mutableStateOf(shown.html == null) }
                LaunchedEffect(shown) {
                    if (bare && shown.html != null) session.send { ToPage.Copy(it, at) }
                    bare = shown.html == null
                }
                val following = remember(shelf.value, id) { nextAfter(id, shelf.value?.titles.orEmpty().filterIsInstance<ArticleEntity>()) }
                val facts = factsOf(article)
                PageHost(
                    session,
                    focus = null,
                    article = at,
                    aboutKey = listOf(facts, article.finished(), following, links, tints(null)),
                    about = { doc ->
                        val (linked, mentions) = links?.rows { tints(it.type) } ?: (emptyList<LinkRow>() to emptyList())
                        ToPage.About(
                            doc,
                            facts = facts,
                            over = article.finished(),
                            next = following,
                            linked = linked,
                            mentions = mentions,
                        )
                    },
                )
            }
        }
    }
    if (linking) LinkSheet(id) { linking = false }
    if (choosing)
        LookSheet(look, onClose = { choosing = false }) { chosen ->
            look = chosen
            settings(context).edit {
                putInt("size", chosen.size)
                putInt("width", chosen.width)
            }
            session.send { ToPage.Article(it, chosen) }
        }
}

private fun factsOf(article: ArticleEntity): String {
    val finished = dateIn(article.properties.finishedOn).takeIf { article.properties.status == TitleStatus.Done }
    return listOfNotNull(
            article.metadata.site,
            article.metadata.authors.joinToString(", "),
            article.minutes.takeIf { it > 0 }?.let { "$it min" },
            finished?.let { "read on ${fullDay(it)}" },
        )
        .filter { it.isNotBlank() }
        .joinToString(" · ")
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun LookSheet(look: ReaderLook, onClose: () -> Unit, onChange: (ReaderLook) -> Unit) {
    val muted = LocalArzaColors.current.mutedText
    val wide = isWide()
    BottomSheet(onClose) {
        Column(Modifier.padding(horizontal = 20.dp).padding(bottom = 28.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Text", style = MaterialTheme.typography.bodySmall, color = muted)
            Segments(sizes, look.size, { onChange(look.copy(size = it)) })
            if (wide) {
                Text("Lines", style = MaterialTheme.typography.bodySmall, color = muted, modifier = Modifier.padding(top = 10.dp))
                Segments(widths, look.width, { onChange(look.copy(width = it)) })
            }
        }
    }
}
