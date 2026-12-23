package app.arza.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.FileKind
import app.arza.data.NewFileFolder
import app.arza.data.PhotoItem
import app.arza.data.PhotoView
import coil3.compose.AsyncImage
import java.util.Locale
import kotlinx.coroutines.launch

private const val NEAR_THE_END = 24

@Composable
fun PhotosTab(
    at: Screen.Photos,
    onGo: (Screen.Photos) -> Unit,
    onAlbum: (String) -> Unit,
    onUp: () -> Unit,
    onOpenBackup: () -> Unit,
    onOpenViewer: (List<PhotoItem>, Int) -> Unit,
) {
    val photos = rememberLazyGridState()
    val albums = rememberLazyGridState()
    if (at.album != null) return AlbumPhotos(at.album, onUp, onOpenViewer)
    Column(modifier = Modifier.fillMaxSize()) {
        SegmentedPills(
            options = listOf("Photos", "Albums"),
            selectedIndex = if (at.albums) 1 else 0,
            onSelect = { onGo(Screen.Photos(albums = it == 1)) },
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
        )
        if (at.albums) Albums(albums, onAlbum) else AllPhotos(photos, onOpenBackup, onOpenViewer)
    }
}

@Composable
private fun rememberPhotoPicker(album: String?): () -> Unit {
    val app = LocalContext.current.arza
    val pick =
        rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia()) {
            app.uploads.add(it, toPhotos = true, folder = album)
        }
    return { pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo)) }
}

@Composable
private fun AlbumPhotos(id: String, onUp: () -> Unit, onOpenViewer: (List<PhotoItem>, Int) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val all by rememberAnswer(app.questions.photos(PhotoView())).now.collectAsState()
    val album = all.value?.albums?.firstOrNull { it.id == id }
    val askPhotos = rememberPhotoPicker(id)
    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = onUp) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to albums") }
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    album?.title?.ifBlank { "Untitled" }.orEmpty(),
                    style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                album?.let { Text(photosCount(it.count), style = MaterialTheme.typography.bodySmall, color = colors.mutedText) }
            }
            IconButton(onClick = askPhotos) { Icon(Icons.Default.CloudUpload, contentDescription = "Add to album", tint = colors.azurite) }
        }
        PhotoGrid(rememberLazyGridState(), PhotoView(album = id), askPhotos, onOpenViewer)
    }
}

