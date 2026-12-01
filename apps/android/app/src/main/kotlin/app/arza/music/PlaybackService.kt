package app.arza.music

import android.app.PendingIntent
import android.content.Intent
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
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
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture

@UnstableApi
class PlaybackService : MediaLibraryService() {
    private var session: MediaLibrarySession? = null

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
        val open =
            PendingIntent.getActivity(
                this,
                0,
                Intent(this, MainActivity::class.java).putExtra(MainActivity.OPEN, MainActivity.OPEN_MUSIC),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
        session = MediaLibrarySession.Builder(this, player, Library()).setSessionActivity(open).build()
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? = session

    override fun onTaskRemoved(rootIntent: Intent?) {
        val p = session?.player
        if (p == null || !p.playWhenReady || p.mediaItemCount == 0) stopSelf()
    }

    override fun onDestroy() {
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
                else LibraryResult.ofItem(MusicMedia.request(t, null), null)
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
                    else -> MusicMedia.tracksOf(parentId, all).map { MusicMedia.request(it, parentId) }
                }
            val from = (page * pageSize).coerceAtLeast(0)
            val slice = if (pageSize <= 0 || pageSize == Int.MAX_VALUE) items else items.drop(from).take(pageSize)
            return Futures.immediateFuture(LibraryResult.ofItemList(ImmutableList.copyOf(slice), params))
        }
    }
}
