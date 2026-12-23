package app.arza.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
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
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.Answer
import app.arza.data.FileEntity
import app.arza.data.FileKind
import app.arza.data.FileTable
import app.arza.data.content
import app.arza.data.picture
import app.arza.data.with
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import kotlinx.coroutines.launch

private const val LOOKED_AT = 200
private const val LONGEST_CHECKED = 4
private const val LINES_AT_ONCE = 40
private const val NEAR = 30
private val WIDEST = 260.dp
private val NARROWEST = 56.dp

private val number = Regex("""^\s*[-+(]?[€${'$'}£¥]?\s?[\d.,\s]*\d\s?%?\)?\s*([A-Z]{3}|[€${'$'}£¥])?\s*$""")
private val asKept = setOf("image/heic", "image/heif", "image/tiff")

class Viewer(val wide: Boolean = false, val draw: LazyListScope.() -> Unit)

private fun endsIn(file: FileEntity, vararg endings: String) = file.title.substringAfterLast('.', "").lowercase() in endings

private fun isTable(file: FileEntity) =
    endsIn(file, "csv", "tsv", "tab") || file.metadata.mime in setOf("text/csv", "text/tab-separated-values")

private fun isProse(file: FileEntity) = endsIn(file, "txt", "md", "markdown", "text") || file.metadata.kind == FileKind.Document

@Composable
fun rememberViewer(file: FileEntity, list: LazyListState, onElsewhere: () -> Unit): Viewer {
    if (isTable(file)) return tableOf(file, list, onElsewhere)
    return when (file.metadata.kind) {
        FileKind.Image -> single { PictureOf(file, onElsewhere) }
        FileKind.Pdf -> pdfOf(file, onElsewhere)
        FileKind.Video -> playerOf(file).let { player -> single { VideoOf(file, player) } }
        FileKind.Audio -> playerOf(file).let { player -> single { SoundOf(file, player) } }
        FileKind.Text,
        FileKind.Document -> wordsOf(file, list, onElsewhere)
        FileKind.Other,
        null -> single { Unknown(file, onElsewhere) }
    }
}

private fun single(content: @Composable () -> Unit) = Viewer { item(key = "viewer") { content() } }

@Composable
private fun playerOf(file: FileEntity): FilePlayer {
    val app = LocalContext.current.arza
    return rememberFilePlayer(app.api.contentUrl(file.id, file.content), sound = file.metadata.kind == FileKind.Audio)
}

@Composable
fun Unknown(file: FileEntity, onElsewhere: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val kind = file.metadata.kind ?: FileKind.Other
    Column(
        Modifier.fillMaxWidth().clip(CardShape).border(1.dp, colors.input, CardShape).padding(horizontal = 24.dp, vertical = 36.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        if (file.metadata.thumb != null)
            AsyncImage(app.api.thumbUrl(file.id, file.picture), null, Modifier.heightIn(max = 280.dp).clip(CardShape))
        else Icon(fileIcon(kind), null, tint = colors.mutedText, modifier = Modifier.size(38.dp))
        Text(
            "Arza can't show this one. Open it with an app that can.",
            style = MaterialTheme.typography.bodyMedium,
            color = colors.mutedText,
            textAlign = TextAlign.Center,
        )
        OutlineButton(onElsewhere) {
            ButtonIcon(Lucide.ExternalLink)
            Text("Open in another app")
        }
    }
}

@Composable
private fun PictureOf(file: FileEntity, onElsewhere: () -> Unit) {
    val app = LocalContext.current.arza
    val m = file.metadata
    val drawable = m.mime !in asKept
    if (!drawable && m.thumb == null) return Unknown(file, onElsewhere)
    var open by rememberSaveable { mutableStateOf(false) }
    val shape = ((m.width ?: 0).toFloat() / (m.height ?: 1).coerceAtLeast(1)).takeIf { it > 0f } ?: 1f
    val preview = app.api.previewUrl(file.id, file.picture)
    Box(
        Modifier.fillMaxWidth().aspectRatio(shape.coerceAtLeast(0.35f)).clip(CardShape).background(LocalArzaColors.current.muted).clickable(
            onClickLabel = "look closer"
        ) {
            open = true
        },
        contentAlignment = Alignment.Center,
    ) {
        WholePicture(preview, file.title, MaterialTheme.colorScheme.onBackground)
    }
    if (open)
        CloseUp(1, 0, { open = false }) { _, zoom ->
            CloserPicture(preview, app.api.contentUrl(file.id, file.content).takeIf { drawable }, file.title, zoom)
        }
}

private const val SHARPER = 1.5f
private const val LARGEST = 4096

@Composable
private fun WholePicture(address: String, name: String, ink: Color) {
    val reached = LocalReached.current
    var tries by remember { mutableIntStateOf(0) }
    var failed by remember(address, reached, tries) { mutableStateOf(false) }
    if (!failed)
        return AsyncImage(
            address,
            name,
            contentScale = ContentScale.Fit,
            onError = { failed = true },
            modifier = Modifier.fillMaxSize(),
        )
    Column(Modifier.padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            if (reached) "This picture can't be loaded." else "The server can't be reached.",
            style = MaterialTheme.typography.bodyMedium,
            color = ink,
            textAlign = TextAlign.Center,
        )
        QuietButton({ tries++ }, color = ink) { Text("Try again") }
    }
}

