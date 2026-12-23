package app.arza.ui

import androidx.compose.foundation.LocalIndication
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.indication
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.BookEntity
import app.arza.data.PodcastEntity
import app.arza.data.ShowEntity
import app.arza.data.TitleStatus
import app.arza.data.UpNextItem
import app.arza.data.with

@Composable
fun <T> steady(list: List<T>, idOf: (T) -> String): List<T> {
    val places = remember { mutableMapOf<String, Int>() }
    list.forEach { places.getOrPut(idOf(it)) { places.size } }
    return list.sortedBy { places[idOf(it)] }
}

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
    val touch = remember { MutableInteractionSource() }
    Box(
        modifier = modifier.size(48.dp).clickable(touch, indication = null, enabled = !done, onClickLabel = label, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier =
                Modifier.size(34.dp)
                    .clip(CircleShape)
                    .indication(touch, LocalIndication.current)
                    .background(if (done) colors.mutedText else Color.Transparent)
                    .border(1.dp, if (done) colors.mutedText else MaterialTheme.colorScheme.outline, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                Lucide.Check,
                contentDescription = label,
                tint = if (done) MaterialTheme.colorScheme.background else colors.mutedText,
                modifier = Modifier.size(17.dp),
            )
        }
    }
}

@Composable
fun PageNumber(page: Int, label: String, style: TextStyle, modifier: Modifier = Modifier, onPage: (Int) -> Unit) {
    val focus = LocalFocusManager.current
    val ink = MaterialTheme.colorScheme.onBackground
    var typed by remember(label) { mutableStateOf<TextFieldValue?>(null) }
    var changed by remember(label) { mutableStateOf(false) }
    val shown = typed ?: TextFieldValue(if (page > 0) page.toString() else "")
    var focused by remember { mutableStateOf(false) }
    LaunchedEffect(focused) {
        if (!focused) return@LaunchedEffect
        withFrameNanos {}
        typed = (typed ?: shown).let { it.copy(selection = TextRange(0, it.text.length)) }
    }

    fun commit() {
        val to = typed?.text?.toIntOrNull() ?: 0
        if (changed && to != page) onPage(to)
        typed = null
        changed = false
    }

    val digits = maxOf(2, shown.text.length)
    val width = with(LocalDensity.current) { (style.fontSize * 0.56f * digits).toDp() } + 16.dp
    BasicTextField(
        value = shown,
        onValueChange = {
            val next = it.copy(text = it.text.filter(Char::isDigit).take(5))
            if (next.text != shown.text) changed = true
            typed = next
        },
        textStyle = style.copy(color = ink, textAlign = TextAlign.Center, fontFeatureSettings = "lnum, tnum"),
        singleLine = true,
        cursorBrush = SolidColor(ink),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
        keyboardActions = KeyboardActions(onDone = { focus.clearFocus() }),
        modifier =
            modifier.width(width).clip(RowShape).background(LocalArzaColors.current.muted).padding(vertical = 4.dp).onFocusChanged {
                focused = it.isFocused
                if (!it.isFocused) commit()
            },
        decorationBox = { inner ->
            Box(Modifier.fieldLabel(label), propagateMinConstraints = true) {
                if (shown.text.isEmpty()) Text("0", style = style.copy(textAlign = TextAlign.Center), color = LocalArzaColors.current.faint)
                inner()
            }
        },
    )
}

@Composable
fun BookPage(book: BookEntity) {
    val app = LocalContext.current.arza
    val muted = LocalArzaColors.current.mutedText
    val small = MaterialTheme.typography.bodySmall
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Text("Page", style = small, color = muted)
        PageNumber(book.properties.currentPage ?: 0, "Page of ${book.title}", MaterialTheme.typography.bodyMedium) { app.turnTo(book, it) }
        book.metadata.pages?.let { Text("of $it", style = small, color = muted) }
    }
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
        style = MaterialTheme.typography.titleLarge,
        modifier = Modifier.padding(vertical = 8.dp),
    )
}
