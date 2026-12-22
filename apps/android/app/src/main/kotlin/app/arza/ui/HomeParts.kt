package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.BookEntity
import app.arza.data.PodcastEntity
import app.arza.data.ShowEntity
import app.arza.data.TitleStatus
import app.arza.data.UpNextItem

@Composable
fun <T> steady(list: List<T>, idOf: (T) -> String): List<T> {
    val places = remember { mutableMapOf<String, Int>() }
    list.forEach { places.getOrPut(idOf(it)) { places.size } }
    return list.sortedBy { places[idOf(it)] }
}

val MARK_WIDTH = 46.dp

class Mark(val label: String, val done: Boolean, val run: () -> Unit)

class Told(
    val name: String,
    val about: String = "",
    val book: BookEntity? = null,
    val done: Int = 0,
    val total: Int = 0,
    val mark: Mark? = null,
)

@Composable
fun told(up: UpNextItem): Told {
    val app = LocalContext.current.arza
    val item = up.item
    val series = up.series
    val episode = up.nextEpisode
    if (episode != null) {
        val code = episodeCode(up, episode)
        val did = if (item is PodcastEntity) "listened" else "watched"
        return Told(
            item.title,
            listOf(code, episode.title).filter { it.isNotEmpty() }.joinToString(" · "),
            done = up.watched,
            total = up.total,
            mark = Mark("Mark ${code.ifEmpty { episode.title }} $did", episode.properties.done) { app.watched(up, episode) },
        )
    }
    val mark =
        if (item is ShowEntity || item is PodcastEntity) null
        else Mark("Mark ${item.title} ${mediaStatusLabel(TitleStatus.Done, item.kind).lowercase()}", done = false) { app.finish(item, up) }
    if (item is BookEntity && item.properties.status == TitleStatus.InProgress)
        return Told(item.title, book = item, done = item.properties.currentPage ?: 0, total = item.metadata.pages ?: 0, mark = mark)
    if (series != null) return Told(series.title, "${series.number} ${item.title}", done = series.done, total = series.total, mark = mark)
    return Told(item.title, mediaStatusLabel(item.properties.status, item.kind), mark = mark)
}

@Composable
fun MarkButton(label: String, done: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    Box(
        modifier = modifier.size(48.dp).clip(CircleShape).clickable(enabled = !done, onClickLabel = label, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier =
                Modifier.size(34.dp)
                    .clip(CircleShape)
                    .background(if (done) colors.mutedText else Color.Transparent)
                    .border(1.dp, if (done) colors.mutedText else MaterialTheme.colorScheme.outline, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                Icons.Default.Check,
                contentDescription = label,
                tint = if (done) MaterialTheme.colorScheme.background else colors.mutedText,
                modifier = Modifier.size(17.dp),
            )
        }
    }
}

@Composable
fun BookPage(book: BookEntity) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val focus = LocalFocusManager.current
    val page = book.properties.currentPage ?: 0
    val pages = book.metadata.pages
    var typed by remember(book.id) { mutableStateOf<TextFieldValue?>(null) }
    val shown = typed ?: TextFieldValue(if (page > 0) page.toString() else "")
    var focused by remember { mutableStateOf(false) }
    LaunchedEffect(focused) {
        if (!focused) return@LaunchedEffect
        withFrameNanos {}
        typed = (typed ?: shown).let { it.copy(selection = TextRange(0, it.text.length)) }
    }

    fun commit() {
        val to = typed?.text?.toIntOrNull() ?: 0
        if (typed != null && to != page) app.turnTo(book, to)
        typed = null
    }

    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Text("Page", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
        BasicTextField(
            value = shown,
            onValueChange = { typed = it.copy(text = it.text.filter(Char::isDigit).take(5)) },
            textStyle =
                MaterialTheme.typography.bodyMedium.copy(color = MaterialTheme.colorScheme.onBackground, textAlign = TextAlign.Center),
            singleLine = true,
            cursorBrush = SolidColor(MaterialTheme.colorScheme.onBackground),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { focus.clearFocus() }),
            modifier =
                Modifier.width(grown(46.dp))
                    .clip(RoundedCornerShape(6.dp))
                    .background(colors.surfaceRaised)
                    .padding(vertical = 4.dp)
                    .onFocusChanged {
                        focused = it.isFocused
                        if (!it.isFocused) commit()
                    }
                    .semantics { contentDescription = "Page of ${book.title}" },
        )
        if (pages != null) Text("of $pages", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
    }
}

@Composable private fun grown(width: Dp): Dp = width * (with(LocalDensity.current) { 12.sp.toDp() } / 12.dp)

@Composable fun timeAbove() = LocalDensity.current.fontScale >= 1.5f

@Composable fun timeWidth(): Dp = if (timeAbove()) 0.dp else grown(66.dp)

@Composable
fun Dot(color: Color, hollow: Boolean) {
    val shape = Modifier.size(8.dp).clip(CircleShape)
    Box(if (hollow) shape.border(1.5.dp, LocalArzaColors.current.subtleText, CircleShape) else shape.background(color))
}

@Composable
fun PlanTitle(title: String, first: Boolean = false, over: Boolean = false, struck: Boolean = false) {
    val type = MaterialTheme.typography
    Text(
        title.ifBlank { "Untitled" },
        style =
            (if (first) type.titleLarge.copy(fontSize = 22.sp, lineHeight = 27.sp) else type.bodyLarge).copy(
                textDecoration = if (struck) TextDecoration.LineThrough else TextDecoration.None
            ),
        color = if (over) LocalArzaColors.current.mutedText else MaterialTheme.colorScheme.onBackground,
    )
}

@Composable
fun Said(plain: String, quiet: String) {
    val muted = LocalArzaColors.current.mutedText
    Text(
        buildAnnotatedString {
            append(plain)
            if (plain.isNotEmpty() && quiet.isNotEmpty()) append(" ")
            withStyle(SpanStyle(color = muted)) { append(quiet) }
        },
        style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp, lineHeight = 28.sp),
        modifier = Modifier.padding(vertical = 8.dp),
    )
}

@Composable
fun More(text: String, onClick: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onClick).heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.bodySmall,
            color = LocalArzaColors.current.mutedText,
            modifier = Modifier.padding(start = timeWidth() + MARK_WIDTH),
        )
    }
}

@Composable
fun QuietButton(text: String, onClick: () -> Unit) {
    OutlinedButton(
        onClick = onClick,
        shape = RoundedCornerShape(6.dp),
        contentPadding = PaddingValues(horizontal = 12.dp),
        modifier = Modifier.padding(start = 8.dp).heightIn(min = 36.dp),
    ) {
        Text(text, style = MaterialTheme.typography.bodySmall)
    }
}
