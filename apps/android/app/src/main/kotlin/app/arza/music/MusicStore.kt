package app.arza.music

import android.content.Context
import androidx.core.content.edit
import app.arza.data.Api
import app.arza.data.EntitySummary
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.intOrNull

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
    val year: Int = 0,
    @SerialName("file_id") val fileId: String = "",
    val cover: String = "",
)

@Serializable data class SavedLibrary(val server: String = "", val tracks: List<Track> = emptyList())

data class MusicState(
    val tracks: List<Track> = emptyList(),
    val downloaded: Set<String> = emptySet(),
    val keepAll: Boolean = false,
    val keep: Set<String> = emptySet(),
    val downloading: Boolean = false,
) {
    fun kept(t: Track) = keepAll || t.id in keep

    fun isOffline(t: Track) = t.fileId in downloaded
}

class MusicStore(private val context: Context, private val api: Api) {
    private val dir = File(context.filesDir, "music")
    private val filesDir = File(dir, "files")
    private val libraryFile = File(dir, "library.json")
    private val prefs = context.getSharedPreferences("music", Context.MODE_PRIVATE)

    private val _state = MutableStateFlow(load())
    val state: StateFlow<MusicState> = _state.asStateFlow()

    val server: String
        get() = readLibrary()?.server.orEmpty()

    private fun readLibrary(): SavedLibrary? = runCatching { api.json.decodeFromString<SavedLibrary>(libraryFile.readText()) }.getOrNull()

    private fun load(): MusicState =
        MusicState(
            tracks = readLibrary()?.tracks.orEmpty(),
            downloaded = scan(),
            keepAll = prefs.getBoolean("keep_all", false),
            keep = prefs.getStringSet("keep", emptySet())!!.toSet(),
        )

    private fun scan(): Set<String> =
        filesDir.listFiles()?.filter { it.isFile && !it.name.endsWith(".part") }?.map { it.name }?.toSet() ?: emptySet()

    fun offlineBytes(): Long = filesDir.listFiles()?.filter { it.isFile && !it.name.endsWith(".part") }?.sumOf { it.length() } ?: 0L

    fun localFile(fileId: String): File = File(filesDir, fileId)

    fun track(id: String): Track? = _state.value.tracks.firstOrNull { it.id == id }

    private val refreshing = Mutex()

    suspend fun refresh(): List<Track> = refreshing.withLock {
        val server = api.url("")
        val tracks = api.listAll("track")
        val albums = api.listAll("album")
        val artists = api.listAll("artist")
        val names = (albums + artists).associate { it.id to it.title }
        val albumCovers = albums.mapNotNull { a -> extractThumb(a.metadata)?.let { a.id to it } }.toMap()
        val list = tracks.map { fromEntity(it, names, albumCovers) }.filter { it.fileId.isNotBlank() }.sortedWith(order)
        withContext(Dispatchers.IO) {
            dir.mkdirs()
            val tmp = File(dir, "library.json.part")
            tmp.writeText(api.json.encodeToString(SavedLibrary(server, list)))
            tmp.renameTo(libraryFile)
        }
        _state.update { it.copy(tracks = list) }
        list
    }

    fun downloadMissing() {
        if (wanted().any { !localFile(it.fileId).isFile }) MusicDownloads.start(context)
    }

    fun setKeepAll(on: Boolean) {
        prefs.edit { putBoolean("keep_all", on) }
        _state.update { it.copy(keepAll = on) }
        MusicDownloads.start(context)
    }

    fun setKept(track: Track, on: Boolean) {
        val next = if (on) _state.value.keep + track.id else _state.value.keep - track.id
        prefs.edit { putStringSet("keep", next) }
        _state.update { it.copy(keep = next) }
        MusicDownloads.start(context)
    }

    fun setKeptMany(tracks: List<Track>, on: Boolean) {
        val ids = tracks.map { it.id }.toSet()
        val next = if (on) _state.value.keep + ids else _state.value.keep - ids
        prefs.edit { putStringSet("keep", next) }
        _state.update { it.copy(keep = next) }
        MusicDownloads.start(context)
    }

    fun setDownloading(on: Boolean) = _state.update { it.copy(downloading = on) }

    fun rescan() = _state.update { it.copy(downloaded = scan()) }

    fun wanted(): List<Track> = _state.value.let { s -> s.tracks.filter { s.kept(it) } }

    fun dropUnwanted() {
        val keepFiles = wanted().map { it.fileId }.toSet()
        filesDir.listFiles()?.forEach { f -> if (f.name.removeSuffix(".part") !in keepFiles) f.delete() }
        rescan()
    }

    fun clear() {
        MusicDownloads.cancel(context)
        prefs.edit { clear() }
        dir.deleteRecursively()
        _state.value = MusicState()
    }

    companion object {
        private val order =
            compareBy<Track>(
                { it.artist.lowercase() },
                { it.album.lowercase() },
                { it.discNumber },
                { it.trackNumber },
                { it.title.lowercase() },
            )

        private fun extractThumb(metadata: JsonObject): String? {
            val poster = metadata["poster"]
            if (poster is JsonObject) {
                val s = (poster["s"] as? JsonPrimitive)?.contentOrNull ?: (poster["l"] as? JsonPrimitive)?.contentOrNull
                if (!s.isNullOrBlank()) return "/media/$s"
            }
            if (poster is JsonPrimitive && !poster.contentOrNull.isNullOrBlank()) {
                val src = poster.contentOrNull!!
                val cache = metadata["poster_cache"] as? JsonObject
                if (cache != null && (cache["src"] as? JsonPrimitive)?.contentOrNull == src) {
                    val cached = (cache["s"] as? JsonPrimitive)?.contentOrNull ?: (cache["l"] as? JsonPrimitive)?.contentOrNull
                    if (!cached.isNullOrBlank()) return cached
                }
                return src
            }
            return (metadata["poster_url"] as? JsonPrimitive)?.contentOrNull?.takeIf { it.isNotBlank() }
        }

        fun fromEntity(e: EntitySummary, names: Map<String, String>, albumCovers: Map<String, String> = emptyMap()): Track {
            fun str(k: String) = (e.properties[k] as? JsonPrimitive)?.contentOrNull.orEmpty()
            val artistId = str("artist")
            val albumId = str("album")
            val fileId = str("file")
            val trackThumb = (e.metadata["thumb"] as? JsonPrimitive)?.contentOrNull
            val cover =
                albumCovers[albumId] ?: if (fileId.isNotBlank() && !trackThumb.isNullOrBlank()) "/api/v1/files/$fileId/thumb" else ""
            return Track(
                id = e.id,
                title = e.title,
                artist = names[artistId].orEmpty(),
                artistId = artistId,
                album = names[albumId].orEmpty(),
                albumId = albumId,
                trackNumber = (e.properties["track_number"] as? JsonPrimitive)?.intOrNull ?: 0,
                discNumber = (e.properties["disc_number"] as? JsonPrimitive)?.intOrNull ?: 0,
                duration = (e.properties["duration"] as? JsonPrimitive)?.doubleOrNull ?: 0.0,
                year = (e.properties["year"] as? JsonPrimitive)?.intOrNull ?: 0,
                fileId = fileId,
                cover = cover,
            )
        }
    }
}
