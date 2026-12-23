package app.arza.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.AlbumEntity
import app.arza.data.AlbumTrack
import app.arza.data.Entity
import app.arza.data.EntityType
import app.arza.data.MusicAlbum
import app.arza.data.MusicArtist
import app.arza.data.MusicLibrary
import app.arza.data.MusicPlaylist
import app.arza.data.PlaylistEntity
import app.arza.data.Song
import app.arza.music.Music
import app.arza.music.MusicStore
import app.arza.music.Track
import app.arza.music.ofAlbum
import app.arza.music.ofArtist

private val notLetters = Regex("""[^a-z0-9\u0080-\uffff]""")

private fun nameKey(name: String) = name.lowercase().replace(notLetters, "")

private fun nothingIn(type: EntityType) =
    when (type) {
        EntityType.Playlist -> "Nothing in it yet. Every song has “Add to a playlist” in its menu."
        EntityType.Artist -> "None of this artist's songs are in your Music folder."
        EntityType.Album -> "None of this album's songs are in your Music folder."
        else -> "This song's file isn't in your Music folder, so it can't be played here."
    }

private class MusicThing(
    val type: EntityType,
    val title: String,
    val songs: List<Track>?,
    val album: MusicAlbum? = null,
    val artist: MusicArtist? = null,
    val list: MusicPlaylist? = null,
)

private fun thingOf(id: String, item: Entity?, library: MusicLibrary?, tracks: List<Track>, listed: List<Song>?): MusicThing? {
    val album = library?.albums?.firstOrNull { it.id == id }
    val artist = library?.artists?.firstOrNull { it.id == id }
    val list = library?.playlists?.firstOrNull { it.id == id }
    val track = tracks.firstOrNull { it.id == id }
    val type =
        item?.type
            ?: when {
                album != null -> EntityType.Album
                artist != null -> EntityType.Artist
                list != null -> EntityType.Playlist
                track != null -> EntityType.Track
                else -> return null
            }
    val byId by lazy { tracks.associateBy { it.id } }
    val songs =
        when (type) {
            EntityType.Album -> tracks.ofAlbum(id)
            EntityType.Artist -> tracks.ofArtist(id)
            EntityType.Playlist -> listed?.map { byId[it.id] ?: MusicStore.trackOf(it) }
            EntityType.Track -> listOfNotNull(track)
            else -> return null
        }
    return MusicThing(
        type,
        item?.title ?: album?.title ?: artist?.name ?: list?.title ?: track?.title.orEmpty(),
        songs,
        album,
        artist,
        list,
    )
}

@Composable
fun MusicItemScreen(
    at: Screen.MusicItem,
    onBack: () -> Unit,
    onSearch: () -> Unit,
    onShow: (Screen) -> Unit,
    onSheet: (Sheet) -> Unit,
    onOpenId: (String) -> Unit,
    onGo: (Place) -> Unit,
) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.item(at.id))
    val item by answer.now.collectAsState()
    val library by rememberAnswer(app.questions.music).now.collectAsState()
    val songsAnswer = rememberAnswer(app.questions.songs)
    val songs by songsAnswer.now.collectAsState()
    val now = rememberSongsNow()
    val isList = item.value?.type == EntityType.Playlist || library.value?.playlists?.any { it.id == at.id } == true
    val listAnswer = rememberAnswer(app.questions.songsOf(at.id), asks = isList)
    val listed by listAnswer.now.collectAsState()
    val thing =
        remember(at.id, item.value, library.value, now.music.tracks, listed.value) {
            thingOf(at.id, item.value, library.value, now.music.tracks, listed.value)
        }
    val gone = item.problem?.gone == true || (item.value != null && thing == null)
    val waits = now.music.tracks.isEmpty() && songs.value == null

    Column(Modifier.fillMaxSize().imePadding(), horizontalAlignment = Alignment.CenterHorizontally) {
        ThingBar(onBack) {
            val playlist = item.value as? PlaylistEntity
            if (playlist != null && !gone) MoreMenu("More") { HideOrDelete(playlist, onGone = onBack) }
            BarIcon(Lucide.Search, "Search or add", onClick = onSearch)
        }
        when {
            gone -> Missing("music", Place.Music, onGo)
            thing == null -> NotYet(answer, item)
            waits -> NotYet(songsAnswer, songs)
            thing.songs == null -> NotYet(listAnswer, listed)
            else -> MusicThingPage(at, thing, item.value, library.value, listed.value.orEmpty(), now, onShow, onSheet, onOpenId)
        }
    }
}

