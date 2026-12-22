package app.arza.music

import android.app.PendingIntent
import android.content.Intent
import android.os.SystemClock
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import androidx.media3.session.SessionError
import app.arza.MainActivity
import app.arza.arza
import app.arza.data.RecordListenRequest
import app.arza.ui.Place
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

@UnstableApi
class PlaybackService : MediaLibraryService() {
    private var session: MediaLibrarySession? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var scrobbleJob: Job? = null
    private var trackedId: String? = null
    private var playedMs: Long = 0L
    private var lastTickAt: Long = 0L
    private var recordedForCurrent = false

    override fun onCreate() {
        super.onCreate()
        val http = OkHttpDataSource.Factory(arza.api.httpClient)
        val player =
            ExoPlayer.Builder(this)
                .setMediaSourceFactory(DefaultMediaSourceFactory(DefaultDataSource.Factory(this, http)))
                .setAudioAttributes(
                    AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MUSIC).build(),
                    true,
                )
                .setHandleAudioBecomingNoisy(true)
                .setWakeMode(C.WAKE_MODE_NETWORK)
                .build()
        player.addListener(
            object : Player.Listener {
                override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
                    resetScrobble(mediaItem?.mediaId)
                }

                override fun onIsPlayingChanged(isPlaying: Boolean) {
                    val id = player.currentMediaItem?.mediaId
                    if (id != trackedId) resetScrobble(id)
                    if (isPlaying) {
                        lastTickAt = SystemClock.elapsedRealtime()
                        startTicker(player)
                    } else {
                        accumulate()
                        scrobbleJob?.cancel()
                    }
                }
            }
        )
        val open =
            PendingIntent.getActivity(
                this,
                0,
                Intent(this, MainActivity::class.java).putExtra(MainActivity.OPEN, Place.Music.name),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
        session = MediaLibrarySession.Builder(this, player, Library()).setSessionActivity(open).build()
    }

    private fun resetScrobble(id: String?) {
        trackedId = id
        playedMs = 0L
        lastTickAt = SystemClock.elapsedRealtime()
        recordedForCurrent = false
    }

    private fun accumulate() {
        if (lastTickAt > 0L) {
            val now = SystemClock.elapsedRealtime()
            playedMs += (now - lastTickAt).coerceAtLeast(0L)
            lastTickAt = now
        }
    }

    private fun startTicker(player: ExoPlayer) {
        scrobbleJob?.cancel()
        scrobbleJob = scope.launch {
            while (isActive && player.isPlaying) {
                delay(2_000)
                accumulate()
                val id = trackedId
                if (id != null && !recordedForCurrent) {
                    val durMs = player.duration.takeIf { it != C.TIME_UNSET && it > 0 } ?: 60_000L
                    val threshold = minOf(30_000L, (durMs * 0.5).toLong().coerceAtLeast(5_000L))
                    if (playedMs >= threshold) {
                        recordedForCurrent = true
                        val sec = (durMs / 1000.0).coerceAtLeast(playedMs / 1000.0)
                        scope.launch(Dispatchers.IO) {
                            runCatching { arza.api.recordListen(RecordListenRequest(trackId = id, durationS = sec)) }
                        }
                    }
                }
            }
        }
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? = session

    override fun onTaskRemoved(rootIntent: Intent?) {
        val p = session?.player
        if (p == null || !p.playWhenReady || p.mediaItemCount == 0) stopSelf()
    }

    override fun onDestroy() {
        scrobbleJob?.cancel()
        scope.cancel()
        session?.run {
            player.release()
            release()
        }
        session = null
        super.onDestroy()
    }

    private val tracks: List<Track>
        get() = arza.music.store.state.value.tracks

    private fun resolve(item: MediaItem): MediaItem? {
        val t = arza.music.store.track(item.mediaId) ?: return null
        return MusicMedia.playable(t, arza.music.store, arza.api, item.requestMetadata.extras?.getString(MusicMedia.PARENT))
    }

    private inner class Library : MediaLibrarySession.Callback {
        override fun onAddMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
        ): ListenableFuture<MutableList<MediaItem>> = Futures.immediateFuture(mediaItems.mapNotNull(::resolve).toMutableList())

        override fun onSetMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
            startIndex: Int,
            startPositionMs: Long,
        ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> {
            val picked = mediaItems.singleOrNull()
            val parent = picked?.requestMetadata?.extras?.getString(MusicMedia.PARENT)
            val list = parent?.let { MusicMedia.tracksOf(it, tracks) }.orEmpty()
            if (picked == null || list.size < 2) {
                val resolved = mediaItems.mapNotNull(::resolve)
                val at = if (startIndex == C.INDEX_UNSET) 0 else startIndex.coerceIn(0, (resolved.size - 1).coerceAtLeast(0))
                return Futures.immediateFuture(MediaSession.MediaItemsWithStartPosition(resolved, at, startPositionMs))
            }
            val items = list.map { MusicMedia.playable(it, arza.music.store, arza.api, parent) }
            val at = list.indexOfFirst { it.id == picked.mediaId }.coerceAtLeast(0)
            return Futures.immediateFuture(MediaSession.MediaItemsWithStartPosition(items, at, startPositionMs))
        }

        override fun onGetLibraryRoot(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<MediaItem>> =
            Futures.immediateFuture(LibraryResult.ofItem(MusicMedia.folder(MusicMedia.ROOT, "Music"), params))

        override fun onGetItem(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            mediaId: String,
        ): ListenableFuture<LibraryResult<MediaItem>> {
            val t = arza.music.store.track(mediaId)
            return Futures.immediateFuture(
                if (t == null) LibraryResult.ofError(SessionError.ERROR_BAD_VALUE)
                else LibraryResult.ofItem(MusicMedia.request(t, null, arza.api), null)
            )
        }

        override fun onGetChildren(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            parentId: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> {
            val all = tracks
            val items =
                when (parentId) {
                    MusicMedia.ROOT ->
                        listOf(
                            MusicMedia.folder(MusicMedia.ALBUMS, "Albums"),
                            MusicMedia.folder(MusicMedia.ARTISTS, "Artists"),
                            MusicMedia.folder(MusicMedia.SONGS, "Songs"),
                        )
                    MusicMedia.ALBUMS ->
                        all.filter { it.albumId.isNotBlank() }
                            .distinctBy { it.albumId }
                            .sortedBy { it.album.lowercase() }
                            .map { MusicMedia.folder("album:${it.albumId}", it.album.ifBlank { "Album" }, it.artist.ifBlank { null }) }
                    MusicMedia.ARTISTS ->
                        all.filter { it.artistId.isNotBlank() }
                            .distinctBy { it.artistId }
                            .sortedBy { it.artist.lowercase() }
                            .map { MusicMedia.folder("artist:${it.artistId}", it.artist.ifBlank { "Artist" }) }
                    else -> MusicMedia.tracksOf(parentId, all).map { MusicMedia.request(it, parentId, arza.api) }
                }
            val from = (page * pageSize).coerceAtLeast(0)
            val slice = if (pageSize <= 0 || pageSize == Int.MAX_VALUE) items else items.drop(from).take(pageSize)
            return Futures.immediateFuture(LibraryResult.ofItemList(ImmutableList.copyOf(slice), params))
        }
    }
}
