package app.arza.ui

import android.content.Context
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Connection
import app.arza.data.MusicAlbum
import app.arza.data.MusicLibrary
import app.arza.data.MusicPlaylist
import app.arza.data.SongSort
import app.arza.data.userMessage
import app.arza.music.MusicState
import app.arza.music.MusicStore
import app.arza.music.ofAlbum
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private fun settings(context: Context) = context.getSharedPreferences("library", Context.MODE_PRIVATE)

private val sorts =
    listOf(SongSort.Artist to "Artist", SongSort.Title to "Title", SongSort.Newest to "Last added", SongSort.Plays to "Most played")

@Composable
fun MusicScreen(shown: MusicShown, onTurn: (MusicShown) -> Unit, onShow: (Screen) -> Unit, onSheet: (Sheet) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val answer = rememberAnswer(app.questions.music)
    val library by answer.now.collectAsState()
    val songsAnswer = rememberAnswer(app.questions.songs)
    val songsNow by songsAnswer.now.collectAsState()
    val now = rememberSongsNow()
    var naming by rememberSaveable { mutableStateOf(false) }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { app.uploads.add(it, toMusic = true) }

    fun upload() = pick.launch(arrayOf("audio/*"))
    val add = PageAct("music", "Upload music", Lucide.Upload, colors.verdigris, ::upload)
    val list = PageAct("playlist", "New playlist", Lucide.ListMusic, colors.verdigris) { naming = true }
    if (shown == MusicShown.Playlists) Adds(list, add) else Adds(add, list)

    val tracks = now.music.tracks
    val notice: @Composable () -> Unit = {
        if (now.cut) Notice("The server can't be reached. Songs kept on this phone still play.", songsAnswer::refresh)
        else OutOfDate(songsAnswer, songsNow)
    }
    Column(Modifier.fillMaxSize()) {
        PageTabs(MusicShown.entries.map { it to it.label }, shown, onTurn, Modifier.padding(top = 4.dp))
        when {
            tracks.isEmpty() && songsNow.value == null -> NotYet(songsAnswer, songsNow)
            tracks.isEmpty() ->
                Teach(
                    "No music yet",
                    "Upload your songs and Arza sorts them by artist and album. Songs you put in the Music folder of Files show here too.",
                    Modifier.padding(horizontal = PageMargin),
                ) {
                    TeachButton(Lucide.Upload, "Upload music", ::upload)
                }
            shown == MusicShown.Songs -> Songs(now, notice, onShow, onSheet)
            shown == MusicShown.Stats -> MusicStats(now, onShow)
            library.value == null -> NotYet(answer, library)
            else -> Tiles(shown, library.value ?: MusicLibrary(), now, { OutOfDate(answer, library) }, onShow, onSheet) { naming = true }
        }
    }
    if (naming) NewPlaylistDialog({ naming = false }) { onShow(Screen.MusicItem(it.id)) }
}

@Composable
private fun Songs(now: SongsNow, notice: @Composable () -> Unit, onShow: (Screen) -> Unit, onSheet: (Sheet) -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val music = now.music
    var here by rememberSaveable { mutableStateOf(false) }
    var sort by remember {
        val kept = settings(context).getString("sort.songs", null)
        mutableStateOf(SongSort.entries.find { it.value == kept } ?: SongSort.Artist)
    }
    val from = if (here) music.here else music.tracks
    val ready by produceState(app.music.store.sortedAlready(from, sort), from, sort) { value = app.music.store.sorted(from, sort) }
    val sorted = ready ?: return
    LaunchedEffect(sort) { if (sort == SongSort.Plays) app.answers.of(app.questions.songs).refresh() }
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LazyColumn(state = list, contentPadding = pagePadding(6), modifier = Modifier.fillMaxSize()) {
        top { notice() }
        item(key = "play") {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Sideways(Modifier.weight(1f)) { PlayBoth(sorted) }
                Box(Modifier.offset(x = 12.dp)) {
                    SortBy(sorts, sort) {
                        sort = it
                        settings(context).edit { putString("sort.songs", it.value) }
                    }
                }
            }
        }
        item(key = "which") {
            FilterChips(
                listOf(Chip(false, "All", music.tracks.size), Chip(true, "On this phone", music.here.size)),
                here,
                { here = it },
                Modifier.bleed(PageMargin),
            )
        }
        if (here) item(key = "kept") { Kept(music) }
        songs(sorted, now, onShow, onSheet)
    }
}

@Composable
private fun Kept(music: MusicState) {
    val app = LocalContext.current.arza
    val muted = LocalArzaColors.current.mutedText
    val bytes by produceState(0L, music.downloaded) { value = withContext(Dispatchers.IO) { app.music.store.bytes() } }
    val missing = missingInWords(music)
    Column(Modifier.padding(bottom = 6.dp)) {
        SwitchRow("Keep every song on this phone", "", music.keepAll) { app.music.store.setKeepAll(it) }
        if (missing != null && music.isStuck) return@Column Notice(missing, app.music.store::downloadMissing)
        val says =
            missing
                ?: if (music.here.isEmpty())
                    "Songs kept here play without a connection. Keep one from its menu, or a whole album from its page."
                else formatBytes(bytes)
        Text(says, style = MaterialTheme.typography.bodySmall, color = muted)
    }
}

@Composable
fun missingInWords(music: MusicState): String? {
    val online by Connection.online.collectAsState()
    if (music.missing.isEmpty()) return null
    val one = music.missing.size == 1
    val more = "${counted(music.missing.size)} more"
    val come = if (one) "comes" else "come"
    return when {
        music.isStuck -> "$more can't be kept here: ${music.stopped?.userMessage()}."
        !online -> "$more $come when there's a connection."
        music.stopped != null && !music.downloading -> "$more $come when the server can be reached."
        else -> "$more on ${if (one) "its" else "their"} way."
    }
}

