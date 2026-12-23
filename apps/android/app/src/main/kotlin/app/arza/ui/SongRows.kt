package app.arza.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.Connection
import app.arza.music.MusicState
import app.arza.music.Track
import kotlin.math.roundToInt
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

class SongsNow(val music: MusicState, val song: String?, val playing: Boolean, val cut: Boolean)

private fun isCut() = !Connection.online.value || !Connection.reached.value

@Composable
fun rememberSongsNow(): SongsNow {
    val app = LocalContext.current.arza
    val music by app.music.store.state.collectAsState()
    val song by remember {
        app.music.player.now.map { it?.id to (it?.playing == true) }.distinctUntilChanged()
    }
        .collectAsState(null to false)
    val cut by remember {
        combine(Connection.online, Connection.reached) { online, reached -> !(online && reached) }
    }
        .collectAsState(isCut())
    return SongsNow(music, song.first, song.second, cut)
}

fun ArzaApp.play(tracks: List<Track>, from: Track? = null, shuffled: Boolean = false) {
    val music = this.music.store.state.value
    val ready = if (isCut()) tracks.filter { music.isHere(it) || it.id == from?.id } else tracks
    this.music.player.play(ready.ifEmpty { tracks }, from?.id, shuffled)
}

private fun plainLength(seconds: Double) = if (seconds > 0) formatDuration(seconds) else ""

private const val DAY = 24
private const val TWO_DAYS = 48
private const val HOUR = 60

fun lengthInWords(seconds: Double): String {
    val minutes = (seconds / HOUR).roundToInt()
    if (minutes < HOUR) return "$minutes min"
    val (hours, rest) = minutes / HOUR to minutes % HOUR
    if (hours >= TWO_DAYS) return "${(hours / DAY.toFloat()).roundToInt()} days"
    return if (rest > 0 && hours < 10) "$hours h $rest min" else "$hours h"
}

@Composable
fun PlayBoth(tracks: List<Track>, modifier: Modifier = Modifier, shuffles: Boolean = true) {
    val app = LocalContext.current.arza
    val pill = PaddingValues(horizontal = 18.dp, vertical = 8.dp)
    Row(modifier, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Button({ app.play(tracks) }, enabled = tracks.isNotEmpty(), shape = CircleShape, contentPadding = pill) {
            ButtonIcon(Lucide.PlayFilled)
            Text("Play")
        }
        if (shuffles)
            OutlinedButton(
                { app.play(tracks, shuffled = true) },
                enabled = tracks.isNotEmpty(),
                shape = CircleShape,
                colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.onBackground),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                contentPadding = pill,
            ) {
                ButtonIcon(Lucide.Shuffle)
                Text("Shuffle")
            }
    }
}

@Composable
fun KeepButton(tracks: List<Track>) {
    val app = LocalContext.current.arza
    val music by app.music.store.state.collectAsState()
    if (tracks.isEmpty() || music.keepAll) return
    val colors = LocalArzaColors.current
    val kept = tracks.all(music::kept)
    val coming = if (kept) tracks.count { !music.isHere(it) } else 0
    QuietButton({ app.music.store.setKept(tracks, !kept) }, color = if (kept) colors.verdigris else colors.mutedText) {
        ButtonIcon(Lucide.Smartphone)
        Text(
            when {
                !kept -> "Keep on this phone"
                coming > 0 && music.isStuck -> "${counted(coming)} not on this phone yet"
                coming > 0 -> "Coming to this phone, ${counted(coming)} to go"
                else -> "On this phone"
            }
        )
    }
}

