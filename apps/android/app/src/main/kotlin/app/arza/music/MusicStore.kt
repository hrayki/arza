package app.arza.music

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import app.arza.data.Account
import app.arza.data.Api
import app.arza.data.PART
import app.arza.data.Paths
import app.arza.data.Song
import app.arza.data.SongSort
import app.arza.data.maySucceedLater
import app.arza.data.phoneIsFull
import app.arza.data.wire
import java.io.File
import java.text.Collator
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class Track(
    val id: String,
    val title: String = "",
    val artist: String = "",
    @SerialName("artist_id") val artistId: String = "",
    val album: String = "",
    @SerialName("album_id") val albumId: String = "",
    @SerialName("track_number") val trackNumber: Int = 0,
    @SerialName("disc_number") val discNumber: Int = 0,
    val duration: Double = 0.0,
    @SerialName("file_id") val fileId: String = "",
    val cover: String = "",
    val plays: Int = 0,
) {
    val by: String
        get() = listOf(artist, album).filter { it.isNotBlank() }.joinToString(" · ")
}

private fun titles() = Collator.getInstance().apply { strength = Collator.SECONDARY }

fun List<Track>.sortedBy(sort: SongSort): List<Track> =
    when (sort) {
        SongSort.Artist -> this
        SongSort.Newest -> sortedByDescending { it.id }
        SongSort.Plays -> sortedByDescending { it.plays }
        SongSort.Title -> {
            val names = titles()
            map { names.getCollationKey(it.title) to it }.sortedBy { (key) -> key }.map { (_, track) -> track }
        }
    }

private val asOnTheRecord = compareBy<Track> { it.discNumber }.thenBy { it.trackNumber }

fun List<Track>.ofAlbum(id: String): List<Track> = filter { it.albumId == id }.sortedWith(asOnTheRecord.thenBy(titles()) { it.title })

fun List<Track>.ofArtist(id: String): List<Track> = filter { it.artistId == id }

@Serializable data class SavedLibrary(val tracks: List<Track> = emptyList())

private const val PAGE = 500

data class MusicState(
    val tracks: List<Track> = emptyList(),
    val downloaded: Set<String> = emptySet(),
    val keepAll: Boolean = false,
    val keep: Set<String> = emptySet(),
    val downloading: Boolean = false,
    val stopped: Throwable? = null,
) {
    private val byId by lazy { tracks.associateBy { it.id } }

    val here: List<Track> by lazy { tracks.filter(::isHere) }

    val missing: List<Track> by lazy { tracks.filter { kept(it) && !isHere(it) }.distinctBy { it.fileId } }

    fun track(id: String): Track? = byId[id]

    fun kept(t: Track) = keepAll || t.id in keep

    fun isHere(t: Track) = t.fileId in downloaded

    val isStuck: Boolean
        get() = !downloading && stopped != null && (stopped.phoneIsFull || !stopped.maySucceedLater)

    fun wanted(): Set<String> = tracks.filter(::kept).mapTo(hashSetOf()) { it.fileId }
}

class MusicStore(private val context: Context, private val api: Api, private val account: Account, private val scope: CoroutineScope) {
    private val dir = File(context.filesDir, "music")
    private val filesDir = File(dir, "files")
    private val libraryFile = File(dir, "library.json")
    private val prefs = context.getSharedPreferences("music", Context.MODE_PRIVATE)

    private val _state = MutableStateFlow(MusicState())
    val state: StateFlow<MusicState> = _state.asStateFlow()

    private val loading = scope.async(Dispatchers.IO) { if (_state.value == MusicState()) _state.value = load() }

    suspend fun loaded() = loading.await()

    private fun readLibrary(): SavedLibrary? = runCatching { wire.decodeFromString<SavedLibrary>(libraryFile.readText()) }.getOrNull()

    private fun load(): MusicState =
        MusicState(
            tracks = readLibrary()?.tracks.orEmpty(),
            downloaded = scan(),
            keepAll = prefs.getBoolean("keep_all", false),
            keep = prefs.getStringSet("keep", null).orEmpty().toSet(),
        )

    private fun scan(): Set<String> =
        filesDir.listFiles()?.filter { it.isFile && !it.name.endsWith(PART) }?.map { it.name }?.toSet() ?: emptySet()