@Composable
private fun Tiles(
    shown: MusicShown,
    library: MusicLibrary,
    now: SongsNow,
    notice: @Composable () -> Unit,
    onShow: (Screen) -> Unit,
    onSheet: (Sheet) -> Unit,
    onNewPlaylist: () -> Unit,
) {
    val app = LocalContext.current.arza
    val grid = rememberSaveable(shown, saver = LazyGridState.Saver) { LazyGridState() }
    ToTop { grid.animateScrollToItem(0) }
    val singles = remember(now.music) { now.music.tracks.filter { it.albumId.isEmpty() } }

    fun open(id: String) = onShow(Screen.MusicItem(id))
    LazyVerticalGrid(
        GridCells.Adaptive(150.dp),
        Modifier.fillMaxSize(),
        grid,
        contentPadding = pagePadding(14),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        if (shown == MusicShown.Albums) {
            top { notice() }
            items(library.albums, key = { "album ${it.id}" }) { album ->
                AlbumTile(album, listOfNotNull(album.artist, album.year?.toString()), { open(album.id) })
            }
            if (singles.isNotEmpty())
                item(key = "singles", span = { GridItemSpan(maxLineSpan) }) { SectionTitle("Singles", note = plural(singles.size, "song")) }
            items(singles, key = { "single ${it.id}" }, span = { GridItemSpan(maxLineSpan) }) { track ->
                SongRow(track, now, onPlay = { app.play(singles, track) }) { SongItems(track, now.music, null, onShow, onSheet) }
            }
        }
        if (shown == MusicShown.Artists) {
            top { notice() }
            items(library.artists, key = { "artist ${it.id}" }) { artist ->
                val facts = listOfNotNull(plural(artist.albums, "album").takeIf { artist.albums > 0 }, plural(artist.songs, "song"))
                MusicTile(artist.name, facts.joinToString(" · "), round = true, { open(artist.id) }) {
                    Cover(app.api.coverUrl(artist), artist.name, shape = CircleShape)
                }
            }
        }
        if (shown == MusicShown.Playlists) {
            top { notice() }
            if (library.playlists.isEmpty())
                item(key = "none", span = { GridItemSpan(maxLineSpan) }) {
                    Teach(
                        "No playlists yet",
                        "Put songs together for a moment: cooking, a long drive, falling asleep. Every song has “Add to a playlist” in its menu.",
                    ) {
                        TeachButton(Lucide.ListMusic, "New playlist", onNewPlaylist)
                    }
                }
            items(library.playlists, key = { "playlist ${it.id}" }) { list ->
                MusicTile(list.title, plural(list.songs, "song"), round = false, { open(list.id) }, { app.playPlaylist(list) }) {
                    PlaylistCover(list.title, list.covers.mapNotNull(app.api::coverUrl))
                }
            }
        }
    }
}

private fun ArzaApp.playPlaylist(list: MusicPlaylist) {
    val answer = answers.of(questions.songsOf(list.id))
    scope.launch {
        val kept = answer.now.first { !it.looking }.value
        val cut = !Connection.online.value || !Connection.reached.value
        val asked = answer.refresh()
        if (kept == null || !cut) asked.join()
        val now = answer.now.value
        val songs =
            now.value ?: return@launch notify("“${list.title}” can't be loaded: ${now.problem?.why}", "Try again") { playPlaylist(list) }
        if (songs.isEmpty()) return@launch notify("“${list.title}” has no songs yet")
        play(songs.map { music.store.track(it.id) ?: MusicStore.trackOf(it) })
    }
}

@Composable
fun AlbumTile(album: MusicAlbum, facts: List<String>, onOpen: () -> Unit) {
    val app = LocalContext.current.arza
    MusicTile(
        album.title,
        facts.joinToString(" · "),
        round = false,
        onOpen,
        { app.play(app.music.store.state.value.tracks.ofAlbum(album.id)) },
    ) {
        Cover(app.api.coverUrl(album), album.title)
    }
}

@Composable
private fun MusicTile(
    title: String,
    facts: String,
    round: Boolean,
    onOpen: () -> Unit,
    onPlay: (() -> Unit)? = null,
    cover: @Composable () -> Unit,
) {
    val center = if (round) TextAlign.Center else TextAlign.Start
    Column(Modifier.clip(if (round) RoundedCornerShape(16.dp) else CardShape).clickable(onClick = onOpen)) {
        Box {
            cover()
            if (onPlay != null)
                Box(
                    Modifier.align(Alignment.BottomEnd)
                        .padding(6.dp)
                        .size(48.dp)
                        .padding(2.dp)
                        .clip(CircleShape)
                        .background(MaterialTheme.colorScheme.primary)
                        .clickable(onClick = onPlay),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        Lucide.PlayFilled,
                        "Play $title",
                        tint = MaterialTheme.colorScheme.onPrimary,
                        modifier = Modifier.padding(start = 2.dp).size(18.dp),
                    )
                }
        }
        Text(
            title.ifBlank { "Untitled" },
            style = MaterialTheme.typography.titleMedium,
            textAlign = center,
            maxLines = nameLines(),
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
        )
        Text(
            facts,
            style = MaterialTheme.typography.bodySmall,
            color = LocalArzaColors.current.mutedText,
            textAlign = center,
            maxLines = nameLines(),
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.fillMaxWidth().padding(bottom = 20.dp),
        )
    }
}
