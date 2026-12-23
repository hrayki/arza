package app.arza.music

import android.app.PendingIntent
import android.content.Intent
import android.net.Uri
import android.os.SystemClock
import androidx.compose.runtime.key
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSourceBitmapLoader
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.session.CacheBitmapLoader
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import androidx.media3.session.SessionError
import app.arza.MainActivity
import app.arza.arza
import app.arza.data.Connection
import app.arza.data.RecordListenRequest
import app.arza.ui.Place
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.SettableFuture
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

private const val MOST_FAILED = 3

@UnstableApi
class PlaybackService : MediaLibraryService() {
    private var session: MediaLibrarySession? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var scrobbleJob: Job? = null
    private var trackedId: String? = null
    private var playedMs: Long = 0L
    private var lastTickAt: Long = 0L
    private var recordedForCurrent = false
    private val failed = mutableListOf<Int>()

    override fun onCreate() {
        super.onCreate()
        val sources = DefaultDataSource.Factory(this, OkHttpDataSource.Factory(arza.api.httpClient))
        val store = arza.music.store
        val here =
            ResolvingDataSource.Factory(sources) { asked ->
                val kept = asked.key?.let(store::localFile)?.takeIf { it.isFile }
                if (kept == null) asked else asked.withUri(Uri.fromFile(kept))
            }
        val player =
            ExoPlayer.Builder(this)
                .setMediaSourceFactory(DefaultMediaSourceFactory(here))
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

                override fun onPlayerError(error: PlaybackException) = goOnAfter(player, error)

                override fun onIsPlayingChanged(isPlaying: Boolean) {
                    if (isPlaying) failed.clear()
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
        val pictures = CacheBitmapLoader(DataSourceBitmapLoader.Builder(this).setDataSourceFactory(sources).build())
        session =
            MediaLibrarySession.Builder(this, QueuePlayer(player), Library()).setSessionActivity(open).setBitmapLoader(pictures).build()
    }

    private fun isHere(player: Player, index: Int): Boolean {
        val store = arza.music.store
        return store.track(player.getMediaItemAt(index).mediaId)?.let { store.localFile(it.fileId).isFile } == true
    }

    private fun goOnAfter(player: ExoPlayer, error: PlaybackException) {
        val title = player.mediaMetadata.title?.toString().orEmpty().ifBlank { "Untitled" }
        failed += player.currentMediaItemIndex
        val ahead = player.currentTimeline.after(player.currentMediaItemIndex, player.shuffleModeEnabled)
        val next =
            if (Connection.online.value && Connection.reached.value) player.nextMediaItemIndex.takeIf { it != C.INDEX_UNSET }
            else ahead.firstOrNull { isHere(player, it) }

        fun play(index: Int) {
            player.seekToDefaultPosition(index)
            player.prepare()
            player.play()
        }
        if (player.playWhenReady && next != null && failed.size < MOST_FAILED) {
            arza.notify("“$title” can't be loaded. Playing the next one.")
            return play(next)
        }
        player.pause()
        val first = failed.first()
        val many = failed.size
        failed.clear()
        arza.notify(if (many > 1) "$many songs in a row can't be loaded" else "“$title” can't be loaded: ${whyNot(error)}", "Try again") {
            if (first < player.mediaItemCount) play(first)
        }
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
        return MusicMedia.playable(t, arza.api, item.requestMetadata.extras?.getString(MusicMedia.PARENT), MusicMedia.isPicked(item))
    }

    private fun <T : Any> once(answer: () -> T): ListenableFuture<T> {
        val given = SettableFuture.create<T>()
        scope.launch {
            arza.music.store.loaded()
            given.set(answer())
        }
        return given
    }

    private fun songsOf(parent: String): List<Track> =
        arza.music.player.given?.takeIf { it.name == parent }?.tracks ?: MusicMedia.tracksOf(parent, tracks)

    private inner class Library : MediaLibrarySession.Callback {
        override fun onAddMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
        ): ListenableFuture<MutableList<MediaItem>> = once { mediaItems.mapNotNull(::resolve).toMutableList() }

        override fun onSetMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
            startIndex: Int,
            startPositionMs: Long,
        ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> = once {
            val picked = mediaItems.singleOrNull()
            val parent = picked?.requestMetadata?.extras?.getString(MusicMedia.PARENT)
            val list = parent?.let(::songsOf).orEmpty()
            if (picked == null || list.size < 2) {
                val resolved = mediaItems.mapNotNull(::resolve)
                val at = if (startIndex == C.INDEX_UNSET) 0 else startIndex.coerceIn(0, (resolved.size - 1).coerceAtLeast(0))
                return@once MediaSession.MediaItemsWithStartPosition(resolved, at, startPositionMs)
            }
            val items = list.map { MusicMedia.playable(it, arza.api, parent) }
            val at = list.indexOfFirst { it.id == picked.mediaId }.coerceAtLeast(0)
            MediaSession.MediaItemsWithStartPosition(items, at, startPositionMs)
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
        ): ListenableFuture<LibraryResult<MediaItem>> = once {
            val t = arza.music.store.track(mediaId)
            if (t == null) LibraryResult.ofError(SessionError.ERROR_BAD_VALUE)
            else LibraryResult.ofItem(MusicMedia.request(t, null, arza.api), null)
        }

        override fun onGetChildren(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            parentId: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> = once {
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
            LibraryResult.ofItemList(ImmutableList.copyOf(slice), params)
        }
    }
}
