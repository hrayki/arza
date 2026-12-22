package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Connection
import app.arza.upload.Sending
import app.arza.upload.Step
import app.arza.upload.Upload
import kotlinx.coroutines.delay

private const val STAYS = 6_000L

private fun names(items: List<Upload>) =
    if (items.size <= 2) items.joinToString(", ") { it.file.name } else "${items[0].file.name} and ${items.size - 1} more"

private fun files(n: Int) = if (n == 1) "1 file" else "$n files"

@Composable
fun UploadBar(onOpenId: (String) -> Unit, onGo: (Place) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val now by app.uploads.now.collectAsState()
    val online by Connection.online.collectAsState()
    val reached by Connection.reached.collectAsState()
    val items = now.items
    val active = now.active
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
            title = if (items.size == 1) "Uploading ${items[0].file.name}" else "Uploading ${minOf(ended + 1, items.size)} of ${items.size}"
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
                        "${done.size + known.size} of ${items.size} uploaded",
                        if (failed.isEmpty()) "" else "${failed.size} failed",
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
                detail = "${if (known.size == 1) "${known[0].file.name} was" else "${known.size} were"} already in your files"
        }
    }

    Column(modifier = Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.background)) {
        HorizontalDivider(color = colors.border)
        if (active) {
            LinearProgressIndicator(
                progress = { fraction },
                color = colors.ochre,
                trackColor = colors.surfaceRaised,
                drawStopIndicator = {},
                modifier = Modifier.fillMaxWidth().height(3.dp),
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(start = 16.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (!active) {
                Icon(
                    if (left.isEmpty()) Icons.Default.Check else Icons.Default.ErrorOutline,
                    null,
                    tint = if (left.isEmpty()) colors.ochre else colors.rubric,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(Modifier.width(10.dp))
            }
            Column(modifier = Modifier.weight(1f).padding(vertical = 6.dp)) {
                Text(title, style = MaterialTheme.typography.labelLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (detail.isNotEmpty())
                    Text(
                        detail,
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
            }
            if (active) {
                TextButton(onClick = { app.uploads.stop() }) { Text("Stop") }
            } else {
                if (left.isNotEmpty()) TextButton(onClick = { app.uploads.retry() }) { Text("Try again") }
                val kept = done + known
                if (kept.isNotEmpty()) {
                    TextButton(
                        onClick = {
                            val only = kept.singleOrNull()?.made
                            if (left.isEmpty()) app.uploads.clear()
                            if (only != null) onOpenId(only) else onGo(if (kept.all { it.toPhotos }) Place.Photos else Place.Files)
                        }
                    ) {
                        Text("Open")
                    }
                }
                IconButton(onClick = { app.uploads.clear() }) {
                    Icon(Icons.Default.Close, contentDescription = "Close", tint = colors.mutedText, modifier = Modifier.size(18.dp))
                }
            }
        }
    }
}
