package app.arza.music

import android.content.ComponentName
import android.content.Context
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import app.arza.data.Api
import com.google.common.util.concurrent.MoreExecutors
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

data class NowPlaying(
    val id: String,
    val title: String,
    val artist: String,
    val playing: Boolean,
    val hasNext: Boolean,
    val hasPrevious: Boolean,
)

class Music(context: Context, api: Api) {
    val store = MusicStore(context, api)
    val player = MusicPlayer(context)
}

@androidx.annotation.OptIn(UnstableApi::class)
class MusicPlayer(private val context: Context) {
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
                    }
                )
                run?.invoke(c)
                refresh()
            },
            MoreExecutors.directExecutor(),
        )
    }

    private fun refresh() {
        val c = controller ?: return
        val item = c.currentMediaItem
        if (item == null) {
            _now.value = null
            return
        }
        val m = item.mediaMetadata
        _now.value =
            NowPlaying(
                id = item.mediaId,
                title = m.title?.toString().orEmpty(),
                artist = m.artist?.toString().orEmpty(),
                playing = !Util.shouldShowPlayButton(c),
                hasNext = c.hasNextMediaItem(),
                hasPrevious = c.hasPreviousMediaItem(),
            )
    }

    fun play(tracks: List<Track>, start: String? = null, parent: String? = null) {
        if (tracks.isEmpty()) return
        val picked = start?.let { id -> tracks.firstOrNull { it.id == id } }
        val list = if (parent != null && picked != null) listOf(picked) else tracks
        val items = list.map { MusicMedia.request(it, parent) }
        val at = picked?.let { list.indexOf(it) }?.coerceAtLeast(0) ?: 0
        connect { c ->
            c.setMediaItems(items, at, 0)
            c.prepare()
            c.play()
        }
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
