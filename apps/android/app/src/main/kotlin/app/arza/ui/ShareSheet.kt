package app.arza.ui

import android.net.Uri
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.NewNote
import app.arza.data.SharedContent
import app.arza.data.SharedText
import java.time.LocalDate

private fun isVisual(mime: String) = mime.startsWith("image/") || mime.startsWith("video/")

private fun countOf(types: List<String>): String {
    val photos = types.count { it.startsWith("image/") }
    val videos = types.count { it.startsWith("video/") }
    val parts =
        listOf(
                plural(photos, "photo"),
                plural(videos, "video"),
                plural(types.size - photos - videos, "file"),
            )
            .filterNot { it.startsWith("0 ") }
    return listOf(parts.dropLast(1).joinToString(", "), parts.last()).filter { it.isNotEmpty() }.joinToString(" and ")
}

@Composable
fun ShareSheet(shared: SharedContent, adding: Adding, onDone: () -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    val (visual, others) = remember(shared) { shared.files.partition { isVisual(context.contentResolver.getType(it) ?: shared.mime) } }

    fun send(uris: List<Uri>, toPhotos: Boolean) = app.uploads.add(uris, toPhotos)

    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        SheetHeading("Save to Arza")
        if (shared.files.isNotEmpty()) {
            Text(
                countOf(shared.files.map { context.contentResolver.getType(it) ?: shared.mime }),
                style = MaterialTheme.typography.bodyMedium,
                color = colors.mutedText,
            )
            if (visual.isNotEmpty()) {
                MainButton(
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        send(visual, toPhotos = true)
                        send(others, toPhotos = false)
                        onDone()
                    },
                ) {
                    ButtonIcon(Lucide.Images)
                    Text(if (others.isEmpty()) "Save to Photos" else "Save to Photos, the rest to Files")
                }
            }
            val toFiles = {
                send(shared.files, toPhotos = false)
                onDone()
            }
            if (visual.isEmpty())
                MainButton(modifier = Modifier.fillMaxWidth(), onClick = toFiles) {
                    ButtonIcon(Lucide.FolderOpen)
                    Text("Save to Files")
                }
            else
                OutlineButton(modifier = Modifier.fillMaxWidth(), onClick = toFiles) {
                    ButtonIcon(Lucide.FolderOpen)
                    Text(if (others.isEmpty()) "Save to Files" else "Save all to Files")
                }
        }
        if (shared.files.isNotEmpty() && shared.words != null) HorizontalDivider(color = colors.border)
        shared.words?.let { SharedWords(it, adding, onDone) }
    }
}

@Composable
private fun SharedWords(words: SharedText, adding: Adding, onDone: () -> Unit) {
    val colors = LocalArzaColors.current
    var title by rememberSaveable(words.title) { mutableStateOf(words.title) }
    val name = title.trim().ifEmpty { words.title }
    val task = remember(name) { parseQuickAdd(name, day = LocalDate.now()) }
    words.url?.let { link ->
        MainButton(
            modifier = Modifier.fillMaxWidth(),
            onClick = {
                adding.article(link)
                onDone()
            },
        ) {
            ButtonIcon(Lucide.Newspaper)
            Text("Save the article")
        }
        Text(link, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 2, overflow = TextOverflow.Ellipsis)
        HorizontalDivider(color = colors.border)
    }
    Field(title, { title = it }, "Title", Modifier.fillMaxWidth())
    if (task.title != name) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { Understood(task) }
    if (words.body.isNotEmpty() && words.body != words.url) {
        Text(
            words.body,
            style = MaterialTheme.typography.bodySmall,
            color = colors.mutedText,
            maxLines = 4,
            overflow = TextOverflow.Ellipsis,
        )
    }
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        maxItemsInEachRow = if (textIsLarge()) 1 else 2,
    ) {
        OutlineButton(
            modifier = Modifier.weight(1f),
            onClick = {
                adding.add(NewNote(title = name, body = words.body))
                onDone()
            },
        ) {
            ButtonIcon(Lucide.SquarePen)
            Text("Save as a note")
        }
        OutlineButton(
            modifier = Modifier.weight(1f),
            onClick = {
                adding.add(task.copy(body = words.body.ifEmpty { null }), aboutTask(task))
                onDone()
            },
        ) {
            ButtonIcon(Lucide.CircleCheckBig)
            Text("Add as a task")
        }
    }
}
