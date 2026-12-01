package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CloudDone
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.media3.common.Player
import app.arza.arza
import app.arza.music.NowPlaying
import kotlinx.coroutines.delay

@Composable
fun MiniPlayerBar(
    now: NowPlaying,
    onOpenSheet: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current

    LaunchedEffect(now.id, now.playing) {
        while (now.playing) {
            app.music.player.pollPosition()
            delay(500)
        }
    }

    val progress = if (now.durationMs > 0L) (now.positionMs.toFloat() / now.durationMs.toFloat()).coerceIn(0f, 1f) else 0f

    Column(
        modifier =
            modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 4.dp)
                .clip(RoundedCornerShape(14.dp))
                .background(colors.surfaceCard)
                .border(1.dp, colors.border, RoundedCornerShape(14.dp))
                .clickable(onClick = onOpenSheet)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = 10.dp, end = 6.dp, top = 7.dp, bottom = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            ArtworkBox(
                imageUrl = now.coverUrl.takeIf { it.isNotBlank() },
                title = now.album.ifBlank { now.title },
                cornerRadius = 7.dp,
                modifier = Modifier.size(40.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text(now.title, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (now.artist.isNotBlank()) {
                    Text(
                        now.artist,
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            IconButton(onClick = { app.music.player.toggle() }) {
                Icon(
                    if (now.playing) Icons.Default.Pause else Icons.Default.PlayArrow,
                    contentDescription = if (now.playing) "Pause" else "Play",
                )
            }
            IconButton(enabled = now.hasNext, onClick = { app.music.player.next() }) {
                Icon(Icons.Default.SkipNext, contentDescription = "Next")
            }
        }
        LinearProgressIndicator(
            progress = { progress },
            modifier = Modifier.fillMaxWidth().height(2.5.dp),
            color = colors.rubric,
            trackColor = colors.surfaceRaised,
        )
    }
}

@Composable
fun NowPlayingSheetContent(now: NowPlaying) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val music by app.music.store.state.collectAsState()
    val track = app.music.store.track(now.id)
    val offline = track != null && music.isOffline(track)

    LaunchedEffect(now.id, now.playing) {
        while (now.playing) {
            app.music.player.pollPosition()
            delay(400)
        }
    }

    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp).padding(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
            ArtworkBox(
                imageUrl = now.coverUrl.takeIf { it.isNotBlank() },
                title = now.album.ifBlank { now.title },
                cornerRadius = 16.dp,
                modifier = Modifier.fillMaxWidth(0.72f).aspectRatio(1f),
            )
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    now.title,
                    style = MaterialTheme.typography.headlineMedium.copy(fontSize = 24.sp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                val sub = listOf(now.artist, now.album).filter { it.isNotBlank() }.joinToString(" · ")
                if (sub.isNotBlank()) {
                    Text(
                        sub,
                        style = MaterialTheme.typography.bodyMedium,
                        color = colors.mutedText,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (offline) {
                StatusPill("Offline", colors.earth)
            }
        }

        Column {
            val dur = now.durationMs.coerceAtLeast(1L)
            Slider(
                value = (now.positionMs.toFloat() / dur.toFloat()).coerceIn(0f, 1f),
                onValueChange = { frac -> app.music.player.seekTo((frac * dur).toLong()) },
                colors =
                    SliderDefaults.colors(
                        thumbColor = colors.rubric,
                        activeTrackColor = colors.rubric,
                        inactiveTrackColor = colors.border,
                    ),
            )
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                Text(formatDurationMs(now.positionMs), style = MaterialTheme.typography.labelSmall, color = colors.mutedText)
                Text(formatDurationMs(now.durationMs), style = MaterialTheme.typography.labelSmall, color = colors.mutedText)
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceEvenly,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = { app.music.player.toggleShuffle() }) {
                Icon(
                    Icons.Default.Shuffle,
                    contentDescription = "Shuffle",
                    tint = if (now.shuffle) colors.rubric else colors.mutedText,
                )
            }
            IconButton(onClick = { app.music.player.previous() }) {
                Icon(Icons.Default.SkipPrevious, contentDescription = "Previous", modifier = Modifier.size(32.dp))
            }
            Box(
                modifier =
                    Modifier.size(62.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary).clickable {
                        app.music.player.toggle()
                    },
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    if (now.playing) Icons.Default.Pause else Icons.Default.PlayArrow,
                    contentDescription = if (now.playing) "Pause" else "Play",
                    tint = MaterialTheme.colorScheme.onPrimary,
                    modifier = Modifier.size(32.dp),
                )
            }
            IconButton(enabled = now.hasNext, onClick = { app.music.player.next() }) {
                Icon(Icons.Default.SkipNext, contentDescription = "Next", modifier = Modifier.size(32.dp))
            }
            IconButton(onClick = { app.music.player.cycleRepeat() }) {
                Icon(
                    if (now.repeatMode == Player.REPEAT_MODE_ONE) Icons.Default.RepeatOne else Icons.Default.Repeat,
                    contentDescription = "Repeat",
                    tint = if (now.repeatMode == Player.REPEAT_MODE_OFF) colors.mutedText else colors.rubric,
                )
            }
        }

        if (now.queue.size > 1) {
            SectionLabel("Up next · ${now.queue.size} tracks")
            LazyColumn(
                modifier = Modifier.fillMaxWidth().height(180.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                items(now.queue, key = { "${it.index}-${it.id}" }) { q ->
                    val current = q.index == now.currentIndex
                    Row(
                        modifier =
                            Modifier.fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(if (current) colors.surfaceRaised else MaterialTheme.colorScheme.background)
                                .clickable { app.music.player.skipToIndex(q.index) }
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Text(
                            (q.index + 1).toString(),
                            style = MaterialTheme.typography.labelSmall,
                            color = if (current) colors.rubric else colors.subtleText,
                            modifier = Modifier.width(20.dp),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                q.title,
                                style = MaterialTheme.typography.bodyMedium,
                                color = if (current) colors.azurite else MaterialTheme.colorScheme.onBackground,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (q.artist.isNotBlank()) {
                                Text(q.artist, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 1)
                            }
                        }
                        if (app.music.store.track(q.id)?.let { music.isOffline(it) } == true) {
                            Icon(Icons.Default.CloudDone, null, tint = colors.earth, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }
        }
    }
}