@Composable
fun CloserPicture(preview: String, whole: String?, name: String, zoom: Zoom) {
    val context = LocalContext.current
    WholePicture(preview, name, OnDark)
    if (whole != null && zoom.scale > SHARPER)
        AsyncImage(
            remember(whole) { ImageRequest.Builder(context).data(whole).size(LARGEST).build() },
            null,
            contentScale = ContentScale.Fit,
            modifier = Modifier.fillMaxSize(),
        )
}

@Composable
private fun VideoOf(file: FileEntity, player: FilePlayer) {
    val app = LocalContext.current.arza
    val m = file.metadata
    val own = (m.width ?: 0).toFloat() / (m.height ?: 1).coerceAtLeast(1)
    val shape = player.shape.takeIf { it > 0f } ?: own.takeIf { it > 0f } ?: (16f / 9)
    Column {
        Box(
            Modifier.fillMaxWidth()
                .aspectRatio(shape.coerceIn(0.6f, 2.4f))
                .clip(CardShape)
                .background(Color.Black)
                .clickable(
                    onClickLabel = if (player.playing) "pause" else "play",
                    onClick = player::toggle,
                ),
            contentAlignment = Alignment.Center,
        ) {
            VideoSurface(player, Modifier.aspectRatio(shape))
            if (!player.drawn && m.thumb != null)
                AsyncImage(
                    app.api.thumbUrl(file.id, file.picture),
                    null,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier.fillMaxSize(),
                )
            OverVideo(player)
        }
        PlayingRow(player, m.duration, MaterialTheme.colorScheme.onBackground, LocalArzaColors.current.mutedText)
        player.problem?.let { InlineNotice(it) }
    }
}

@Composable
fun OverVideo(player: FilePlayer) {
    if (player.waiting && player.playing) return CircularProgressIndicator(Modifier.size(36.dp), color = Color.White, strokeWidth = 3.dp)
    if (player.playing) return
    Box(Modifier.size(64.dp).clip(CircleShape).background(Color.Black.copy(alpha = 0.55f)), contentAlignment = Alignment.Center) {
        Icon(Lucide.PlayFilled, null, tint = Color.White, modifier = Modifier.padding(start = 3.dp).size(26.dp))
    }
}

@Composable
private fun SoundOf(file: FileEntity, player: FilePlayer) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val m = file.metadata
    val facts =
        listOfNotNull(
                m.tags["artist"] ?: m.tags["album_artist"],
                m.tags["album"],
                (m.tags["date"] ?: m.tags["year"])?.take(4),
                m.tags["genre"],
            )
            .filter { it.isNotBlank() }
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(192.dp).clip(CardShape).edged(CardShape)) {
            Picture(app.api.thumbUrl(file.id, file.picture).takeIf { m.thumb != null }, Modifier.fillMaxSize()) {
                Box(Modifier.fillMaxSize().background(colors.verdigris.copy(alpha = 0.12f)), contentAlignment = Alignment.Center) {
                    Icon(Lucide.FileAudio, null, tint = colors.verdigris, modifier = Modifier.size(46.dp))
                }
            }
        }
        m.tags["title"]
            ?.takeIf { it.isNotBlank() }
            ?.let {
                Text(
                    it,
                    style = MaterialTheme.typography.headlineSmall,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(top = 14.dp),
                )
            }
        if (facts.isNotEmpty())
            Text(
                facts.joinToString(" · "),
                style = MaterialTheme.typography.bodyMedium,
                color = colors.mutedText,
                textAlign = TextAlign.Center,
            )
        PlayingRow(player, m.duration, MaterialTheme.colorScheme.onBackground, colors.mutedText, Modifier.padding(top = 10.dp))
        player.problem?.let { InlineNotice(it) }
    }
}

@Composable
private fun <T : Any> WhenNear(list: LazyListState, answer: Answer<T>, more: (T) -> Boolean, load: suspend () -> Unit) {
    LaunchedEffect(list, answer) {
        snapshotFlow { list.layoutInfo.let { it.totalItemsCount - (it.visibleItemsInfo.lastOrNull()?.index ?: 0) } }
            .collect { left ->
                val now = answer.now.value
                if (left <= NEAR && now.problem == null && now.value?.let(more) == true) load()
            }
    }
}

