package app.arza.ui

import android.view.TextureView
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.VideoSize
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import app.arza.arza
import app.arza.data.Connection
import kotlinx.coroutines.delay

private const val OFTEN = 250L

@Stable
class FilePlayer(val exo: ExoPlayer) {
    var playing by mutableStateOf(false)
    var waiting by mutableStateOf(false)
    var at by mutableLongStateOf(0L)
    var length by mutableLongStateOf(0L)
    var shape by mutableFloatStateOf(0f)
    var drawn by mutableStateOf(false)
    var problem by mutableStateOf<String?>(null)

    fun look() {
        playing = !Util.shouldShowPlayButton(exo)
        waiting = exo.playbackState == Player.STATE_BUFFERING
        at = exo.currentPosition.coerceAtLeast(0L)
        length = exo.duration.takeIf { it != C.TIME_UNSET && it > 0 } ?: length
    }

    fun toggle() {
        problem = null
        Util.handlePlayPauseButtonAction(exo)
    }

    fun drawOn(surface: TextureView) {
        drawn = false
        exo.setVideoTextureView(surface)
    }
}

@androidx.annotation.OptIn(UnstableApi::class)
@Composable
fun rememberFilePlayer(address: String, sound: Boolean, starts: Boolean = false): FilePlayer {
    val context = LocalContext.current
    val app = context.arza
    val player =
        remember(address) {
            val sources = DefaultDataSource.Factory(context, OkHttpDataSource.Factory(app.api.httpClient))
            val exo =
                ExoPlayer.Builder(context)
                    .setMediaSourceFactory(DefaultMediaSourceFactory(sources))
                    .setAudioAttributes(
                        AudioAttributes.Builder()
                            .setUsage(C.USAGE_MEDIA)
                            .setContentType(if (sound) C.AUDIO_CONTENT_TYPE_MUSIC else C.AUDIO_CONTENT_TYPE_MOVIE)
                            .build(),
                        true,
                    )
                    .setHandleAudioBecomingNoisy(true)
                    .build()
            FilePlayer(exo).also { own ->
                exo.addListener(
                    object : Player.Listener {
                        override fun onEvents(player: Player, events: Player.Events) = own.look()

                        override fun onRenderedFirstFrame() {
                            own.drawn = true
                        }

                        override fun onVideoSizeChanged(videoSize: VideoSize) {
                            if (videoSize.height > 0) own.shape = videoSize.width * videoSize.pixelWidthHeightRatio / videoSize.height
                        }

                        override fun onPlayerError(error: PlaybackException) {
                            own.problem = if (Connection.online.value) "It can't be played on this phone." else "There's no connection."
                        }
                    }
                )
                exo.setMediaItem(MediaItem.fromUri(address))
                exo.playWhenReady = starts
                if (starts) exo.prepare()
            }
        }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(player, lifecycle) {
        val watcher = LifecycleEventObserver { _, event -> if (event == Lifecycle.Event.ON_STOP) player.exo.pause() }
        lifecycle.addObserver(watcher)
        onDispose {
            lifecycle.removeObserver(watcher)
            player.exo.release()
        }
    }
    LaunchedEffect(player, player.playing) {
        while (player.playing) {
            delay(OFTEN)
            player.look()
        }
    }
    return player
}

@Composable
fun PlayingRow(player: FilePlayer, length: Double?, ink: Color, quiet: Color, modifier: Modifier = Modifier) {
    val whole = player.length.takeIf { it > 0 } ?: ((length ?: 0.0) * 1000).toLong()
    Row(modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        IconButton(player::toggle) {
            Icon(
                if (player.playing) Lucide.PauseFilled else Lucide.PlayFilled,
                if (player.playing) "Pause" else "Play",
                tint = ink,
                modifier = Modifier.size(24.dp),
            )
        }
        val small = MaterialTheme.typography.labelMedium
        SeekLine(player.at, whole, ink, quiet, "Place in it", Modifier.weight(1f).padding(horizontal = 6.dp)) {
            player.exo.seekTo(it)
            player.look()
        }
        Text(
            "${formatDurationMs(player.at)} / ${formatDurationMs(whole)}",
            style = small,
            color = quiet,
            modifier = Modifier.padding(horizontal = 6.dp),
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SeekLine(at: Long, length: Long, ink: Color, track: Color, label: String, modifier: Modifier = Modifier, onSeek: (Long) -> Unit) {
    var held by remember(length) { mutableStateOf<Float?>(null) }
    val part = held ?: if (length > 0) (at.toFloat() / length).coerceIn(0f, 1f) else 0f
    Slider(
        value = part,
        onValueChange = { held = it },
        onValueChangeFinished = {
            held?.let { onSeek((it * length).toLong()) }
            held = null
        },
        thumb = { Box(Modifier.size(16.dp).clip(CircleShape).background(ink)) },
        track = {
            Box(Modifier.fillMaxWidth().height(4.dp).clip(CircleShape).background(track.copy(alpha = 0.35f))) {
                Box(Modifier.fillMaxWidth(part).height(4.dp).background(ink))
            }
        },
        modifier =
            modifier.height(40.dp).semantics {
                contentDescription = label
                stateDescription = "${formatDurationMs((part * length).toLong())} of ${formatDurationMs(length)}"
            },
    )
}

@Composable
fun VideoSurface(player: FilePlayer, modifier: Modifier = Modifier) {
    val view = LocalView.current
    DisposableEffect(view, player.playing) {
        view.keepScreenOn = player.playing
        onDispose { view.keepScreenOn = false }
    }
    key(player) {
        AndroidView({ context -> TextureView(context).also(player::drawOn) }, modifier, onRelease = player.exo::clearVideoTextureView)
    }
}