@Composable
private fun MusicThingPage(
    at: Screen.MusicItem,
    thing: MusicThing,
    item: Entity?,
    library: MusicLibrary?,
    listed: List<Song>,
    now: SongsNow,
    onShow: (Screen) -> Unit,
    onSheet: (Sheet) -> Unit,
    onOpenId: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val songs = thing.songs.orEmpty()
    val isAlbum = thing.type == EntityType.Album
    val isArtist = thing.type == EntityType.Artist
    val details = (item as? AlbumEntity)?.metadata
    val albums =
        remember(library, songs, isArtist) {
            val on = songs.mapTo(hashSetOf()) { it.albumId }
            library?.albums.orEmpty().filter { isArtist && it.id in on }.sortedByDescending { it.year ?: 0 }
        }
    val missing =
        remember(details, songs) {
            val have = songs.mapTo(hashSetOf()) { nameKey(it.title) }
            details
                ?.tracks
                .orEmpty()
                .filter { !it.title.isNullOrEmpty() && nameKey(it.title) !in have }
                .takeIf { songs.isNotEmpty() }
                .orEmpty()
        }
    val arranging = remember(at.id) { Arranging(app, at.id) }
    val list = rememberLazyListState()
    val first = rememberSaveable { mutableStateOf(true) }
    val marked = songs.indexOfFirst { it.id == at.song }
    LaunchedEffect(marked) {
        if (marked < 0 || !first.value) return@LaunchedEffect
        first.value = false
        val above = 1 + if (albums.isEmpty()) 0 else 2 + (albums.size + 1) / 2
        list.scrollToItem(above + marked, -list.layoutInfo.viewportSize.height / 3)
    }
    LazyColumn(Modifier.widthIn(max = PageWidth).fillMaxSize(), list, contentPadding = pagePadding(14)) {
        item(key = "head") { MusicHead(thing, item, albums.size, songs, onShow, onOpenId) }
        if (albums.isNotEmpty()) {
            item(key = "albums") { SectionTitle("Albums") }
            items(albums.chunked(2), key = { "albums ${it[0].id}" }) { pair ->
                Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    for (album in pair) Box(Modifier.weight(1f)) {
                        AlbumTile(album, listOfNotNull(album.year?.toString(), plural(album.songs, "song"))) {
                            onShow(Screen.MusicItem(album.id))
                        }
                    }
                    if (pair.size == 1) Spacer(Modifier.weight(1f))
                }
            }
            item(key = "songs") { SectionTitle("Songs") }
        }
        if (songs.isEmpty()) item(key = "nothing") { Quiet(nothingIn(thing.type)) }
        songs(songs, now, onShow, onSheet, home = at.id, marked = at.song, numbered = isAlbum) { track, i ->
            if (thing.type != EntityType.Playlist) return@songs
            val own = listed.firstOrNull { it.id == track.id } ?: return@songs
            Rule()
            Item("Move up", Lucide.ArrowUp, enabled = i > 0) { arranging.move(own, listed[i - 1], after = false) }
            Item("Move down", Lucide.ArrowDown, enabled = i < listed.lastIndex) { arranging.move(own, listed[i + 1], after = true) }
            Item("Take it out", Lucide.X) { arranging.takeOut(own, listed.getOrNull(i + 1)) }
        }
        if (missing.isNotEmpty()) {
            item(key = "missing") { DayLabel("Also on this album, not in your music") }
            items(missing.size, key = { "missing $it" }) { NotHere(missing[it]) }
        }
        details?.attribution?.let { says ->
            item(key = "source") {
                Text(
                    says,
                    style = MaterialTheme.typography.labelMedium,
                    color = LocalArzaColors.current.mutedText,
                    modifier = Modifier.padding(top = 20.dp),
                )
            }
        }
    }
}

