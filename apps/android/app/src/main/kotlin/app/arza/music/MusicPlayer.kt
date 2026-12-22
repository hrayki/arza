package app.arza.music

import android.content.ComponentName
import android.content.Context
import androidx.media3.common.C
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import app.arza.arza
import app.arza.data.Account
import app.arza.data.Api
import app.arza.data.Connection
import com.google.common.util.concurrent.MoreExecutors
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

data class QueueEntry(
    val id: String,
    val title: String,
    val artist: String,
    val album: String,
    val coverUrl: String,
    val index: Int,
)

data class NowPlaying(
    val id: String,
    val title: String,
    val artist: String,
    val album: String,
    val coverUrl: String,
    val playing: Boolean,
    val hasNext: Boolean,
    val hasPrevious: Boolean,
    val durationMs: Long,
    val positionMs: Long,
    val shuffle: Boolean,
    val repeatMode: Int,
    val currentIndex: Int,
    val queue: List<QueueEntry>,
)

class Music(context: Context, api: Api, account: Account) {
    val store = MusicStore(context, api, account)
    val player = MusicPlayer(context, api)
}

@androidx.annotation.OptIn(UnstableApi::class)
class MusicPlayer(private val context: Context, private val api: Api) {
    private var controller: MediaController? = null
    private var pending: ((MediaController) -> Unit)? = null
    private val _now = MutableStateFlow<NowPlaying?>(null)
    val now: StateFlow<NowPlaying?> = _now.asStateFlow()

    private fun connect(then: (MediaController) -> Unit) {
        controller?.let {
            if (it.isConnected) return then(it)
            controller = null
        }
        val first = pending == null
        val before = pending
        pending = { c ->
            before?.invoke(c)
            then(c)
        }
        if (!first) return
        val token = SessionToken(context, ComponentName(context, PlaybackService::class.java))
        val future = MediaController.Builder(context, token).buildAsync()
        future.addListener(
            {
                val c = runCatching { future.get() }.getOrNull()
                val run = pending
                pending = null
                if (c == null) return@addListener
                controller = c
                c.addListener(
                    object : Player.Listener {
                        override fun onEvents(player: Player, events: Player.Events) = refresh()

                        override fun onPlayerError(error: PlaybackException) {
                            val title = c.mediaMetadata.title?.toString().orEmpty().ifBlank { "Untitled" }
                            context.arza.notify("“$title” couldn't be played: ${whyNot(error)}")
                        }
                    }
                )
                run?.invoke(c)
                refresh()
            },
            MoreExecutors.directExecutor(),
        )
    }

    private fun whyNot(error: PlaybackException): String =
        when (error.errorCode) {
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT ->
                if (Connection.online.value) "The server can't be reached" else "There's no connection"
            PlaybackException.ERROR_CODE_IO_BAD_HTTP_STATUS,
            PlaybackException.ERROR_CODE_IO_FILE_NOT_FOUND -> "The server doesn't have its file"
            else -> "This phone can't play its file"
        }

    fun pollPosition() {
        val c = controller ?: return
        if (!c.isConnected) return
        val cur = _now.value ?: return
        val pos = c.currentPosition.coerceAtLeast(0L)
        val dur = c.duration.takeIf { it != C.TIME_UNSET && it > 0 } ?: cur.durationMs
        if (pos != cur.positionMs || dur != cur.durationMs) {
            _now.value = cur.copy(positionMs = pos, durationMs = dur)
        }
    }

    private fun refresh() {
        val c = controller ?: return
        val item = c.currentMediaItem
        if (item == null) {
            _now.value = null
            return
        }
        val m = item.mediaMetadata
        val dur = c.duration.takeIf { it != C.TIME_UNSET && it > 0 } ?: m.durationMs?.takeIf { it > 0 } ?: 0L
        val queue =
            List(c.mediaItemCount) { idx ->
                val qi = c.getMediaItemAt(idx)
                val qm = qi.mediaMetadata
                QueueEntry(
                    id = qi.mediaId,
                    title = qm.title?.toString().orEmpty(),
                    artist = qm.artist?.toString().orEmpty(),
                    album = qm.albumTitle?.toString().orEmpty(),
                    coverUrl = qm.artworkUri?.toString().orEmpty(),
                    index = idx,
                )
            }
        _now.value =
            NowPlaying(
                id = item.mediaId,
                title = m.title?.toString().orEmpty(),
                artist = m.artist?.toString().orEmpty(),
                album = m.albumTitle?.toString().orEmpty(),
                coverUrl = m.artworkUri?.toString().orEmpty(),
                playing = !Util.shouldShowPlayButton(c),
                hasNext = c.hasNextMediaItem(),
                hasPrevious = c.hasPreviousMediaItem(),
                durationMs = dur,
                positionMs = c.currentPosition.coerceAtLeast(0L),
                shuffle = c.shuffleModeEnabled,
                repeatMode = c.repeatMode,
                currentIndex = c.currentMediaItemIndex,
                queue = queue,
            )
    }

    fun play(tracks: List<Track>, start: String? = null, parent: String? = null) {
        if (tracks.isEmpty()) return
        val picked = start?.let { id -> tracks.firstOrNull { it.id == id } }
        val list = if (parent != null && picked != null) listOf(picked) else tracks
        val items = list.map { MusicMedia.request(it, parent, api) }
        val at = picked?.let { list.indexOf(it) }?.coerceAtLeast(0) ?: 0
        connect { c ->
            c.shuffleModeEnabled = false
            c.setMediaItems(items, at, 0)
            c.prepare()
            c.play()
        }
    }

    fun playShuffled(tracks: List<Track>) {
        if (tracks.isEmpty()) return
        val shuffled = tracks.shuffled()
        val items = shuffled.map { MusicMedia.request(it, null, api) }
        connect { c ->
            c.shuffleModeEnabled = false
            c.setMediaItems(items, 0, 0)
            c.prepare()
            c.play()
        }
    }

    fun seekTo(positionMs: Long) = connect {
        it.seekTo(positionMs.coerceAtLeast(0L))
        refresh()
    }

    fun skipToIndex(index: Int) = connect {
        if (index in 0 until it.mediaItemCount) {
            it.seekToDefaultPosition(index)
            it.play()
        }
    }

    fun toggleShuffle() = connect {
        it.shuffleModeEnabled = !it.shuffleModeEnabled
        refresh()
    }

    fun cycleRepeat() = connect {
        it.repeatMode =
            when (it.repeatMode) {
                Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
                Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
                else -> Player.REPEAT_MODE_OFF
            }
        refresh()
    }

    fun toggle() = connect { Util.handlePlayPauseButtonAction(it) }

    fun next() = connect { it.seekToNextMediaItem() }

    fun previous() = connect { it.seekToPrevious() }

    fun attach() = connect { refresh() }

    fun stop() {
        val c = controller ?: return
        c.stop()
        c.clearMediaItems()
        refresh()
    }
}
