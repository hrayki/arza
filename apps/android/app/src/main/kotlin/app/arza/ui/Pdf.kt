package app.arza.ui

import android.graphics.Bitmap
import android.graphics.Color as Ink
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.graphics.createBitmap
import app.arza.arza
import app.arza.data.FileEntity
import app.arza.data.attempt
import app.arza.data.content
import app.arza.data.userMessage
import java.io.File
import java.io.IOException
import kotlin.math.sqrt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

private const val MOST_PIXELS = 12_000_000f
private const val SHARPER = 2.2f

class Pdf(file: File) {
    private val turn = Mutex()
    private val renderer = PdfRenderer(ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY))
    private var closed = false
    private val shapes = mutableStateMapOf<Int, Float>()

    val pages = renderer.pageCount

    fun shape(page: Int): Float = shapes[page] ?: shapes[0] ?: A4

    suspend fun draw(page: Int, width: Int): Bitmap? =
        withContext(Dispatchers.IO) {
            turn.withLock {
                if (closed) return@withLock null
                renderer.openPage(page).use { one ->
                    shapes[page] = one.width.toFloat() / one.height
                    val high = width.toFloat() * one.height / one.width
                    val fits = minOf(1f, sqrt(MOST_PIXELS / (width * high)))
                    val drawn = blank((width * fits).toInt().coerceAtLeast(1), (high * fits).toInt().coerceAtLeast(1))
                    drawn.eraseColor(Ink.WHITE)
                    one.render(drawn, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                    drawn
                }
            }
        }

    private fun blank(wide: Int, high: Int) =
        try {
            createBitmap(wide, high)
        } catch (e: OutOfMemoryError) {
            throw IOException("There isn't enough memory for this page", e)
        }

    suspend fun close() =
        withContext(Dispatchers.IO + NonCancellable) {
            turn.withLock {
                if (!closed) renderer.close()
                closed = true
            }
        }

    private companion object {
        const val A4 = 0.707f
    }
}

private sealed interface Opened {
    class Drawn(val pdf: Pdf) : Opened

    class Failed(val why: String, val again: Boolean) : Opened
}

@Composable
fun pdfOf(file: FileEntity, onElsewhere: () -> Unit): Viewer {
    val app = LocalContext.current.arza
    var tries by remember { mutableIntStateOf(0) }
    val opened by
        produceState<Opened?>(null, file.id, file.content, tries) {
            value = null
            var pdf: Pdf? = null
            try {
                val here = app.fetched.file(file.id, file.content, file.title)
                value =
                    attempt { withContext(Dispatchers.IO) { Pdf(here).also { pdf = it } } }
                        .fold({ Opened.Drawn(it) }, { Opened.Failed("This phone can't draw it", again = false) })
                awaitCancellation()
            } catch (e: IOException) {
                value = Opened.Failed(e.userMessage(), again = true)
            } finally {
                pdf?.close()
            }
        }
    var close by rememberSaveable { mutableStateOf<Int?>(null) }
    val now = opened
    if (now is Opened.Failed)
        return Viewer {
            item(key = "viewer") {
                if (now.again) ErrorState("“${file.title}” can't be loaded: ${now.why}.", onRetry = { tries++ })
                else Unknown(file, onElsewhere)
            }
        }
    val pdf = (now as? Opened.Drawn)?.pdf
    val count = pdf?.pages ?: file.metadata.pages ?: 1
    if (pdf != null) close?.let { page -> CloseUp(pdf.pages, page, { close = null }) { at, zoom -> CloserPage(pdf, at, zoom) } }
    return Viewer {
        items(count, key = { "page $it" }, contentType = { "page" }) { at ->
            PdfPage(pdf, at, count, Modifier.padding(bottom = 12.dp)) { close = at }
        }
    }
}

@Composable
private fun PdfPage(pdf: Pdf?, at: Int, count: Int, modifier: Modifier, onClose: () -> Unit) {
    val colors = LocalArzaColors.current
    BoxWithConstraints(
        modifier
            .fillMaxWidth()
            .aspectRatio(pdf?.shape(at) ?: 0.707f)
            .clip(RowShape)
            .background(Color.White)
            .border(1.dp, colors.border, RowShape)
            .clickable(enabled = pdf != null, onClickLabel = "look closer", onClick = onClose)
            .semantics { contentDescription = "Page ${at + 1} of $count" }
    ) {
        val width = constraints.maxWidth
        var broken by remember(pdf, at) { mutableStateOf(false) }
        val drawn by
            produceState<ImageBitmap?>(null, pdf, at, width) {
                attempt { pdf?.draw(at, width)?.asImageBitmap() }.onSuccess { value = it }.onFailure { broken = true }
            }
        drawn?.let { Image(it, null, Modifier.fillMaxSize()) }
        if (broken) Broken(Modifier.align(Alignment.Center))
        if (pdf == null && at == 0)
            CircularProgressIndicator(Modifier.align(Alignment.Center).size(30.dp), color = Color.DarkGray, strokeWidth = 2.dp)
    }
}

@Composable
private fun Broken(modifier: Modifier) =
    Text("This page can't be drawn.", style = MaterialTheme.typography.bodyMedium, color = Color.Black, modifier = modifier.padding(24.dp))

@Composable
private fun CloserPage(pdf: Pdf, at: Int, zoom: Zoom) {
    BoxWithConstraints(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        val shape = pdf.shape(at)
        val wide = minOf(constraints.maxWidth.toFloat(), constraints.maxHeight * shape)
        val sharp = zoom.scale > 1.2f
        var broken by remember(pdf, at) { mutableStateOf(false) }
        val drawn by
            produceState<ImageBitmap?>(null, pdf, at, sharp) {
                attempt { pdf.draw(at, (wide * if (sharp) SHARPER else 1f).toInt())?.asImageBitmap() }
                    .onSuccess { page -> page?.let { value = it } }
                    .onFailure { broken = value == null }
            }
        Box(Modifier.aspectRatio(shape, matchHeightConstraintsFirst = shape < maxWidth / maxHeight).background(Color.White)) {
            drawn?.let { Image(it, "Page ${at + 1}", Modifier.fillMaxSize()) }
            if (broken) Broken(Modifier.align(Alignment.Center))
        }
    }
}
