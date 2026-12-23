package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.FileKind
import app.arza.data.PhotoItem
import coil3.compose.AsyncImage

private const val GAP = 4f
private const val HEIGHT = 130f
private const val TALLEST = 0.56f
private const val FLATTEST = 2.4f

data class PhotoRow(val from: Int, val count: Int, val height: Float)

fun shapeOf(photo: PhotoItem): Float {
    val (width, height) = (photo.width ?: 0) to (photo.height ?: 0)
    return if (width > 0 && height > 0) (width.toFloat() / height).coerceIn(TALLEST, FLATTEST) else 1f
}

fun justified(shapes: List<Float>, width: Float, gap: Float, wanted: Float): List<PhotoRow> {
    val rows = mutableListOf<PhotoRow>()
    var from = 0
    var across = 0f
    fun heightFor(count: Int, sum: Float) = (width - gap * (count - 1)) / sum
    for ((at, shape) in shapes.withIndex()) {
        val count = at - from
        val without = if (count > 0) heightFor(count, across) else Float.POSITIVE_INFINITY
        val with = heightFor(count + 1, across + shape)
        if (with > wanted) {
            across += shape
        } else if (without - wanted < wanted - with) {
            rows += PhotoRow(from, count, without)
            from = at
            across = shape
        } else {
            rows += PhotoRow(from, count + 1, with)
            from = at + 1
            across = 0f
        }
    }
    if (from < shapes.size) rows += PhotoRow(from, shapes.size - from, wanted)
    return rows
}

@Composable
fun PhotoStrip(photos: List<PhotoItem>, onOpen: (Int) -> Unit) {
    val app = LocalContext.current.arza
    val muted = LocalArzaColors.current.muted
    BoxWithConstraints(Modifier.fillMaxWidth().padding(top = 4.dp)) {
        val width = maxWidth.value
        val rows = remember(photos, width) { justified(photos.map(::shapeOf), width, GAP, HEIGHT) }
        Column(verticalArrangement = Arrangement.spacedBy(GAP.dp)) {
            for (row in rows) {
                Row(horizontalArrangement = Arrangement.spacedBy(GAP.dp)) {
                    for (at in row.from until row.from + row.count) {
                        val photo = photos[at]
                        Box(
                            Modifier.width((shapeOf(photo) * row.height).dp)
                                .height(row.height.dp)
                                .clip(PictureShape)
                                .background(muted)
                                .clickable { onOpen(at) }
                        ) {
                            AsyncImage(
                                model = app.api.thumbUrl(photo.id, photo.version),
                                contentDescription = photo.title,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.fillMaxSize(),
                            )
                            if (photo.kind == FileKind.Video)
                                Icon(
                                    Lucide.PlayFilled,
                                    null,
                                    tint = Color.White,
                                    modifier = Modifier.align(Alignment.BottomStart).padding(6.dp).size(16.dp),
                                )
                        }
                    }
                }
            }
        }
    }
}
