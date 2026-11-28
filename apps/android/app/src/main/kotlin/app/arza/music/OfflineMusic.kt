package app.arza.music

import android.content.Context
import android.net.Uri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.exoplayer.ExoPlayer
import app.arza.data.Api
import app.arza.data.EntitySummary
import java.io.File
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

data class PlaybackState(
    val currentTrack: EntitySummary? = null,
    val isPlaying: Boolean = false,
    val downloadedIds: Set<String> = emptySet(),
    val syncing: Boolean = false,
)

class OfflineMusic(private val context: Context, private val api: Api) {
    private val dir = File(context.filesDir, "offline_music").apply { mkdirs() }
    val player: ExoPlayer by lazy { ExoPlayer.Builder(context).build() }

    private val _state = MutableStateFlow(PlaybackState(downloadedIds = scanLocal()))
    val state: StateFlow<PlaybackState> = _state.asStateFlow()

    private fun localFile(fileId: String): File = File(dir, "$fileId.audio")

    private fun scanLocal(): Set<String> =
        dir.listFiles()?.mapNotNull { f -> f.name.removeSuffix(".audio").takeIf { f.name.endsWith(".audio") } }?.toSet() ?: emptySet()

    fun isOffline(fileId: String): Boolean = localFile(fileId).exists()

    suspend fun downloadTrack(fileId: String) {
        val target = localFile(fileId)
        if (!target.exists()) {
            api.downloadTo("/api/v1/files/$fileId/content", target)
            _state.value = _state.value.copy(downloadedIds = scanLocal())
        }
    }

    suspend fun syncAll(tracks: List<EntitySummary>) {
        _state.value = _state.value.copy(syncing = true)
        try {
            for (t in tracks) {
                val fid = t.properties["file"]?.jsonPrimitive?.contentOrNull ?: continue
                runCatching { downloadTrack(fid) }
            }
        } finally {
            _state.value = _state.value.copy(syncing = false, downloadedIds = scanLocal())
        }
    }

    fun play(track: EntitySummary) {
        val fid = track.properties["file"]?.jsonPrimitive?.contentOrNull ?: return
        val local = localFile(fid)
        val uri = if (local.exists()) Uri.fromFile(local) else Uri.parse(api.url("/api/v1/files/$fid/content"))
        val item = MediaItem.Builder().setUri(uri).setMediaMetadata(MediaMetadata.Builder().setTitle(track.title).build()).build()
        player.setMediaItem(item)
        player.prepare()
        player.play()
        _state.value = _state.value.copy(currentTrack = track, isPlaying = true)
    }

    fun togglePlayPause() {
        if (player.isPlaying) {
            player.pause()
            _state.value = _state.value.copy(isPlaying = false)
        } else {
            player.play()
            _state.value = _state.value.copy(isPlaying = true)
        }
    }
}
