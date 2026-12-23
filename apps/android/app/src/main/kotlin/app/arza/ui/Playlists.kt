package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.LiveTopic
import app.arza.data.NewPlaylist
import app.arza.data.RelationType
import app.arza.data.SetPlaylistTracksRequest
import app.arza.data.Song
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.music.Track
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

private typealias Rearranged = (List<String>) -> List<String>

private fun without(id: String): Rearranged = { ids -> ids - id }

private fun beside(id: String, other: String, after: Boolean): Rearranged = { ids ->
    val rest = ids - id
    val at = rest.indexOf(other)
    if (at < 0) rest + id else rest.toMutableList().apply { add(if (after) at + 1 else at, id) }
}

private fun withLast(id: String): Rearranged = { ids -> ids - id + id }

private val turn = Mutex()

private suspend fun ArzaApp.changePlaylist(id: String, change: Rearranged): Boolean = turn.withLock {
    val before =
        api.getEntity(id)
            .relations
            .filter { it.type == RelationType.InPlaylist && it.sourceId == id }
            .sortedBy { it.position ?: 0.0 }
            .map { it.targetId }
    val after = change(before)
    if (after != before) api.setPlaylistTracks(id, SetPlaylistTracksRequest(after))
    after != before
}

private fun ArzaApp.addTo(playlist: String, name: String, song: Track, onOpen: (String) -> Unit) {
    scope.launch {
        attempt { changePlaylist(playlist) { if (song.id in it) it else it + song.id } }
            .onSuccess { changed ->
                if (changed) answers.changed(LiveTopic.Playlist)
                notify(if (changed) "Added to $name" else "“${song.title}” is already on $name", "Open") { onOpen(playlist) }
            }
            .onFailure { notify("Couldn't change the playlist: ${it.userMessage()}") }
    }
}

class Arranging(private val app: ArzaApp, private val id: String) {
    private val songs = app.answers.of(app.questions.songsOf(id))

    private fun change(next: Rearranged, song: Song) {
        songs.edit { songs ->
            val known = (songs + song).associateBy { it.id }
            next(songs.map { it.id }).mapNotNull(known::get)
        }
        app.scope.launch {
            songs.changing {
                attempt { app.changePlaylist(id, next) }.onFailure { app.notify("Couldn't change the playlist: ${it.userMessage()}") }
            }
            app.answers.changed(LiveTopic.Playlist)
        }
    }

    fun move(song: Song, other: Song, after: Boolean) = change(beside(song.id, other.id, after), song)

    fun takeOut(song: Song, next: Song?) {
        change(without(song.id), song)
        app.notify("Took “${song.title}” out of the playlist", "Undo") {
            change(if (next != null) beside(song.id, next.id, false) else withLast(song.id), song)
        }
    }
}

@Composable
fun NewPlaylistDialog(onClose: () -> Unit, then: (Entity) -> Unit = {}, onMade: (Entity) -> Unit) {
    val app = LocalContext.current.arza
    MakeDialog("New playlist", "", "Create", onClose, { app.editing.create(NewPlaylist(title = it))?.also(then) }, onMade)
}

@Composable
fun PlaylistsSheet(song: String, onClose: () -> Unit, onOpen: (String) -> Unit) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.music)
    val now by answer.now.collectAsState()
    val music by app.music.store.state.collectAsState()
    val track = music.track(song)
    var naming by rememberSaveable { mutableStateOf(false) }
    LazyColumn(contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp)) {
        item(key = "title") { SheetHeading("Add to a playlist") }
        val lists = now.value?.playlists
        if (track == null) return@LazyColumn item(key = "gone") { Quiet("This song isn't here any more.") }
        if (lists == null) item(key = "waiting") { NotYet(answer, now) }
        items(lists.orEmpty(), key = { it.id }) { list ->
            Row(
                Modifier.fillMaxWidth()
                    .clip(RowShape)
                    .clickable {
                        app.addTo(list.id, list.title, track, onOpen)
                        onClose()
                    }
                    .heightIn(min = 60.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                PlaylistCover(list.title, list.covers.mapNotNull(app.api::coverUrl), Modifier.size(44.dp), RowShape)
                Text(list.title.ifBlank { "Untitled" }, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
                Text(plural(list.songs, "song"), style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
            }
        }
        item(key = "new") {
            OutlineButton({ naming = true }, Modifier.padding(top = 10.dp)) {
                ButtonIcon(Lucide.Plus)
                Text("New playlist")
            }
        }
    }
    if (naming && track != null) NewPlaylistDialog({ naming = false }, then = { app.addTo(it.id, it.title, track, onOpen) }) { onClose() }
}
