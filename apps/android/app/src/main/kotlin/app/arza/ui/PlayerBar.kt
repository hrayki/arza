package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.media3.common.Player
import app.arza.arza
import app.arza.music.NowPlaying
import app.arza.music.SongPlace
import kotlinx.coroutines.delay

private const val OFTEN = 500L

@Composable
private fun rememberPlace(playing: Boolean, song: String): SongPlace {
    val player = LocalContext.current.arza.music.player
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(playing, song, lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            player.look()
            while (playing) {
                delay(OFTEN)
                player.look()
            }
        }
    }
    val place by player.place.collectAsState()
    return place
}

@Composable
private fun PlayPause(playing: Boolean, tint: Color, size: Dp, onClick: () -> Unit) {
    IconButton(onClick) {
        Icon(
            if (playing) Lucide.PauseFilled else Lucide.PlayFilled,
            if (playing) "Pause" else "Play",
            tint = tint,
            modifier = Modifier.size(size),
        )
    }
}

@Composable
fun PlayerBar(onOpen: () -> Unit) {
    val player = LocalContext.current.arza.music.player
    val now = player.now.collectAsState().value ?: return
    val colors = LocalArzaColors.current
    Column(Modifier.background(colors.card)) {
        Progress(now)
        Row(Modifier.fillMaxWidth().padding(end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            Row(
                Modifier.weight(1f)
                    .clickable(onClickLabel = "open the player", onClick = onOpen)
                    .padding(start = PageMargin, top = 6.dp, bottom = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                SmallCover(now.cover, now.album.ifEmpty { now.title })
                Column(Modifier.weight(1f)) {
                    Text(now.title, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (now.artist.isNotEmpty())
                        Text(
                            now.artist,
                            style = MaterialTheme.typography.bodySmall,
                            color = colors.mutedText,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                }
            }
            PlayPause(now.playing, MaterialTheme.colorScheme.onBackground, 24.dp, player::toggle)
            BarIcon(Lucide.SkipForwardFilled, "Next", now.hasNext, MaterialTheme.colorScheme.onBackground, player::next)
        }
    }
}

@Composable
private fun Progress(now: NowPlaying) {
    val place = rememberPlace(now.playing, now.id)
    val colors = LocalArzaColors.current
    Box(Modifier.fillMaxWidth().height(2.dp).background(colors.border)) {
        Box(Modifier.fillMaxWidth(place.part).height(2.dp).background(colors.verdigris))
    }
}

@Composable
fun NowPlayingSheet(now: NowPlaying, onSheet: (Sheet) -> Unit, onShow: (Screen) -> Unit) {
    val app = LocalContext.current.arza
    val player = app.music.player
    val colors = LocalArzaColors.current
    val songs = rememberSongsNow()
    val track = songs.music.track(now.id)
    LazyColumn(contentPadding = PaddingValues(start = 24.dp, end = 24.dp, bottom = 32.dp)) {
        item(key = "song") {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                BoxWithConstraints(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                    val size =
                        minOf(maxWidth, 320.dp, with(LocalDensity.current) { LocalWindowInfo.current.containerSize.height.toDp() } * 0.4f)
                    Cover(now.cover, now.album.ifEmpty { now.title }, Modifier.width(size).shadow(10.dp, CardShape))
                }
                Row(Modifier.fillMaxWidth().padding(top = 18.dp), verticalAlignment = Alignment.CenterVertically) {
                    val home = track?.run { albumId.ifEmpty { artistId }.ifEmpty { id } }
                    Column(
                        Modifier.weight(1f).clip(RowShape).clickable(enabled = home != null, onClickLabel = "open where it is from") {
                            home?.let { onShow(Screen.MusicItem(it, now.id)) }
                        }
                    ) {
                        Text(now.title, style = MaterialTheme.typography.headlineSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        Text(
                            listOf(now.artist, now.album).filter { it.isNotEmpty() }.joinToString(" · "),
                            style = MaterialTheme.typography.bodyMedium,
                            color = colors.mutedText,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    BarIcon(Lucide.CircleStop, "Stop the music") { player.stop() }
                    if (track != null) MoreMenu("More for ${track.title}") { SongItems(track, songs.music, null, onShow, onSheet) }
                }
                Seek(now)
                Controls(now)
            }
        }
        item(key = "next") { SectionTitle("Next", Modifier.padding(top = 14.dp)) }
        if (now.next.isEmpty()) item(key = "last") { Quiet("This is the last song.") }
        items(now.next, key = { "ahead ${it.index} ${it.id}" }) { one ->
            Row(
                Modifier.fillMaxWidth().clip(RowShape).clickable(onClickLabel = "play") { player.jump(one.index) }.padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                SmallCover(one.cover, one.album.ifEmpty { one.title })
                Column(Modifier.weight(1f)) {
                    Text(one.title, style = MaterialTheme.typography.bodyMedium, maxLines = nameLines(), overflow = TextOverflow.Ellipsis)
                    if (one.artist.isNotEmpty())
                        Text(
                            one.artist,
                            style = MaterialTheme.typography.bodySmall,
                            color = colors.mutedText,
                            maxLines = nameLines(),
                            overflow = TextOverflow.Ellipsis,
                        )
                }
                songs.music.track(one.id)?.let {
                    Text(formatDuration(it.duration), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                }
            }
        }
        if (now.left > now.next.size) item(key = "more") { Quiet("and ${counted(now.left - now.next.size)} more after these") }
    }
}

@Composable
private fun Seek(now: NowPlaying) {
    val player = LocalContext.current.arza.music.player
    val place = rememberPlace(now.playing, now.id)
    val muted = LocalArzaColors.current.mutedText
    val small = MaterialTheme.typography.labelMedium
    Column(Modifier.padding(top = 10.dp)) {
        SeekLine(place.at, place.length, MaterialTheme.colorScheme.onBackground, muted, "Place in the song", onSeek = player::seekTo)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(formatDurationMs(place.at), style = small, color = muted)
            Text(formatDurationMs(place.length), style = small, color = muted)
        }
    }
}

@Composable
private fun Chosen(icon: ImageVector, label: String, on: Boolean, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    val tint = if (on) colors.verdigris else colors.mutedText
    Box(Modifier.size(48.dp).clip(CircleShape).toggleable(on) { onClick() }, contentAlignment = Alignment.Center) {
        Icon(icon, label, tint = tint, modifier = Modifier.size(20.dp))
        if (on) Box(Modifier.align(Alignment.BottomCenter).padding(bottom = 5.dp).size(4.dp).clip(CircleShape).background(tint))
    }
}

@Composable
private fun Controls(now: NowPlaying) {
    val player = LocalContext.current.arza.music.player
    val ink = MaterialTheme.colorScheme.onBackground
    Row(Modifier.fillMaxWidth().padding(top = 4.dp), Arrangement.SpaceBetween, Alignment.CenterVertically) {
        Chosen(Lucide.Shuffle, "Shuffle", now.shuffled, player::shuffle)
        IconButton(player::previous) { Icon(Lucide.SkipBackFilled, "Previous", tint = ink, modifier = Modifier.size(26.dp)) }
        Box(Modifier.size(64.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary), contentAlignment = Alignment.Center) {
            PlayPause(now.playing, MaterialTheme.colorScheme.onPrimary, 28.dp, player::toggle)
        }
        IconButton(player::next, enabled = now.hasNext) {
            Icon(Lucide.SkipForwardFilled, "Next", tint = ink.copy(alpha = if (now.hasNext) 1f else 0.4f), modifier = Modifier.size(26.dp))
        }
        val one = now.repeats == Player.REPEAT_MODE_ONE
        Chosen(
            if (one) Lucide.Repeat1 else Lucide.Repeat,
            if (one) "Repeat this song" else "Repeat",
            now.repeats != Player.REPEAT_MODE_OFF,
            player::repeat,
        )
    }
}
