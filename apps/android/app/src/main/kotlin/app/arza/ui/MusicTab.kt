package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.CloudDone
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.EntitySummary
import app.arza.data.MusicStatsSummary
import app.arza.data.userMessage
import app.arza.music.MusicMedia
import app.arza.music.Track
import kotlinx.coroutines.launch

private data class AlbumGroup(
    val id: String,
    val title: String,
    val artist: String,
    val cover: String,
    val year: Int,
    val tracks: List<Track>,
)

private data class ArtistGroup(
    val id: String,
    val name: String,
    val albumCount: Int,
    val tracks: List<Track>,
)

private data class SheetPlaylist(
    val title: String,
    val subtitle: String,
    val coverUrl: String?,
    val tracks: List<Track>,
    val parentId: String? = null,
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MusicTab(refreshSignal: Int) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val music by app.music.store.state.collectAsState()
    val now by app.music.player.now.collectAsState()

    var section by rememberSaveable { mutableIntStateOf(0) }
    var playlists by remember { mutableStateOf<List<EntitySummary>>(emptyList()) }
    var stats by remember { mutableStateOf<MusicStatsSummary?>(null) }
    var error by remember { mutableStateOf("") }
    var openCollection by remember { mutableStateOf<SheetPlaylist?>(null) }

    LaunchedEffect(refreshSignal) {
        runCatching { app.music.store.refresh() }
            .onSuccess {
                error = ""
                app.music.store.downloadMissing()
            }
            .onFailure { if (music.tracks.isEmpty()) error = it.userMessage() }
        runCatching { app.api.listAll("playlist") }.onSuccess { playlists = it }
        runCatching { app.api.musicStats(30) }.onSuccess { stats = it }
    }

    val albums =
        remember(music.tracks) {
            music.tracks
                .filter { it.albumId.isNotBlank() }
                .groupBy { it.albumId }
                .values
                .map { list ->
                    val first = list.first()
                    AlbumGroup(
                        id = first.albumId,
                        title = first.album.ifBlank { "Untitled album" },
                        artist = first.artist.ifBlank { "Unknown artist" },
                        cover = first.cover,
                        year = list.firstOrNull { it.year > 0 }?.year ?: 0,
                        tracks = list.sortedWith(compareBy({ it.discNumber }, { it.trackNumber }, { it.title.lowercase() })),
                    )
                }
                .sortedBy { it.title.lowercase() }
        }

    val artists =
        remember(music.tracks) {
            music.tracks
                .filter { it.artistId.isNotBlank() }
                .groupBy { it.artistId }
                .values
                .map { list ->
                    val first = list.first()
                    ArtistGroup(
                        id = first.artistId,
                        name = first.artist.ifBlank { "Unknown artist" },
                        albumCount = list.map { it.albumId }.filter { it.isNotBlank() }.distinct().size,
                        tracks = list,
                    )
                }
                .sortedBy { it.name.lowercase() }
        }

    val offlineTracks = remember(music) { music.tracks.filter { music.isOffline(it) } }
    val offlineSize = remember(music.downloaded) { app.music.store.offlineBytes() }

    Column(modifier = Modifier.fillMaxSize()) {
        LazyRow(
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            listOf("Songs", "Albums", "Artists", "Playlists", "Offline").forEachIndexed { idx, label ->
                item(key = label) { FilterChip(selected = section == idx, onClick = { section = idx }, label = { Text(label) }) }
            }
        }

        if (music.tracks.isNotEmpty() && section != 4) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Button(
                    onClick = { app.music.player.playShuffled(music.tracks) },
                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                ) {
                    Icon(Icons.Default.Shuffle, null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Shuffle")
                }
                val kept = music.tracks.filter { music.kept(it) }
                val ready = kept.count { music.isOffline(it) }
                OutlinedButton(
                    onClick = { app.music.store.setKeepAll(!music.keepAll) },
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp),
                ) {
                    Icon(
                        if (music.keepAll) Icons.Default.CloudDone else Icons.Default.CloudDownload,
                        null,
                        tint = if (music.keepAll) colors.earth else colors.mutedText,
                        modifier = Modifier.size(16.dp),
                    )
                    Spacer(Modifier.width(6.dp))
                    Text(if (music.keepAll) "Offline $ready/${kept.size}" else "Keep all")
                }
                if (music.downloading) {
                    Text("Syncing...", style = MaterialTheme.typography.labelSmall, color = colors.earth)
                }
            }
        }

        if (stats != null && stats!!.totalPlays > 0 && section == 0) {
            val mins = (stats!!.totalSeconds / 60.0).toInt()
            val timeStr = if (mins >= 60) "${mins / 60}h ${mins % 60}m" else "${mins}m"
            val topArtist = stats!!.topArtists.firstOrNull()?.name.orEmpty()
            val summary =
                listOfNotNull(
                        "${stats!!.totalPlays} plays in 30d",
                        timeStr,
                        topArtist.takeIf { it.isNotBlank() }?.let { "Top: $it" },
                    )
                    .joinToString(" · ")
            Text(
                summary,
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
                modifier = Modifier.padding(horizontal = 18.dp, vertical = 4.dp),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }

        if (error.isNotBlank()) {
            Text(error, style = MaterialTheme.typography.bodySmall, color = colors.rubric, modifier = Modifier.padding(horizontal = 16.dp))
        }

        when (section) {
            0 -> {
                if (music.tracks.isEmpty()) {
                    EmptyPlaceholder(
                        icon = Icons.Default.MusicNote,
                        title = "Your music shelf is empty",
                        subtitle = "Upload audio files into the Music folder to stream and keep them offline.",
                    )
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 148.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        items(music.tracks, key = { it.id }) { tr ->
                            TrackRow(
                                track = tr,
                                isPlaying = now?.id == tr.id,
                                isOffline = music.isOffline(tr),
                                isKept = music.kept(tr),
                                keepAll = music.keepAll,
                                coverUrl = tr.cover.takeIf { it.isNotBlank() }?.let { app.api.mediaUrl(it) },
                                onPlay = { app.music.player.play(music.tracks, start = tr.id, parent = MusicMedia.SONGS) },
                                onToggleKeep = { app.music.store.setKept(tr, !music.kept(tr)) },
                            )
                        }
                    }
                }
            }

            1 -> {
                if (albums.isEmpty()) {
                    EmptyPlaceholder(
                        icon = Icons.Default.MusicNote,
                        title = "No albums yet",
                        subtitle = "Tagged tracks automatically group into albums.",
                    )
                } else {
                    LazyVerticalGrid(
                        columns = GridCells.Fixed(2),
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 148.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        items(albums, key = { it.id }) { alb ->
                            val coverUrl = alb.cover.takeIf { it.isNotBlank() }?.let { app.api.mediaUrl(it) }
                            ArzaCard(
                                onClick = {
                                    openCollection =
                                        SheetPlaylist(
                                            title = alb.title,
                                            subtitle =
                                                listOf(alb.artist, alb.year.takeIf { it > 0 }?.toString())
                                                    .filterNotNull()
                                                    .joinToString(" · "),
                                            coverUrl = coverUrl,
                                            tracks = alb.tracks,
                                            parentId = "album:${alb.id}",
                                        )
                                },
                                padding = PaddingValues(0.dp),
                            ) {
                                ArtworkBox(
                                    imageUrl = coverUrl,
                                    title = alb.title,
                                    cornerRadius = 0.dp,
                                    modifier = Modifier.fillMaxWidth().aspectRatio(1f),
                                )
                                Column(modifier = Modifier.padding(11.dp)) {
                                    Text(
                                        alb.title,
                                        style = MaterialTheme.typography.titleSmall,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        alb.artist,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = colors.mutedText,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            2 -> {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 148.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(artists, key = { it.id }) { artist ->
                        ArzaCard(
                            onClick = {
                                openCollection =
                                    SheetPlaylist(
                                        title = artist.name,
                                        subtitle = "${artist.tracks.size} tracks · ${artist.albumCount} albums",
                                        coverUrl = artist.tracks.firstOrNull { it.cover.isNotBlank() }?.cover?.let { app.api.mediaUrl(it) },
                                        tracks = artist.tracks,
                                        parentId = "artist:${artist.id}",
                                    )
                            }
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                ArtworkBox(
                                    imageUrl = null,
                                    title = artist.name,
                                    cornerRadius = 22.dp,
                                    modifier = Modifier.size(44.dp),
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(artist.name, style = MaterialTheme.typography.titleLarge.copy(fontSize = 19.sp))
                                    Text(
                                        "${artist.tracks.size} tracks · ${artist.albumCount} albums",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = colors.mutedText,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            3 -> {
                if (playlists.isEmpty()) {
                    EmptyPlaceholder(
                        icon = Icons.AutoMirrored.Filled.QueueMusic,
                        title = "No playlists yet",
                        subtitle = "Create a playlist on the web or ask your AI assistant to assemble one.",
                    )
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 148.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        items(playlists, key = { it.id }) { pl ->
                            ArzaCard(
                                onClick = {
                                    scope.launch {
                                        val ids = runCatching { app.api.playlistTrackIds(pl.id) }.getOrDefault(emptyList())
                                        val byId = music.tracks.associateBy { it.id }
                                        val ordered = ids.mapNotNull { byId[it] }
                                        openCollection =
                                            SheetPlaylist(
                                                title = pl.title,
                                                subtitle = "${ordered.size} tracks",
                                                coverUrl =
                                                    ordered.firstOrNull { it.cover.isNotBlank() }?.cover?.let { app.api.mediaUrl(it) },
                                                tracks = ordered,
                                            )
                                    }
                                }
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    Box(
                                        modifier =
                                            Modifier.size(44.dp)
                                                .clip(RoundedCornerShape(10.dp))
                                                .background(colors.madder.copy(alpha = 0.14f)),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(Icons.AutoMirrored.Filled.QueueMusic, null, tint = colors.madder)
                                    }
                                    Text(
                                        pl.title,
                                        style = MaterialTheme.typography.titleLarge.copy(fontSize = 19.sp),
                                        modifier = Modifier.weight(1f),
                                    )
                                }
                            }
                        }
                    }
                }
            }

            else -> {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 148.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    item(key = "offline-summary") {
                        ArzaCard {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column {
                                    Text("${offlineTracks.size} songs on this phone", style = MaterialTheme.typography.titleMedium)
                                    Text(
                                        "${formatBytes(offlineSize)} cached locally",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = colors.mutedText,
                                    )
                                }
                                Switch(checked = music.keepAll, onCheckedChange = { app.music.store.setKeepAll(it) })
                            }
                        }
                    }
                    if (offlineTracks.isEmpty()) {
                        item(key = "empty-offline") {
                            EmptyPlaceholder(
                                icon = Icons.Default.CloudDownload,
                                title = "Nothing saved offline",
                                subtitle = "Tap the cloud icon on any track or album to play without a signal.",
                            )
                        }
                    } else {
                        items(offlineTracks, key = { it.id }) { tr ->
                            TrackRow(
                                track = tr,
                                isPlaying = now?.id == tr.id,
                                isOffline = true,
                                isKept = music.kept(tr),
                                keepAll = music.keepAll,
                                coverUrl = tr.cover.takeIf { it.isNotBlank() }?.let { app.api.mediaUrl(it) },
                                onPlay = { app.music.player.play(offlineTracks, start = tr.id) },
                                onToggleKeep = { app.music.store.setKept(tr, false) },
                            )
                        }
                    }
                }
            }
        }
    }

    openCollection?.let { col ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { openCollection = null },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            val allKept = col.tracks.isNotEmpty() && col.tracks.all { music.kept(it) }
            Column(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 28.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    ArtworkBox(imageUrl = col.coverUrl, title = col.title, cornerRadius = 10.dp, modifier = Modifier.size(64.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(col.title, style = MaterialTheme.typography.titleLarge)
                        if (col.subtitle.isNotBlank()) {
                            Text(col.subtitle, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                        }
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(
                        enabled = col.tracks.isNotEmpty(),
                        modifier = Modifier.weight(1f),
                        onClick = { app.music.player.play(col.tracks, start = col.tracks.first().id, parent = col.parentId) },
                    ) {
                        Icon(Icons.Default.PlayArrow, null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Play")
                    }
                    OutlinedButton(
                        enabled = col.tracks.isNotEmpty(),
                        onClick = { app.music.player.playShuffled(col.tracks) },
                    ) {
                        Icon(Icons.Default.Shuffle, null, modifier = Modifier.size(18.dp))
                    }
                    OutlinedButton(
                        enabled = col.tracks.isNotEmpty() && !music.keepAll,
                        onClick = { app.music.store.setKeptMany(col.tracks, !allKept) },
                    ) {
                        Icon(
                            if (allKept) Icons.Default.CloudDone else Icons.Default.CloudDownload,
                            contentDescription = "Offline",
                            tint = if (allKept) colors.earth else colors.mutedText,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                }
                LazyColumn(
                    modifier = Modifier.fillMaxWidth().height(320.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    items(col.tracks, key = { it.id }) { tr ->
                        TrackRow(
                            track = tr,
                            isPlaying = now?.id == tr.id,
                            isOffline = music.isOffline(tr),
                            isKept = music.kept(tr),
                            keepAll = music.keepAll,
                            coverUrl = tr.cover.takeIf { it.isNotBlank() }?.let { app.api.mediaUrl(it) },
                            onPlay = { app.music.player.play(col.tracks, start = tr.id, parent = col.parentId) },
                            onToggleKeep = { app.music.store.setKept(tr, !music.kept(tr)) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TrackRow(
    track: Track,
    isPlaying: Boolean,
    isOffline: Boolean,
    isKept: Boolean,
    keepAll: Boolean,
    coverUrl: String?,
    onPlay: () -> Unit,
    onToggleKeep: () -> Unit,
) {
    val colors = LocalArzaColors.current
    ArzaCard(
        onClick = onPlay,
        containerColor = if (isPlaying) colors.surfaceRaised else colors.surfaceCard,
        padding = PaddingValues(horizontal = 12.dp, vertical = 9.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            ArtworkBox(
                imageUrl = coverUrl,
                title = track.album.ifBlank { track.title },
                cornerRadius = 7.dp,
                modifier = Modifier.size(42.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (isPlaying) {
                        Icon(Icons.Default.GraphicEq, null, tint = colors.azurite, modifier = Modifier.size(15.dp))
                    }
                    Text(
                        track.title,
                        style = MaterialTheme.typography.bodyMedium,
                        color = if (isPlaying) colors.azurite else MaterialTheme.colorScheme.onBackground,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                val sub =
                    listOfNotNull(track.artist.takeIf { it.isNotBlank() }, track.duration.takeIf { it > 0 }?.let(::formatDuration))
                        .joinToString(" · ")
                if (sub.isNotBlank()) {
                    Text(
                        sub,
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            IconButton(enabled = !keepAll, onClick = onToggleKeep) {
                Icon(
                    if (isOffline) Icons.Default.CloudDone else Icons.Default.CloudDownload,
                    contentDescription = if (isOffline) "Offline" else "Keep offline",
                    tint = if (isOffline || isKept) colors.earth else colors.subtleText,
                    modifier = Modifier.size(20.dp),
                )
            }
        }
    }
}