    fun bytes(): Long = filesDir.listFiles()?.filter { it.isFile && !it.name.endsWith(PART) }?.sumOf { it.length() } ?: 0L

    fun localFile(fileId: String): File = File(filesDir, fileId)

    fun track(id: String): Track? = _state.value.track(id)

    private class Order(val of: List<Track>, val by: SongSort, val songs: List<Track>)

    @Volatile private var order: Order? = null

    fun sortedAlready(of: List<Track>, by: SongSort): List<Track>? =
        if (by == SongSort.Artist) of else order?.takeIf { it.of === of && it.by == by }?.songs

    suspend fun sorted(of: List<Track>, by: SongSort): List<Track> =
        sortedAlready(of, by) ?: withContext(Dispatchers.Default) { of.sortedBy(by) }.also { order = Order(of, by, it) }

    private val refreshing = Mutex()

    suspend fun refresh(): List<Track> = account.run {
        loaded()
        refreshing.withLock {
            val first = api.listSongs(limit = PAGE)
            if (_state.value.tracks.isEmpty()) _state.update { it.copy(tracks = first.songs.map(::trackOf)) }
            val further = coroutineScope {
                (PAGE until first.total step PAGE).map { async { api.listSongs(limit = PAGE, offset = it).songs } }.awaitAll().flatten()
            }
            val list = (first.songs + further).distinctBy { it.id }.map(::trackOf)
            withContext(Dispatchers.IO) {
                dir.mkdirs()
                val tmp = File(dir, "library.json.part")
                tmp.writeText(wire.encodeToString(SavedLibrary(list)))
                tmp.renameTo(libraryFile)
            }
            _state.update { it.copy(tracks = list) }
            list
        }
    }

    fun downloadMissing() {
        val now = _state.value
        if (now.missing.isNotEmpty() && !now.downloading) MusicDownloads.start(context)
    }

    private fun keep(change: (MusicState) -> MusicState) {
        scope.launch {
            loaded()
            val before = _state.value
            _state.update(change)
            val now = _state.value
            prefs.edit {
                putBoolean("keep_all", now.keepAll)
                putStringSet("keep", now.keep)
            }
            withContext(Dispatchers.IO) { drop(before.wanted() - now.wanted()) }
            downloadMissing()
        }
    }

    fun setKeepAll(on: Boolean) = keep { it.copy(keepAll = on) }

    fun setKept(tracks: List<Track>, on: Boolean) {
        val ids = tracks.map { it.id }.toSet()
        keep { it.copy(keep = if (on) it.keep + ids else it.keep - ids) }
    }

    fun downloading() = _state.update { it.copy(downloading = true) }

    fun downloaded(stopped: Throwable?) = _state.update { it.copy(downloading = false, stopped = stopped) }

    fun rescan() = _state.update { it.copy(downloaded = scan()) }

    fun wants(t: Track): Boolean = _state.value.kept(t)

    private fun drop(files: Set<String>) {
        if (files.isEmpty()) return
        files.forEach { localFile(it).delete() }
        rescan()
    }

    fun dropUnwanted() {
        val wanted = _state.value.wanted()
        drop(filesDir.listFiles().orEmpty().map { it.name }.filterTo(hashSetOf()) { it.removeSuffix(PART) !in wanted })
    }

    fun forget() {
        MusicDownloads.cancel(context)
        prefs.edit { clear() }
        dir.deleteRecursively()
        _state.value = MusicState()
    }

    companion object {
        fun trackOf(song: Song): Track =
            Track(
                id = song.id,
                title = song.title,
                artist = song.artist.orEmpty(),
                artistId = song.artistId.orEmpty(),
                album = song.album.orEmpty(),
                albumId = song.albumId.orEmpty(),
                trackNumber = song.trackNumber ?: 0,
                discNumber = song.discNumber ?: 0,
                duration = song.duration,
                fileId = song.fileId,
                cover =
                    song.poster?.let { Paths.getCover(it.s) }
                        ?: song.posterUrl
                        ?: if (song.thumb) Paths.getFileThumb(song.fileId, song.version.toString()) else "",
                plays = song.plays,
            )
    }
}
