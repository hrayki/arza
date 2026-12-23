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
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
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
import app.arza.arza
import app.arza.data.FileKind
import app.arza.data.NewFileFolder
import app.arza.data.PhotoItem
import app.arza.data.PhotoView
import coil3.compose.AsyncImage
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
        PageTabs(
            listOf(false to "Photos", true to "Albums"),
            at.albums,
            { onGo(Screen.Photos(albums = it)) },
            Modifier.padding(top = 4.dp, bottom = 4.dp),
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
    Adds(PageAct(UPLOAD_PHOTOS, "Upload photos", Lucide.Images, colors.sap, askPhotos))
    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            BackIcon(onUp, "Back to albums")
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    album?.title?.ifBlank { "Untitled" }.orEmpty(),
                    style = MaterialTheme.typography.titleLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                album?.let { Text(photosCount(it.count), style = MaterialTheme.typography.bodySmall, color = colors.mutedText) }
            }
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
    val favourites = PhotoView(favourites = true)
    val chips = listOf(Chip(PhotoView(), "All"), Chip(favourites, "Favourites")) + years.map { Chip(PhotoView(year = it), "$it") }
    FilterChips(
        chips,
        isOn = { if (it.all) view.all else if (it == favourites) view.favourites else it.year == view.year },
        onSelect = { chosen ->
            when {
                chosen.all -> {
                    favouritesOnly = false
                    selectedYear = null
                }
                chosen == favourites -> favouritesOnly = !favouritesOnly
                else -> selectedYear = chosen.year.takeIf { it != selectedYear }
            }
        },
    )
    Adds(PageAct(UPLOAD_PHOTOS, "Upload photos", Lucide.Images, LocalArzaColors.current.sap, askPhotos))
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
                Lucide.CloudUpload,
                null,
                tint = if (backup.on) colors.earth else colors.azurite,
                modifier = Modifier.size(20.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text("Camera backup", style = MaterialTheme.typography.titleSmall)
                Text(
                    if (backup.on) backupTrouble(backup) ?: "Everything is backed up"
                    else "Send every photo and video you take to your server",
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
        SectionTitle("On this day")
        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(onThisDay, key = { "otd-${it.id}" }) { mem ->
                val yr = momentIn(mem.takenAt, zone)?.year?.toString().orEmpty()
                Box(
                    modifier =
                        Modifier.size(width = 112.dp, height = 136.dp).clip(CardShape).border(1.dp, colors.border, CardShape).clickable {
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
                                    .clip(RowShape)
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
                Teach(
                    if (!view.favourites) "No photos yet"
                    else if (view.year == null) "No favourites yet" else "No favourites from ${view.year}",
                    if (view.favourites) "Tap the heart on any photo to keep it here." else "Upload photos, or turn on camera backup.",
                    action = { TeachButton(Lucide.Images, "Upload photos", askPhotos) },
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
    Box(modifier = Modifier.fillMaxWidth().aspectRatio(1f).clip(PictureShape).background(colors.muted).clickable(onClick = onOpen)) {
        AsyncImage(
            model = app.api.thumbUrl(photo.id, photo.version),
            contentDescription = photo.title,
            contentScale = ContentScale.Crop,
            modifier = Modifier.fillMaxSize(),
        )
        if (photo.favourite) {
            Icon(
                Lucide.HeartFilled,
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
                Icon(Lucide.PlayFilled, null, tint = Color.White, modifier = Modifier.size(12.dp))
                photo.duration?.let {
                    Text(
                        formatDuration(it),
                        style = MaterialTheme.typography.labelSmall,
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
    Adds(PageAct("album", "New album", Lucide.FolderPlus, colors.sap) { naming = true })
    LazyVerticalGrid(
        state = grid,
        columns = GridCells.Fixed(2),
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (shown == null) {
            item(span = { GridItemSpan(2) }, key = "waiting") { NotYet(answer, now) }
            return@LazyVerticalGrid
        }
        if (now.problem != null) item(span = { GridItemSpan(2) }, key = "old") { OutOfDate(answer, now) }
        if (shown.isEmpty()) {
            item(span = { GridItemSpan(2) }, key = "empty-albums") {
                Teach(
                    "No albums yet",
                    "Make one to keep photos of a trip or a day together.",
                    action = { TeachButton(Lucide.FolderPlus, "New album") { naming = true } },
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
                        style = MaterialTheme.typography.titleMedium,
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

private fun photosCount(n: Int) = plural(n, "photo")