@Composable
fun MenuScope.SongItems(track: Track, music: MusicState, home: String?, onShow: (Screen) -> Unit, onSheet: (Sheet) -> Unit) {
    val app = LocalContext.current.arza
    Item("Play next", Lucide.ListStart) {
        app.music.player.playNext(track)
        app.notify("“${track.title}” plays next")
    }
    Item("Add to a playlist", Lucide.ListPlus) { onSheet(Sheet.ToPlaylist(track.id)) }
    if (!music.keepAll) {
        val kept = music.kept(track)
        Item(if (kept) "Take off this phone" else "Keep on this phone", Lucide.Smartphone) { app.music.store.setKept(listOf(track), !kept) }
    }
    if (track.albumId.isNotEmpty() && track.albumId != home)
        Item("Go to the album", Lucide.Disc3) { onShow(Screen.MusicItem(track.albumId, track.id)) }
    if (track.artistId.isNotEmpty() && track.artistId != home)
        Item("Go to the artist", Lucide.MicVocal) { onShow(Screen.MusicItem(track.artistId)) }
}

@Composable
fun SongRow(
    track: Track,
    now: SongsNow,
    number: Int? = null,
    marked: Boolean = false,
    end: String = plainLength(track.duration),
    onPlay: (() -> Unit)?,
    menu: (@Composable MenuScope.() -> Unit)?,
) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val small = MaterialTheme.typography.bodySmall
    val on = now.song == track.id
    val here = now.music.isHere(track)
    val ink = if (on) colors.verdigris else MaterialTheme.colorScheme.onBackground
    Row(
        Modifier.fillMaxWidth().background(if (marked) colors.accent else Color.Transparent, RowShape).graphicsLayer {
            alpha = if (onPlay == null || now.cut && !here) 0.45f else 1f
        },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.weight(1f)
                .clip(RowShape)
                .clickable(enabled = onPlay != null, onClickLabel = if (on && now.playing) "pause" else "play") {
                    if (on) app.music.player.toggle() else onPlay?.invoke()
                }
                .heightIn(min = if (number == null) 60.dp else 52.dp)
                .padding(vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (number == null) SmallCover(app.api.url(track.cover), track.album.ifEmpty { track.title })
            else
                Text(
                    "$number",
                    style = small,
                    color = colors.mutedText,
                    textAlign = TextAlign.End,
                    modifier = Modifier.width(grown(22.dp)),
                )
            Column(Modifier.weight(1f)) {
                Text(
                    track.title.ifBlank { "Untitled" },
                    style = if (on) MaterialTheme.typography.titleSmall else MaterialTheme.typography.bodyMedium,
                    color = ink,
                    maxLines = nameLines(),
                    overflow = TextOverflow.Ellipsis,
                )
                if (number == null && track.by.isNotEmpty())
                    Text(track.by, style = small, color = colors.mutedText, maxLines = nameLines(), overflow = TextOverflow.Ellipsis)
            }
            if (here || now.music.kept(track))
                Icon(
                    Lucide.Smartphone,
                    if (here) "On this phone" else "Coming to this phone",
                    tint = if (here) colors.verdigris else colors.faint,
                    modifier = Modifier.size(14.dp),
                )
            if (end.isNotEmpty()) Text(end, style = small, color = colors.mutedText)
        }
        if (menu != null) MoreMenu("More for ${track.title}", Modifier.offset(x = 12.dp), items = menu)
    }
}

fun LazyListScope.songs(
    tracks: List<Track>,
    now: SongsNow,
    onShow: (Screen) -> Unit,
    onSheet: (Sheet) -> Unit,
    home: String? = null,
    marked: String? = null,
    numbered: Boolean = false,
    more: (@Composable MenuScope.(Track, Int) -> Unit)? = null,
) {
    itemsIndexed(tracks, key = { _, it -> "song ${it.id}" }, contentType = { _, _ -> "song" }) { at, track ->
        val app = LocalContext.current.arza
        SongRow(
            track,
            now,
            number = if (numbered) track.trackNumber.takeIf { it > 0 } ?: (at + 1) else null,
            marked = track.id == marked,
            onPlay = { app.play(tracks, track) },
        ) {
            SongItems(track, now.music, home, onShow, onSheet)
            more?.invoke(this, track, at)
        }
    }
}
