package app.arza.music

import androidx.media3.common.C
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer

fun Timeline.after(index: Int, shuffled: Boolean): Sequence<Int> =
    generateSequence(index) { getNextWindowIndex(it, Player.REPEAT_MODE_OFF, shuffled).takeIf { next -> next != C.INDEX_UNSET } }.drop(1)

@UnstableApi
class QueuePlayer(private val exo: ExoPlayer) : ForwardingPlayer(exo) {
    private fun picked() = List(exo.mediaItemCount) { MusicMedia.isPicked(exo.getMediaItemAt(it)) }

    private fun order(): List<Int> {
        val songs = exo.currentTimeline
        if (songs.isEmpty) return emptyList()
        val first = songs.getFirstWindowIndex(exo.shuffleModeEnabled)
        return listOf(first) + songs.after(first, exo.shuffleModeEnabled)
    }

    override fun setShuffleModeEnabled(shuffleModeEnabled: Boolean) {
        if (shuffleModeEnabled == exo.shuffleModeEnabled) return
        if (exo.mediaItemCount > 0) {
            played(order(), exo.currentMediaItemIndex, picked()).sortedDescending().forEach(exo::removeMediaItem)
            if (shuffleModeEnabled) exo.setShuffleOrder(Mixed(shuffledFrom(exo.currentMediaItemIndex, picked())))
            else {
                val at = exo.currentMediaItemIndex
                val behind = waiting(order(), at, picked())
                exo.shuffleModeEnabled = false
                moves(at, behind, exo.mediaItemCount).forEach { (from, to) -> exo.moveMediaItem(from, to) }
            }
        }
        exo.shuffleModeEnabled = shuffleModeEnabled
    }
}
