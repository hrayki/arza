package app.arza.music

import android.os.Bundle
import androidx.annotation.OptIn
import androidx.core.net.toUri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.util.UnstableApi
import app.arza.data.Api

object MusicMedia {
    const val ROOT = "root"
    const val ALBUMS = "albums"
    const val ARTISTS = "artists"
    const val SONGS = "songs"
    const val PARENT = "parent"
    private const val PICKED = "picked"

    fun isPicked(item: MediaItem): Boolean = item.requestMetadata.extras?.getBoolean(PICKED) == true

    fun metadata(t: Track, api: Api? = null): MediaMetadata =
        MediaMetadata.Builder()
            .setTitle(t.title)
            .setArtist(t.artist.ifBlank { null })
            .setAlbumTitle(t.album.ifBlank { null })
            .setTrackNumber(t.trackNumber.takeIf { it > 0 })
            .setDiscNumber(t.discNumber.takeIf { it > 0 })
            .setDurationMs((t.duration * 1000).toLong().takeIf { it > 0 })
            .apply { if (api != null && t.cover.isNotBlank()) setArtworkUri(api.url(t.cover).toUri()) }
            .setIsPlayable(true)
            .setIsBrowsable(false)
            .setMediaType(MediaMetadata.MEDIA_TYPE_MUSIC)
            .build()

    fun request(t: Track, parent: String?, api: Api? = null, picked: Boolean = false): MediaItem =
        MediaItem.Builder()
            .setMediaId(t.id)
            .setMediaMetadata(metadata(t, api))
            .setRequestMetadata(
                MediaItem.RequestMetadata.Builder()
                    .setExtras(
                        Bundle().apply {
                            parent?.let { putString(PARENT, it) }
                            if (picked) putBoolean(PICKED, true)
                        }
                    )
                    .build()
            )
            .build()

    @OptIn(UnstableApi::class)
    fun playable(t: Track, api: Api, parent: String? = null, picked: Boolean = false): MediaItem =
        request(t, parent, api, picked).buildUpon().setUri(api.contentUrl(t.fileId)).setCustomCacheKey(t.fileId).build()

    fun folder(id: String, title: String, subtitle: String? = null): MediaItem =
        MediaItem.Builder()
            .setMediaId(id)
            .setMediaMetadata(
                MediaMetadata.Builder()
                    .setTitle(title)
                    .setSubtitle(subtitle)
                    .setIsBrowsable(true)
                    .setIsPlayable(false)
                    .setMediaType(MediaMetadata.MEDIA_TYPE_FOLDER_MIXED)
                    .build()
            )
            .build()

    fun tracksOf(parent: String, all: List<Track>): List<Track> =
        when {
            parent == SONGS -> all
            parent.startsWith("album:") -> all.filter { it.albumId == parent.removePrefix("album:") }
            parent.startsWith("artist:") -> all.filter { it.artistId == parent.removePrefix("artist:") }
            else -> emptyList()
        }
}