@Composable
private fun MusicHead(
    thing: MusicThing,
    item: Entity?,
    albums: Int,
    songs: List<Track>,
    onShow: (Screen) -> Unit,
    onOpenId: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val muted = LocalArzaColors.current.mutedText
    val single = songs.firstOrNull().takeIf { thing.type == EntityType.Track }
    val covered = songs.firstOrNull { it.cover.isNotEmpty() }?.let { app.api.url(it.cover) }
    val style = MaterialTheme.typography.headlineSmall.copy(fontStyle = FontStyle.Italic, textAlign = TextAlign.Center)
    val genres = (item as? AlbumEntity)?.metadata?.genres.orEmpty()
    val seconds = songs.sumOf { it.duration }
    val wide = Modifier.width(208.dp)
    Column(Modifier.fillMaxWidth().padding(bottom = 10.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        when (thing.type) {
            EntityType.Playlist ->
                PlaylistCover(thing.title, thing.list?.covers.orEmpty().mapNotNull(app.api::coverUrl), wide.shadow(8.dp, CardShape))
            EntityType.Artist -> Cover(thing.artist?.let(app.api::coverUrl) ?: covered, thing.title, wide, CircleShape)
            else ->
                Cover(
                    thing.album?.let(app.api::coverUrl) ?: covered,
                    single?.album?.ifEmpty { null } ?: thing.title,
                    wide.shadow(8.dp, CardShape),
                )
        }
        Spacer(Modifier.height(18.dp))
        if (item is PlaylistEntity) {
            val edits = rememberEdits(item.id)
            LaunchedEffect(item) { edits.seen(item) }
            TitleField(edits, style)
            SaveNotice(edits, onOpenId)
        } else Text(thing.title.ifBlank { "Untitled" }, style = style, modifier = Modifier.semantics { heading() })
        val artist = thing.album?.let { it.artist to it.artistId } ?: single?.let { it.artist to it.artistId }
        Text(
            buildAnnotatedString {
                val facts = mutableListOf<AnnotatedString.Builder.() -> Unit>()

                fun fact(text: String?) = text?.takeIf { it.isNotBlank() }?.let { facts += { append(it) } }

                fun link(text: String?, to: Screen) {
                    if (text.isNullOrBlank()) return
                    val look = TextLinkStyles(SpanStyle(fontWeight = FontWeight.Medium))
                    facts += { withLink(LinkAnnotation.Clickable(text, look) { onShow(to) }) { append(text) } }
                }
                artist?.let { (name, id) -> if (id.isNullOrEmpty()) fact(name) else link(name, Screen.MusicItem(id)) }
                single?.let { if (it.albumId.isEmpty()) fact(it.album) else link(it.album, Screen.MusicItem(it.albumId, it.id)) }
                fact(thing.album?.year?.toString())
                fact((item as? AlbumEntity)?.metadata?.label)
                if (thing.type == EntityType.Artist && albums > 0) fact(plural(albums, "album"))
                if (single == null) fact(plural(songs.size, "song"))
                if (single != null) fact(formatDuration(single.duration)) else if (seconds >= 60) fact(lengthInWords(seconds))
                facts.forEachIndexed { at, say ->
                    if (at > 0) append(" · ")
                    say()
                }
            },
            style = MaterialTheme.typography.bodyMedium.copy(lineHeight = 26.sp),
            color = muted,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 4.dp),
        )
        if (genres.isNotEmpty())
            FlowRow(
                Modifier.padding(top = 10.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                genres.forEach { Tag(it) }
            }
        PlayBoth(songs, Modifier.padding(top = 14.dp), shuffles = songs.size > 1)
        KeepButton(songs)
    }
}

@Composable
private fun NotHere(track: AlbumTrack) {
    val muted = LocalArzaColors.current.mutedText
    val small = MaterialTheme.typography.bodySmall
    Row(
        Modifier.fillMaxWidth().padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(track.n.orEmpty(), style = small, color = muted, textAlign = TextAlign.End, modifier = Modifier.width(grown(22.dp)))
        Text(track.title.orEmpty(), style = MaterialTheme.typography.bodyMedium, color = muted, modifier = Modifier.weight(1f))
        track.ms?.let { Text(formatDuration(it / 1000.0), style = small, color = muted) }
    }
}
