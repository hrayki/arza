package app.arza.ui

import android.net.Uri
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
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
import app.arza.data.NewTask
import app.arza.data.SharedContent
import app.arza.data.SharedText
import app.arza.data.TaskProperties
import java.time.LocalDate
import java.time.ZoneId

private fun isVisual(mime: String) = mime.startsWith("image/") || mime.startsWith("video/")

private fun howMany(n: Int, one: String, more: String) = if (n == 1) "1 $one" else "$n $more"

private fun countOf(types: List<String>): String {
    val photos = types.count { it.startsWith("image/") }
    val videos = types.count { it.startsWith("video/") }
    val parts =
        listOf(
                howMany(photos, "photo", "photos"),
                howMany(videos, "video", "videos"),
                howMany(types.size - photos - videos, "file", "files"),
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
        Text("Save to Arza", style = MaterialTheme.typography.titleLarge)
        if (shared.files.isNotEmpty()) {
            Text(
                countOf(shared.files.map { context.contentResolver.getType(it) ?: shared.mime }),
                style = MaterialTheme.typography.bodyMedium,
                color = colors.mutedText,
            )
            if (visual.isNotEmpty()) {
                Button(
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        send(visual, toPhotos = true)
                        send(others, toPhotos = false)
                        onDone()
                    },
                ) {
                    Text(if (others.isEmpty()) "Save to Photos" else "Save to Photos, the rest to Files")
                }
            }
            val toFiles = {
                send(shared.files, toPhotos = false)
                onDone()
            }
            if (visual.isEmpty()) Button(modifier = Modifier.fillMaxWidth(), onClick = toFiles) { Text("Save to Files") }
            else
                OutlinedButton(modifier = Modifier.fillMaxWidth(), onClick = toFiles) {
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
    words.url?.let { link ->
        Button(
            modifier = Modifier.fillMaxWidth(),
            onClick = {
                adding.article(link)
                onDone()
            },
        ) {
            Text("Save article")
        }
        Text(link, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 2, overflow = TextOverflow.Ellipsis)
        HorizontalDivider(color = colors.border)
    }
    OutlinedTextField(value = title, onValueChange = { title = it }, label = { Text("Title") }, modifier = Modifier.fillMaxWidth())
    if (words.body.isNotEmpty() && words.body != words.url) {
        Text(
            words.body,
            style = MaterialTheme.typography.bodySmall,
            color = colors.mutedText,
            maxLines = 4,
            overflow = TextOverflow.Ellipsis,
        )
    }
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        OutlinedButton(
            modifier = Modifier.weight(1f),
            onClick = {
                adding.add(NewNote(title = name, body = words.body))
                onDone()
            },
        ) {
            Text("Save as note")
        }
        OutlinedButton(
            modifier = Modifier.weight(1f),
            onClick = {
                val today = TaskProperties(dueDate = LocalDate.now().toString(), timeZone = ZoneId.systemDefault().id)
                adding.add(NewTask(title = name, body = words.body.ifEmpty { null }, properties = today), "Today")
                onDone()
            },
        ) {
            Text("Add as task today")
        }
    }
}