private class TableColumn(val wide: Dp, val numeric: Boolean)

private fun measured(table: FileTable, across: Int, words: TextMeasurer, style: TextStyle, density: Density): List<TableColumn> {
    val rows = table.rows.take(LOOKED_AT)
    return List(across) { at ->
        val cells = rows.map { it.getOrElse(at) { "" } }
        val filled = cells.filter { it.isNotBlank() }
        val looked = filled.sortedByDescending { it.length }.take(LONGEST_CHECKED) + listOfNotNull(table.columns.getOrNull(at))
        val wide =
            looked.maxOfOrNull { words.measure(it, style.copy(fontWeight = FontWeight.Medium), softWrap = false, maxLines = 1).size.width }
                ?: 0
        TableColumn(with(density) { wide.toDp() + 2.dp }.coerceIn(NARROWEST, WIDEST), filled.isNotEmpty() && filled.all(number::matches))
    }
}

@Composable
private fun tableOf(file: FileEntity, list: LazyListState, onElsewhere: () -> Unit): Viewer {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.table(file))
    val now by answer.now.collectAsState()
    val words = rememberTextMeasurer()
    val density = LocalDensity.current
    val style = MaterialTheme.typography.bodySmall
    val sideways = rememberScrollState()
    val table = now.value
    val refused = now.problem != null && table == null && LocalReached.current
    if (refused) return wordsOf(file, list, onElsewhere)
    WhenNear(list, answer, { it.nextRow != null }) { app.questions.moreRows(file, answer) }
    if (table == null) return single { NotYet(answer, now) }
    val across = maxOf(table.columns.size, table.rows.maxOfOrNull { it.size } ?: 0)
    val columns = remember(file.id, across, density.fontScale, table.rows.isEmpty()) { measured(table, across, words, style, density) }
    return Viewer(wide = true) {
        if (table.columns.isNotEmpty())
            stickyHeader(key = "columns") {
                TableRow(table.columns, columns, sideways, style.copy(fontWeight = FontWeight.Medium), head = true)
            }
        items(table.rows.size, key = { "row $it" }, contentType = { "row" }) {
            TableRow(table.rows[it], columns, sideways, style, head = false)
        }
        item(key = "rows") {
            Column {
                if (now.problem != null)
                    InlineNotice("The next rows can't be loaded: ${now.problem?.why}.") {
                        app.scope.launch { app.questions.moreRows(file, answer) }
                    }
                Quiet("${plural(table.totalRows, "row")}, ${plural(across, "column")}")
            }
        }
    }
}

@Composable
private fun TableRow(cells: List<String>, columns: List<TableColumn>, sideways: ScrollState, style: TextStyle, head: Boolean) {
    val colors = LocalArzaColors.current
    Column(Modifier.bleed(PageMargin).background(if (head) colors.muted else MaterialTheme.colorScheme.background)) {
        Row(Modifier.fillMaxWidth().horizontalScroll(sideways).padding(horizontal = PageMargin)) {
            columns.forEachIndexed { at, column ->
                Text(
                    cells.getOrElse(at) { "" },
                    style = style,
                    textAlign = if (column.numeric) TextAlign.End else TextAlign.Start,
                    modifier = Modifier.padding(end = 20.dp, top = 10.dp, bottom = 10.dp).width(column.wide),
                )
            }
        }
        HorizontalDivider(color = colors.border)
    }
}

@Composable
private fun wordsOf(file: FileEntity, list: LazyListState, onElsewhere: () -> Unit): Viewer {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.words(file))
    val now by answer.now.collectAsState()
    WhenNear(list, answer, { it.nextOffset != null }) { app.questions.moreWords(file, answer) }
    val text = now.value?.text
    val refused = now.problem != null && text == null && LocalReached.current
    if (refused || text?.isBlank() == true) return single { Unknown(file, onElsewhere) }
    if (text == null) return single { NotYet(answer, now) }
    val blocks = remember(text) { text.trimEnd().lines().chunked(LINES_AT_ONCE) { it.joinToString("\n") } }
    val prose = isProse(file)
    val style =
        if (prose) MaterialTheme.typography.bodyMedium.copy(lineHeight = 26.sp)
        else MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace, lineHeight = 21.sp)
    return Viewer {
        items(blocks.size, key = { "words $it" }, contentType = { "words" }) {
            SelectionContainer { Text(blocks[it], style = style, modifier = Modifier.fillMaxWidth()) }
        }
        if (now.problem != null)
            item(key = "stopped") {
                InlineNotice("The rest can't be loaded: ${now.problem?.why}.") {
                    app.scope.launch { app.questions.moreWords(file, answer) }
                }
            }
        if (file.metadata.kind == FileKind.Document)
            item(key = "only words") { Quiet("These are the words in it. Open it in another app to see it as it was made.") }
    }
}
