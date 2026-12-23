package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.dp
import app.arza.data.Edits
import app.arza.data.TITLE
import app.arza.data.TitleKind
import app.arza.data.TitleStatus

@Composable
fun StatusDot(status: TitleStatus?, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    val color =
        when (status) {
            TitleStatus.Want -> colors.azurite
            TitleStatus.InProgress -> colors.ochre
            TitleStatus.Done -> colors.earth
            TitleStatus.Dropped -> colors.faint
            null -> colors.border
        }
    Box(modifier.size(8.dp).clip(CircleShape).background(color))
}

@Composable
fun ShelfProgressBar(done: Int, total: Int, modifier: Modifier = Modifier, color: Color? = null, track: Color? = null) {
    val colors = LocalArzaColors.current
    val part = if (total > 0) (done.toFloat() / total).coerceIn(0f, 1f) else 0f
    Box(modifier.fillMaxWidth().height(4.dp).clip(CircleShape).background(track ?: colors.muted)) {
        Box(
            Modifier.fillMaxWidth(part)
                .height(4.dp)
                .clip(CircleShape)
                .background(color ?: if (part >= 1f) colors.indigo else MaterialTheme.colorScheme.onBackground.copy(alpha = 0.7f))
        )
    }
}

@Composable
fun Tag(text: String) {
    val colors = LocalArzaColors.current
    Text(
        text,
        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
        color = colors.mutedText,
        modifier = Modifier.clip(CircleShape).border(1.dp, colors.border, CircleShape).padding(horizontal = 9.dp, vertical = 3.dp),
    )
}

@Composable
fun Clamp(text: String, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    var open by rememberSaveable { mutableStateOf(false) }
    var long by remember { mutableStateOf(false) }
    val gathered = remember(text) { text.replace(Regex("""\s*\n+\s*"""), " ") }
    Column(modifier) {
        Text(
            if (open) text else gathered,
            style = MaterialTheme.typography.bodyMedium,
            color = colors.mutedText,
            maxLines = if (open) Int.MAX_VALUE else 3,
            overflow = TextOverflow.Ellipsis,
            onTextLayout = { if (!open) long = it.hasVisualOverflow },
        )
        if (long || open)
            QuietButton({ open = !open }, Modifier.offset(x = (-12).dp), color = colors.mutedText) {
                Text(if (open) "Show less" else "Read more")
            }
    }
}

@Composable
fun FactRow(label: String, value: String) {
    Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(
            label,
            style = MaterialTheme.typography.bodySmall,
            color = LocalArzaColors.current.mutedText,
            modifier = Modifier.width(grown(84.dp)),
        )
        Text(value, style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f))
    }
}

@Composable
fun TitleField(edits: Edits, style: TextStyle, modifier: Modifier = Modifier) {
    val title = rememberWords(edits, TITLE)
    DisposableEffect(edits) { onDispose { if (title.text.isBlank()) edits.takeBack(TITLE) } }
    SheetTitle(title.value, { title.type(it, required = true) }, "Untitled", modifier, style)
}

fun sourceOf(kind: TitleKind): String =
    when (kind) {
        TitleKind.Movie,
        TitleKind.Game -> "wikipedia"
        TitleKind.Show -> "tvmaze"
        TitleKind.Book -> "openlibrary"
        TitleKind.Podcast -> "applepodcasts"
        TitleKind.Article -> "web"
    }

private const val LICENCE = "https://creativecommons.org/licenses/by-sa/4.0/"

@Composable
fun Attribution(source: String?, kind: TitleKind?, modifier: Modifier = Modifier) {
    val link = TextLinkStyles(SpanStyle(textDecoration = TextDecoration.Underline))

    fun AnnotatedString.Builder.to(name: String, address: String) = withLink(LinkAnnotation.Url(address, link)) { append(name) }
    val text = buildAnnotatedString {
        when (source) {
            "openlibrary" -> {
                append("Book data from ")
                to("Open Library", "https://openlibrary.org")
                append(", a project of the Internet Archive.")
            }
            "applepodcasts" -> {
                append("Found with ")
                to("Apple Podcasts", "https://podcasts.apple.com")
                append("; details from the show’s own feed.")
            }
            "tvmaze" -> {
                append("TV data from ")
                to("TVmaze", "https://www.tvmaze.com")
                append(", under ")
                to("CC BY-SA", LICENCE)
                append(".")
            }
            "wikipedia" -> {
                append(if (kind == TitleKind.Game) "Game data from " else "Movie data from ")
                to("Wikipedia", "https://en.wikipedia.org")
                append(", under ")
                to("CC BY-SA", LICENCE)
                append(", and ")
                to("Wikidata", "https://www.wikidata.org")
                append(".")
            }
        }
    }
    if (text.isEmpty()) return
    Text(
        text,
        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal),
        color = LocalArzaColors.current.mutedText,
        modifier = modifier.padding(top = 4.dp),
    )
}
