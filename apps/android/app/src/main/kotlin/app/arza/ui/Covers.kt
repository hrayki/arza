package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.TitleEntity
import app.arza.data.TitleKind
import app.arza.data.with
import coil3.compose.AsyncImage

val pigments =
    listOf(
        Color(0xFFA8506A),
        Color(0xFF96691A),
        Color(0xFF3E6A9E),
        Color(0xFF5B7A57),
        Color(0xFF2A241E),
        Color(0xFFB93E27),
        Color(0xFF66023C),
        Color(0xFF6E4A1E),
    )

fun hashOf(name: String): UInt {
    var hash = 0u
    name.codePoints().forEach { hash = hash * 31u + Character.toChars(it)[0].code.toUInt() }
    return hash
}

@Composable
fun Modifier.edged(shape: Shape): Modifier =
    border(1.dp, if (LocalArzaColors.current.isDark) Color.White.copy(alpha = 0.1f) else Color.Black.copy(alpha = 0.1f), shape)

val LocalReached = compositionLocalOf { true }

@Composable
fun Picture(address: String?, modifier: Modifier = Modifier, made: @Composable () -> Unit) {
    val reached = LocalReached.current
    var failed by remember(address, reached) { mutableStateOf(false) }
    if (address.isNullOrBlank() || failed) return made()
    AsyncImage(
        model = address,
        contentDescription = null,
        contentScale = ContentScale.Crop,
        onError = { failed = true },
        modifier = modifier.background(LocalArzaColors.current.muted),
    )
}

fun posterRatio(kind: TitleKind?) =
    when (kind) {
        TitleKind.Podcast -> 1f
        TitleKind.Article -> 1.91f
        else -> 2f / 3f
    }

@Composable
fun Poster(item: TitleEntity, modifier: Modifier = Modifier, large: Boolean = false) =
    Poster(LocalContext.current.arza.api.coverUrl(item.metadata, large), item.title, item.kind, modifier)

@Composable
fun Poster(address: String?, title: String, kind: TitleKind?, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().aspectRatio(posterRatio(kind)).clip(PictureShape).edged(PictureShape)) {
        Picture(address, Modifier.fillMaxSize()) { MadeCover(title, isBook = kind == TitleKind.Book) }
    }
}

private val TOO_SMALL_FOR_WORDS = 64.dp

@Composable
private fun MadeCover(title: String, isBook: Boolean) {
    val hash = hashOf(title)
    val light = Color.White.copy(alpha = 0.15f)
    BoxWithConstraints(Modifier.fillMaxSize().background(pigments[(hash % pigments.size.toUInt()).toInt()])) {
        val wide = maxWidth
        when ((hash shr 3) % 3u) {
            0u ->
                Box(
                    Modifier.padding(horizontal = wide * 0.14f)
                        .offset(y = maxHeight * 0.09f)
                        .fillMaxWidth()
                        .fillMaxHeight(0.52f)
                        .background(light, RoundedCornerShape(topStartPercent = 50, topEndPercent = 50))
                )
            1u -> Box(Modifier.offset(wide * 0.24f, maxHeight * 0.13f).size(wide * 0.52f).background(light, CircleShape))
            else ->
                Box(Modifier.offset(y = maxHeight * 0.2f).fillMaxWidth().fillMaxHeight(0.26f).background(Color.Black.copy(alpha = 0.15f)))
        }
        if (isBook) Box(Modifier.offset(x = wide * 0.045f).width(1.dp).fillMaxHeight().background(Color.Black.copy(alpha = 0.25f)))
        if (wide >= TOO_SMALL_FOR_WORDS) {
            val size = with(LocalDensity.current) { (wide * 0.135f).coerceIn(10.dp, 21.dp).toSp() }
            Text(
                title,
                style = MaterialTheme.typography.titleMedium.copy(fontSize = size, lineHeight = size * 1.05f),
                color = Color.White,
                maxLines = 4,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.align(Alignment.BottomStart).padding(wide * 0.09f),
            )
        }
    }
}

@Composable
private fun chartColor(name: String): Color {
    val colors = LocalArzaColors.current
    val charts = listOf(colors.cobalt, colors.malachite, colors.tyrian, colors.umber, colors.madder)
    return charts[(hashOf(name) % charts.size.toUInt()).toInt()]
}

@Composable
private fun Blank(name: String, icon: ImageVector) {
    val color = chartColor(name)
    Box(
        Modifier.fillMaxSize().background(color.copy(alpha = 0.18f).compositeOver(LocalArzaColors.current.muted)),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            icon,
            null,
            tint = color.copy(alpha = 0.7f),
            modifier = Modifier.sizeIn(minWidth = 18.dp, minHeight = 18.dp).fillMaxSize(0.25f),
        )
    }
}

@Composable
fun Cover(address: String?, name: String, modifier: Modifier = Modifier, shape: Shape = CardShape) {
    Box(modifier.aspectRatio(1f).clip(shape).edged(shape)) { Picture(address, Modifier.fillMaxSize()) { Blank(name, Lucide.Disc3) } }
}

@Composable fun SmallCover(address: String?, name: String, size: Dp = 44.dp) = Cover(address, name, Modifier.size(size), RowShape)

@Composable
fun PlaylistCover(name: String, covers: List<String>, modifier: Modifier = Modifier, shape: Shape = CardShape) {
    Box(modifier.aspectRatio(1f).clip(shape).edged(shape)) {
        if (covers.size < 4) {
            Picture(covers.firstOrNull(), Modifier.fillMaxSize()) { Blank(name, Lucide.ListMusic) }
            return@Box
        }
        Column {
            for (pair in covers.take(4).chunked(2)) {
                Row(Modifier.weight(1f)) {
                    for (one in pair) Box(Modifier.weight(1f).fillMaxHeight()) {
                        Picture(one, Modifier.fillMaxSize()) { Blank(one, Lucide.Disc3) }
                    }
                }
            }
        }
    }
}