@Composable
private fun AllPhotos(grid: LazyGridState, onOpenBackup: () -> Unit, onOpenViewer: (List<PhotoItem>, Int) -> Unit) {
    val app = LocalContext.current.arza
    var favouritesOnly by rememberSaveable { mutableStateOf(false) }
    var selectedYear by rememberSaveable { mutableStateOf<Int?>(null) }
    val all by rememberAnswer(app.questions.photos(PhotoView())).now.collectAsState()
    val years = all.value?.years.orEmpty()
    val askPhotos = rememberPhotoPicker(null)
    val view = PhotoView(favourites = favouritesOnly, year = selectedYear)
    LazyRow(
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        item {
            FilterChip(
                selected = !favouritesOnly && selectedYear == null,
                onClick = {
                    favouritesOnly = false
                    selectedYear = null
                },
                label = { Text("All") },
            )
        }
        item {
            FilterChip(
                selected = favouritesOnly,
                onClick = { favouritesOnly = !favouritesOnly },
                label = { Text("Favourites") },
            )
        }
        items(years, key = { it }) { yr ->
            FilterChip(
                selected = selectedYear == yr,
                onClick = { selectedYear = if (selectedYear == yr) null else yr },
                label = { Text(yr.toString()) },
            )
        }
        item {
            OutlinedButton(
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                onClick = askPhotos,
            ) {
                Icon(Icons.Default.CloudUpload, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Upload")
            }
        }
    }
    PhotoGrid(grid, view, askPhotos, onOpenViewer) {
        item(span = { GridItemSpan(3) }, key = "backup-strip") { BackupStrip(onOpenBackup) }
        item(span = { GridItemSpan(3) }, key = "on-this-day") { OnThisDay(onOpenViewer) }
    }
}

@Composable
private fun BackupStrip(onOpenBackup: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val backup by app.backup.now.collectAsState()
    ArzaCard(
        onClick = onOpenBackup,
        padding = PaddingValues(horizontal = 14.dp, vertical = 10.dp),
        modifier = Modifier.padding(bottom = 6.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Icon(
                Icons.Default.CloudUpload,
                null,
                tint = if (backup.on) colors.earth else colors.azurite,
                modifier = Modifier.size(20.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text("Camera backup", style = MaterialTheme.typography.titleSmall)
                Text(
                    if (backup.on) backupLine(backup) else "Send every photo and video you take to your server",
                    style = MaterialTheme.typography.bodySmall,
                    color = if (backup.on && backup.failed.isNotEmpty()) colors.rubric else colors.mutedText,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (!backup.on) Text("Set up", style = MaterialTheme.typography.labelLarge, color = colors.azurite)
        }
    }
}

@Composable
private fun OnThisDay(onOpenViewer: (List<PhotoItem>, Int) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val now by rememberAnswer(app.questions.onThisDay).now.collectAsState()
    val onThisDay = now.value.orEmpty()
    val zone = rememberOwnersZone()
    if (onThisDay.isEmpty()) return
    Column(modifier = Modifier.padding(bottom = 8.dp)) {
        SectionLabel("On this day", accent = colors.ochre)
        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(onThisDay, key = { "otd-${it.id}" }) { mem ->
                val yr = localDay(mem.takenAt, zone).take(4)
                Box(
                    modifier =
                        Modifier.size(width = 112.dp, height = 136.dp)
                            .clip(RoundedCornerShape(12.dp))
                            .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                            .clickable {
                                val idx = onThisDay.indexOfFirst { it.id == mem.id }.coerceAtLeast(0)
                                onOpenViewer(onThisDay, idx)
                            }
                ) {
                    AsyncImage(
                        model = app.api.thumbUrl(mem.id, mem.version),
                        contentDescription = mem.title,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize(),
                    )
                    if (yr.isNotBlank()) {
                        Box(
                            modifier =
                                Modifier.align(Alignment.BottomStart)
                                    .padding(6.dp)
                                    .clip(RoundedCornerShape(6.dp))
                                    .background(Color(0xB315120F))
                                    .padding(horizontal = 6.dp, vertical = 2.dp)
                        ) {
                            Text(yr, style = MaterialTheme.typography.labelSmall, color = Color(0xFFF1E8D8))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun PhotoGrid(
    grid: LazyGridState,
    view: PhotoView,
    askPhotos: () -> Unit,
    onOpenViewer: (List<PhotoItem>, Int) -> Unit,
    above: LazyGridScope.() -> Unit = {},
) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.photos(view))
    val now by answer.now.collectAsState()
    val photos = now.value?.photos
    ToTop { grid.animateScrollToItem(0) }
    LaunchedEffect(grid, answer) {
        snapshotFlow { grid.layoutInfo.let { it.totalItemsCount - (it.visibleItemsInfo.lastOrNull()?.index ?: 0) } }
            .collect { left ->
                val more = answer.now.value.let { it.value?.nextCursor != null && it.problem == null }
                if (left <= NEAR_THE_END && more) app.questions.morePhotos(view, answer)
            }
    }
    LazyVerticalGrid(
        state = grid,
        columns = GridCells.Fixed(3),
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 1.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        top { OutOfDate(answer, now) }
        if (view.all) above()
        if (photos == null) {
            item(span = { GridItemSpan(3) }, key = "waiting") { NotYet(answer, now) }
            return@LazyVerticalGrid
        }
        if (photos.isEmpty()) {
            item(span = { GridItemSpan(3) }, key = "empty-photos") {
                EmptyPlaceholder(
                    icon = Icons.Default.PhotoLibrary,
                    title = if (view.favourites) "No favourites yet" else "No photos yet",
                    subtitle =
                        if (view.favourites) "Tap the heart on any photo to keep it here." else "Upload photos, or turn on camera backup.",
                    action = { Button(onClick = askPhotos) { Text("Upload photos") } },
                )
            }
        }
        itemsIndexed(photos, key = { _, p -> p.id }) { idx, photo -> PhotoTile(photo) { onOpenViewer(photos, idx) } }
    }
}

@Composable
private fun PhotoTile(photo: PhotoItem, onOpen: () -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    Box(
        modifier =
            Modifier.fillMaxWidth()
                .aspectRatio(1f)
                .clip(RoundedCornerShape(6.dp))
                .background(colors.surfaceRaised)
                .clickable(onClick = onOpen)
    ) {
        AsyncImage(
            model = app.api.thumbUrl(photo.id, photo.version),
            contentDescription = photo.title,
            contentScale = ContentScale.Crop,
            modifier = Modifier.fillMaxSize(),
        )
        if (photo.favourite) {
            Icon(
                Icons.Default.Favorite,
                contentDescription = "Favourite",
                tint = colors.rubric,
                modifier = Modifier.align(Alignment.TopEnd).padding(5.dp).size(16.dp),
            )
        }
        if (photo.kind == FileKind.Video) {
            Row(
                modifier =
                    Modifier.align(Alignment.BottomEnd)
                        .padding(5.dp)
                        .clip(RoundedCornerShape(5.dp))
                        .background(Color(0xB815120F))
                        .padding(horizontal = 5.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Default.PlayArrow, null, tint = Color.White, modifier = Modifier.size(12.dp))
                photo.duration?.let {
                    Text(
                        formatDuration(it),
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                        color = Color.White,
                    )
                }
            }
        }
    }
}

@Composable
private fun Albums(grid: LazyGridState, onAlbum: (String) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val answer = rememberAnswer(app.questions.photos(PhotoView()))
    val now by answer.now.collectAsState()
    val shown = now.value?.albums
    ToTop { grid.animateScrollToItem(0) }
    var naming by remember { mutableStateOf(false) }
    LazyVerticalGrid(
        state = grid,
        columns = GridCells.Fixed(2),
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(span = { GridItemSpan(2) }, key = "album-actions") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    shown?.let { if (it.size == 1) "1 album" else "${it.size} albums" }.orEmpty(),
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.mutedText,
                )
                OutlinedButton(onClick = { naming = true }) {
                    Icon(Icons.Default.CreateNewFolder, null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("New album")
                }
            }
        }
        if (shown == null) {
            item(span = { GridItemSpan(2) }, key = "waiting") { NotYet(answer, now) }
            return@LazyVerticalGrid
        }
        if (now.problem != null) item(span = { GridItemSpan(2) }, key = "old") { OutOfDate(answer, now) }
        if (shown.isEmpty()) {
            item(span = { GridItemSpan(2) }, key = "empty-albums") {
                EmptyPlaceholder(
                    icon = Icons.Default.PhotoLibrary,
                    title = "No albums yet",
                    subtitle = "Make one to keep photos of a trip or a day together.",
                )
            }
        }
        items(shown, key = { it.id }) { album ->
            ArzaCard(
                onClick = { onAlbum(album.id) },
                padding = PaddingValues(0.dp),
            ) {
                val cover = album.coverId?.let { app.api.thumbUrl(it, album.coverVersion) }
                ArtworkBox(
                    imageUrl = cover,
                    title = album.title,
                    cornerRadius = 0.dp,
                    modifier = Modifier.fillMaxWidth().aspectRatio(1.15f),
                )
                Column(modifier = Modifier.padding(12.dp)) {
                    Text(
                        album.title.ifBlank { "Album" },
                        style = MaterialTheme.typography.titleLarge.copy(fontSize = 19.sp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        photosCount(album.count),
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                    )
                }
            }
        }
    }
    if (naming) {
        NameDialog(
            title = "New album",
            initial = "",
            action = "Create",
            onDismiss = { naming = false },
            onDone = { name ->
                naming = false
                val parent = now.value?.rootId?.ifBlank { null }
                app.scope.launch { app.editing.create(NewFileFolder(title = name, parentId = parent)) }
            },
        )
    }
}

private fun photosCount(n: Int) = if (n == 1) "1 photo" else "${"%,d".format(Locale.ENGLISH, n)} photos"
