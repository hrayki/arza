package app.arza.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.data.values
import java.io.IOException
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val PATIENCE = 4_000L
private const val NAMED = 3

data class UnsavedWords(val name: String, val copy: String)

private fun named(title: String) = title.trim().ifEmpty { null }?.let { "“$it”" } ?: "something untitled"

fun unsavedWords(app: ArzaApp): List<UnsavedWords> =
    app.editing.unsaved.value.map { UnsavedWords(named(it.label), wordsOf(it)) } +
        app.events.all.value.values.map { UnsavedWords(named(it.form.title), wordsOf(it.form)) }

private fun wordsOf(form: EventForm): String {
    val times = listOfNotNull(form.startDate, form.startTime.takeIf { !form.allDay }, form.endDate, form.endTime.takeIf { !form.allDay })
    return listOf("# ${form.title}", form.notes, form.location, times.joinToString(" ")).filter { it.isNotBlank() }.joinToString("\n\n")
}

fun namesOf(words: List<UnsavedWords>): String {
    val shown = words.take(NAMED).map { it.name } + listOfNotNull((words.size - NAMED).takeIf { it > 0 }?.let { "$it more" })
    return when (shown.size) {
        1 -> shown[0]
        2 -> "${shown[0]} and ${shown[1]}"
        else -> "${shown.dropLast(1).joinToString(", ")}, and ${shown.last()}"
    }
}

@Composable
fun rememberCopyOfWords(onDone: () -> Unit = {}): () -> Unit {
    val app = LocalContext.current.arza
    val pick =
        rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/markdown")) { uri ->
            if (uri == null) return@rememberLauncherForActivityResult
            val text = unsavedWords(app).joinToString("\n\n---\n\n") { it.copy }
            app.scope.launch {
                attempt {
                    withContext(Dispatchers.IO) {
                        val out = app.contentResolver.openOutputStream(uri) ?: throw IOException("That file can't be written")
                        out.use { it.write(text.toByteArray()) }
                    }
                }
                    .onSuccess { onDone() }
                    .onFailure { app.notify("Your words weren't saved to a file: ${it.userMessage()}") }
            }
        }
    return { pick.launch("arza-unsaved-${LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyy-MM-dd-HHmm"))}.md") }
}

@Composable
fun SignOutButton() {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    var leaving by remember { mutableStateOf(false) }
    var words by remember { mutableStateOf<List<UnsavedWords>?>(null) }
    var files by remember { mutableIntStateOf(0) }

    fun leave() {
        words = null
        leaving = true
        app.scope.launch { app.signOut() }
    }

    val copy = rememberCopyOfWords(onDone = ::leave)
    OutlinedButton(
        enabled = !leaving,
        onClick = {
            leaving = true
            app.scope.launch {
                app.editing.saveEverything(PATIENCE)
                val left = unsavedWords(app)
                files = app.uploads.now.value.items.count { it.open || it.left }
                leaving = false
                if (left.isEmpty() && files == 0) leave() else words = left
            }
        },
    ) {
        Text(if (leaving) "Signing out…" else "Sign out")
    }

    words?.let { left ->
        val about = buildList {
            if (left.isNotEmpty())
                add("Your last words in ${namesOf(left)} haven't reached the server. Signing out removes them from this phone.")
            if (files > 0) add("${if (files == 1) "1 file hasn't" else "$files files haven't"} finished uploading. Signing out stops that.")
        }
        AlertDialog(
            onDismissRequest = { words = null },
            title = {
                Text(
                    if (left.isEmpty()) "Sign out before the upload is done?" else "Sign out with unsaved words?",
                    style = MaterialTheme.typography.titleLarge,
                )
            },
            text = { Text(about.joinToString("\n\n")) },
            confirmButton = {
                Column(horizontalAlignment = Alignment.End) {
                    if (left.isNotEmpty()) TextButton(onClick = { copy() }) { Text("Download them and sign out") }
                    TextButton(onClick = ::leave) {
                        Text(if (left.isEmpty()) "Sign out" else "Sign out without them", color = colors.rubric)
                    }
                    TextButton(onClick = { words = null }) { Text("Cancel") }
                }
            },
        )
    }
}

@Composable
fun WaitingWords(modifier: Modifier = Modifier) {
    val app = LocalContext.current.arza
    val edits by app.editing.unsaved.collectAsState()
    val events by app.events.all.collectAsState()
    val words = remember(edits, events) { unsavedWords(app) }
    val copy = rememberCopyOfWords()
    var asks by remember { mutableStateOf(false) }
    if (words.isEmpty()) return
    NoticeBox("You were signed out before your last words in ${namesOf(words)} were saved. Sign in to save them.", modifier) {
        TextButton(onClick = { asks = true }) { Text("Drop them") }
        OutlinedButton(onClick = { copy() }) { Text("Download a copy") }
    }
    if (asks) {
        AlertDialog(
            onDismissRequest = { asks = false },
            title = { Text("Drop your last words?", style = MaterialTheme.typography.titleLarge) },
            text = { Text("What you wrote in ${namesOf(words)} is removed from this phone, and was never saved.") },
            confirmButton = {
                TextButton(
                    onClick = {
                        asks = false
                        app.forgetWords()
                    }
                ) {
                    Text("Drop them", color = LocalArzaColors.current.rubric)
                }
            },
            dismissButton = { TextButton(onClick = { asks = false }) { Text("Cancel") } },
        )
    }
}
