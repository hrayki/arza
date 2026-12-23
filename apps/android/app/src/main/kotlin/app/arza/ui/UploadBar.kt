package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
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
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Connection
import app.arza.upload.Sending
import app.arza.upload.Step
import app.arza.upload.Upload
import kotlinx.coroutines.delay

private const val STAYS = 6_000L
private const val WHOLE = 100

private fun names(items: List<Upload>) =
    if (items.size <= 2) items.joinToString(", ") { it.file.name } else "${items[0].file.name} and ${counted(items.size - 1)} more"

private fun files(n: Int) = plural(n, "file")

@Composable
fun UploadBar(shownIn: String?, onOpenId: (String) -> Unit, onGo: (Place) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val now by app.uploads.now.collectAsState()
    val online by Connection.online.collectAsState()
    val reached by Connection.reached.collectAsState()
    val items = now.items.filter { !it.aside && (shownIn == null || it.note != shownIn) }
    val active = now.reading > 0 || items.any { it.open }
    val left = items.filter { it.left }
    val finished = !active && items.isNotEmpty() && left.isEmpty()
    LaunchedEffect(finished) {
        if (finished) {
            delay(STAYS)
            app.uploads.clear()
        }
    }
    if (!active && items.isEmpty()) return

    val done = items.filter { it.step == Step.Done }
    val known = items.filter { it.step == Step.Known }
    val failed = items.filter { it.step == Step.Failed }
    val stopped = items.filter { it.step == Step.Stopped }
    val sending = items.filter { it.step == Step.Sending }
    val waitingWhy = items.firstOrNull { it.step == Step.Waiting && it.why.isNotEmpty() }?.why.orEmpty()
    val size = items.sumOf { it.file.size }
    val sent = items.sumOf { if (it.open) now.sentOf(it) else it.file.size }
    val ended = items.count { !it.open }
    val fraction = if (size > 0) (sent.toFloat() / size).coerceIn(0f, 1f) else if (items.isEmpty()) 0f else ended.toFloat() / items.size

    val title: String
    var detail = ""
    when {
        active && items.isEmpty() -> title = "Reading what you picked…"
        active -> {
            title =
                if (items.size == 1) "Uploading ${items[0].file.name}"
                else "Uploading ${counted(minOf(ended + 1, items.size))} of ${counted(items.size)}"
            detail =
                when {
                    !online -> "Goes on when there's a connection"
                    !reached -> "The server can't be reached. Arza keeps trying."
                    sending.isEmpty() && waitingWhy.isNotEmpty() -> "$waitingWhy. Arza keeps trying."
                    items.size == 1 -> "${formatBytes(sent)} of ${formatBytes(size)}"
                    sending.isNotEmpty() -> names(sending)
                    else -> ""
                }
        }
        stopped.isNotEmpty() -> {
            title = "Upload stopped"
            detail =
                listOf(
                        "${counted(done.size + known.size)} of ${counted(items.size)} uploaded",
                        if (failed.isEmpty()) "" else "${counted(failed.size)} failed",
                    )
                    .filter { it.isNotEmpty() }
                    .joinToString(" · ")
        }
        failed.isNotEmpty() -> {
            title = "${files(failed.size)} didn't upload"
            detail = "${names(failed)}: ${failed[0].why}"
        }
        done.isEmpty() -> {
            title = "Already in your files"
            detail = names(known)
        }
        else -> {
            title = if (done.size == 1) "Uploaded ${done[0].file.name}" else "Uploaded ${files(done.size)}"
            if (known.isNotEmpty())
                detail = "${if (known.size == 1) "${known[0].file.name} was" else "${counted(known.size)} were"} already in your files"
        }
    }

    val trouble = !active && left.isNotEmpty()
    val tint = if (trouble) colors.rubric else colors.ochre
    Column(Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.background)) {
        HorizontalDivider(color = colors.border)
        if (active)
            ShelfProgressBar(
                (fraction * WHOLE).toInt(),
                WHOLE,
                Modifier.padding(start = PageMargin, end = PageMargin, top = 8.dp),
                colors.ochre,
            )
        Row(
            Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(start = PageMargin, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Box(
                Modifier.size(32.dp).clip(CircleShape).background(if (trouble) colors.rubricSoft else colors.ochreSoft),
                contentAlignment = Alignment.Center,
            ) {
                if (active) CircularProgressIndicator(Modifier.size(16.dp), color = tint, strokeWidth = 2.dp)
                else Icon(if (trouble) Lucide.TriangleAlert else Lucide.Check, null, tint = tint, modifier = Modifier.size(16.dp))
            }
            Column(Modifier.weight(1f).padding(vertical = 6.dp).semantics { liveRegion = LiveRegionMode.Polite }) {
                Text(title, style = MaterialTheme.typography.labelLarge, maxLines = nameLines(), overflow = TextOverflow.Ellipsis)
                if (detail.isNotEmpty())
                    Text(
                        detail,
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (active) {
                    Text(
                        "${(fraction * WHOLE).toInt()}%",
                        style = MaterialTheme.typography.labelSmall,
                        color = colors.mutedText,
                    )
                    QuietButton(onClick = { app.uploads.stop() }) { Text("Stop") }
                    return@Row
                }
                if (left.isNotEmpty()) QuietButton(onClick = { app.uploads.retry() }) { Text("Try again") }
                val kept = done + known
                if (kept.isNotEmpty())
                    QuietButton({
                        val only = kept.singleOrNull()?.made
                        if (left.isEmpty()) app.uploads.clear()
                        if (only != null) onOpenId(only) else onGo(if (kept.all { it.toPhotos }) Place.Photos else Place.Files)
                    }) {
                        Text("Open")
                    }
                BarIcon(Lucide.X, "Close") { app.uploads.clear() }
            }
        }
    }
}
