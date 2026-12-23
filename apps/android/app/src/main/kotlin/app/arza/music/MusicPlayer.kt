package app.arza.music

import android.content.ComponentName
import android.content.Context
import androidx.media3.common.C
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import app.arza.data.Account
import app.arza.data.Api
import com.google.common.util.concurrent.MoreExecutors
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

private const val AHEAD = 25

data class Ahead(val index: Int, val id: String, val title: String, val artist: String, val album: String, val cover: String)

data class NowPlaying(
    val id: String,
    val title: String,
    val artist: String,
    val album: String,
    val cover: String,
    val playing: Boolean,
    val hasNext: Boolean,
    val shuffled: Boolean,
    val repeats: Int,
    val next: List<Ahead>,
    val left: Int,
)

data class SongPlace(val at: Long = 0, val length: Long = 0) {
    val part: Float
        get() = if (length > 0) (at.toFloat() / length).coerceIn(0f, 1f) else 0f
}

class Given(val name: String, val tracks: List<Track>)

class Music(context: Context, api: Api, account: Account, scope: CoroutineScope) {
    val store = MusicStore(context, api, account, scope)
    val player = MusicPlayer(context, api)
    val listens = Listens(File(context.filesDir, "unsaved/plays"), account, scope, { SendListens.start(context) }) { api.recordListen(it) }
}

@androidx.annotation.OptIn(UnstableApi::class)
class MusicPlayer(private val context: Context, private val api: Api) {
    private var controller: MediaController? = null
    private var pending: ((MediaController) -> Unit)? = null
    private val _now = MutableStateFlow<NowPlaying?>(null)
    val now: StateFlow<NowPlaying?> = _now.asStateFlow()
    private val _place = MutableStateFlow(SongPlace())
    val place: StateFlow<SongPlace> = _place.asStateFlow()

    var given: Given? = null
        private set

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

    fun look() {
        val c = controller?.takeIf { it.isConnected } ?: return
        val length = c.duration.takeIf { it != C.TIME_UNSET && it > 0 } ?: c.mediaMetadata.durationMs ?: 0L
        _place.value = SongPlace(c.currentPosition.coerceAtLeast(0L), length)
    }

    private fun refresh() {
        val c = controller ?: return
        val item = c.currentMediaItem
        look()
        if (item == null) {
            _now.value = null
            return
        }
        val said = item.mediaMetadata
        val songs = c.currentTimeline
        val ahead = if (songs.isEmpty) emptyList() else songs.after(c.currentMediaItemIndex, c.shuffleModeEnabled).toList()
        _now.value =
            NowPlaying(
                id = item.mediaId,
                title = said.title?.toString().orEmpty(),
                artist = said.artist?.toString().orEmpty(),
                album = said.albumTitle?.toString().orEmpty(),
                cover = said.artworkUri?.toString().orEmpty(),
                playing = !Util.shouldShowPlayButton(c),
                hasNext = c.hasNextMediaItem(),
                shuffled = c.shuffleModeEnabled,
                repeats = c.repeatMode,
                next = ahead.take(AHEAD).map { aheadAt(c, it) },
                left = ahead.size,
            )
    }

    private fun aheadAt(c: MediaController, index: Int): Ahead {
        val item = c.getMediaItemAt(index)
        val said = item.mediaMetadata
        return Ahead(
            index,
            item.mediaId,
            said.title?.toString().orEmpty(),
            said.artist?.toString().orEmpty(),
            said.albumTitle?.toString().orEmpty(),
            said.artworkUri?.toString().orEmpty(),
        )
    }

    fun play(tracks: List<Track>, start: String? = null, shuffled: Boolean = false) {
        val first = (if (start != null) tracks.firstOrNull { it.id == start } else if (shuffled) tracks.random() else null)
        val from = first ?: tracks.firstOrNull() ?: return
        val list = Given("given ${System.nanoTime()}", tracks)
        given = list
        connect { c ->
            c.shuffleModeEnabled = false
            c.setMediaItem(MusicMedia.request(from, list.name, api))
            if (shuffled) c.shuffleModeEnabled = true
            c.prepare()
            c.play()
        }
    }

    fun playNext(track: Track) = connect { c ->
        if (c.currentMediaItem == null) play(listOf(track))
        else c.addMediaItem(c.currentMediaItemIndex + 1, MusicMedia.request(track, null, api, picked = true))
    }

    fun seekTo(place: Long) = connect {
        it.seekTo(place.coerceAtLeast(0L))
        look()
    }

    fun jump(index: Int) = connect {
        if (index !in 0 until it.mediaItemCount) return@connect
        it.seekToDefaultPosition(index)
        it.prepare()
        it.play()
    }

    fun shuffle() = connect { it.shuffleModeEnabled = !it.shuffleModeEnabled }

    fun repeat() = connect {
        it.repeatMode =
            when (it.repeatMode) {
                Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
                Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
                else -> Player.REPEAT_MODE_OFF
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
