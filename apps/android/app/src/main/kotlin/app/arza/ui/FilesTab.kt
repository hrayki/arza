package app.arza.ui

import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.InsertDriveFile
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.UploadFile
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.ApiException
import app.arza.data.Entity
import app.arza.data.EntityLinks
import app.arza.data.FileEntity
import app.arza.data.FileFolderEntity
import app.arza.data.FileKind
import app.arza.data.NewFileFolder
import app.arza.data.PhotoAlbum
import app.arza.data.PhotoItem
import app.arza.data.PhotosPage
import app.arza.data.attempt
import app.arza.data.userMessage
import coil3.compose.AsyncImage
import java.time.ZoneId
import java.util.Locale
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable

const val PHOTOS = 0
const val ALBUMS_OF_PHOTOS = 1
const val FILES = 2

@Serializable data class PhotosAt(val section: Int = PHOTOS, val album: String? = null, val folder: String? = null)

private const val PHOTO_PAGE = 90
private const val MOST_PHOTOS = 500
private const val FILE_PAGE = 100
private const val NEAR_THE_END = 24

@Stable
private class PhotoPages(private val load: suspend (cursor: String?, limit: Int) -> PhotosPage) {
    var photos by mutableStateOf<List<PhotoItem>?>(null)
        private set

    var error by mutableStateOf<String?>(null)
        private set

    var next by mutableStateOf<String?>(null)
        private set

    private val loading = Mutex()

    suspend fun refresh(): PhotosPage? = loading.withLock {
        val wanted = photos?.size ?: 0
        attempt {
            val first = load(null, wanted.coerceIn(PHOTO_PAGE, MOST_PHOTOS))
            val all = first.photos.toMutableList()
            var cursor = first.nextCursor
            while (cursor != null && all.size < wanted) {
                val page = load(cursor, (wanted - all.size).coerceIn(PHOTO_PAGE, MOST_PHOTOS))
                all += page.photos
                cursor = page.nextCursor
            }
            photos = all.distinctBy { it.id }
            next = cursor
            error = null
            first
        }
            .onFailure { error = it.userMessage() }
            .getOrNull()
    }

    suspend fun more() {
        if (!loading.tryLock()) return
        try {
            val cursor = next ?: return
            attempt { load(cursor, PHOTO_PAGE) }
                .onSuccess {
                    photos = (photos.orEmpty() + it.photos).distinctBy { one -> one.id }
                    next = it.nextCursor
                    error = null
                }
                .onFailure { error = it.userMessage() }
        } finally {
            loading.unlock()
        }
    }
}

@Composable
fun VaultTab(
    refreshSignal: Int,
    at: PhotosAt,
    onGo: (PhotosAt) -> Unit,
    onOpenBackup: () -> Unit,
    onOpenViewer: (List<PhotoItem>, Int) -> Unit,
    onOpenFile: (String) -> Unit,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val backup by app.backup.now.collectAsState()
    val section = at.section

    var photosRootId by remember { mutableStateOf("") }
    var albums by rememberShown("albums") { mutableStateOf<List<PhotoAlbum>?>(null) }
    var years by rememberShown("photo years") { mutableStateOf<List<Int>>(emptyList()) }
    var onThisDay by rememberShown("on this day") { mutableStateOf<List<PhotoItem>>(emptyList()) }
    var favouritesOnly by rememberSaveable { mutableStateOf(false) }
    var selectedYear by rememberSaveable { mutableStateOf<Int?>(null) }
    var fileFolders by rememberShown("file folders") { mutableStateOf<List<FileFolderEntity>?>(null) }
    var foldersError by remember { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }
    var naming by remember { mutableStateOf(false) }

    val unfiltered = at.album == null && !favouritesOnly && selectedYear == null
    val pages =
        rememberShown("photos ${at.album} $favouritesOnly $selectedYear") {
            val inAlbum = at.album != null
            PhotoPages { cursor, limit ->
                app.api.listPhotos(
                    albumId = at.album,
                    favourite = favouritesOnly.takeIf { !inAlbum },
                    year = selectedYear.takeIf { !inAlbum },
                    cursor = cursor,
                    limit = limit,
                )
            }
        }
    val files =
        rememberShown("files ${at.folder}") {
            Pages<FileEntity>(FILE_PAGE, { it.id }) { limit, offset ->
                app.api.listFiles(folderId = at.folder, top = true.takeIf { at.folder == null }, limit = limit, offset = offset).let {
                    Page(it.files, it.total)
                }
            }
        }

    LaunchedEffect(refreshSignal, reloads, pages, section == FILES) {
        if (section == FILES) return@LaunchedEffect
        pages.refresh()?.let { page ->
            if (page.rootId.isNotBlank()) photosRootId = page.rootId
            if (at.album == null) {
                albums = page.albums
                years = page.years
            }
        }
        if (at.album != null) attempt { app.api.listPhotos(limit = 1) }.onSuccess { albums = it.albums }
        if (unfiltered) attempt { app.api.listPhotosOnThisDay(ZoneId.systemDefault().id) }.onSuccess { onThisDay = it }
    }
    LaunchedEffect(refreshSignal, reloads, files, section == FILES) {
        if (section != FILES) return@LaunchedEffect
        launch { files.refresh() }
        attempt { app.api.listAll<FileFolderEntity>() }
            .onSuccess {
                fileFolders = it
                foldersError = null
            }
            .onFailure { foldersError = it.userMessage() }
    }

    fun up() {
        if (section == FILES) onGo(at.copy(folder = fileFolders?.firstOrNull { it.id == at.folder }?.parentId))
        else onGo(at.copy(album = null))
    }

    BackHandler(enabled = (section == ALBUMS_OF_PHOTOS && at.album != null) || (section == FILES && at.folder != null)) { up() }

    val pickPhotos =
        rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia()) {
            app.uploads.add(it, toPhotos = true, folder = at.album)
        }
    val pickFile =
        rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) {
            app.uploads.add(it, toPhotos = false, folder = at.folder)
        }

    fun askPhotos() = pickPhotos.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))

    val grid = rememberLazyGridState()
    LaunchedEffect(grid, pages) {
        snapshotFlow {
            val last = grid.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
            pages.next.takeIf { pages.error == null && last >= grid.layoutInfo.totalItemsCount - NEAR_THE_END }
        }
            .collect { if (it != null) pages.more() }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) {
            SegmentedPills(
                options = listOf("Photos", "Albums", "Files"),
                selectedIndex = section,
                onSelect = { onGo(at.copy(section = it, album = null)) },
            )
        }

        when {
            section == PHOTOS || (section == ALBUMS_OF_PHOTOS && at.album != null) -> {
                val photos = pages.photos
                if (at.album != null) {
                    val album = albums?.firstOrNull { it.id == at.album }
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IconButton(onClick = ::up) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to albums") }
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                album?.title?.ifBlank { "Untitled" }.orEmpty(),
                                style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            album?.let { Text(photosCount(it.count), style = MaterialTheme.typography.bodySmall, color = colors.mutedText) }
                        }
                        IconButton(onClick = ::askPhotos) {
                            Icon(Icons.Default.CloudUpload, contentDescription = "Add to album", tint = colors.azurite)
                        }
                    }
                } else {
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
                                onClick = ::askPhotos,
                            ) {
                                Icon(Icons.Default.CloudUpload, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("Upload")
                            }
                        }
                    }
                }

                LazyVerticalGrid(
                    state = grid,
                    columns = GridCells.Fixed(3),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 6.dp, bottom = 104.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    if (unfiltered) {
                        item(span = { GridItemSpan(3) }, key = "backup-strip") {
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

                        if (onThisDay.isNotEmpty()) {
                            item(span = { GridItemSpan(3) }, key = "on-this-day") {
                                Column(modifier = Modifier.padding(bottom = 8.dp)) {
                                    SectionLabel("On this day", accent = colors.ochre)
                                    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        items(onThisDay, key = { "otd-${it.id}" }) { mem ->
                                            val yr = localDay(mem.takenAt).take(4)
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
                        }
                    }

                    pages.error?.let { why ->
                        item(span = { GridItemSpan(3) }, key = "photos-error") {
                            if (photos.isNullOrEmpty()) ErrorState(why, onRetry = { reloads++ }) else InlineNotice(why) { reloads++ }
                        }
                    }
                    if (photos == null) {
                        if (pages.error == null) item(span = { GridItemSpan(3) }, key = "loading") { LoadingState() }
                    } else if (photos.isEmpty()) {
                        item(span = { GridItemSpan(3) }, key = "empty-photos") {
                            EmptyPlaceholder(
                                icon = Icons.Default.PhotoLibrary,
                                title = if (favouritesOnly) "No favourites yet" else "No photos yet",
                                subtitle =
                                    if (favouritesOnly) "Tap the heart on any photo to keep it here."
                                    else "Upload photos, or turn on camera backup.",
                                action = { Button(onClick = ::askPhotos) { Text("Upload photos") } },
                            )
                        }
                    } else {
                        itemsIndexed(photos, key = { _, p -> p.id }) { idx, photo ->
                            Box(
                                modifier =
                                    Modifier.fillMaxWidth()
                                        .aspectRatio(1f)
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(colors.surfaceRaised)
                                        .clickable { onOpenViewer(photos, idx) }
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
                    }
                }
            }

            section == ALBUMS_OF_PHOTOS -> {
                val shown = albums
                LazyVerticalGrid(
                    columns = GridCells.Fixed(2),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 104.dp),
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
                        item(span = { GridItemSpan(2) }, key = "loading") {
                            pages.error?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
                        }
                    } else if (shown.isEmpty()) {
                        item(span = { GridItemSpan(2) }, key = "empty-albums") {
                            EmptyPlaceholder(
                                icon = Icons.Default.PhotoLibrary,
                                title = "No albums yet",
                                subtitle = "Make one to keep photos of a trip or a day together.",
                            )
                        }
                    } else {
                        items(shown, key = { it.id }) { album ->
                            ArzaCard(
                                onClick = { onGo(at.copy(album = album.id)) },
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
                }
            }

            else -> {
                val curFolder = fileFolders?.firstOrNull { it.id == at.folder }
                val known = fileFolders.orEmpty().mapTo(hashSetOf()) { it.id }
                val childFolders =
                    fileFolders
                        .orEmpty()
                        .filter { if (at.folder == null) it.parentId !in known else it.parentId == at.folder }
                        .sortedWith { a, b -> naturalCompare(a.title, b.title) }
                val list = rememberSaveable(at.folder, saver = LazyListState.Saver) { LazyListState() }
                LoadMore(list, files)
                val rows = files.items

                LazyColumn(
                    state = list,
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 104.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    item(key = "files-toolbar") {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            if (at.folder != null) {
                                IconButton(onClick = ::up) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Up") }
                            }
                            Text(
                                if (at.folder == null) "All files" else curFolder?.title?.ifBlank { "Untitled" }.orEmpty(),
                                style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp),
                                modifier = Modifier.weight(1f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            IconButton(onClick = { naming = true }) {
                                Icon(Icons.Default.CreateNewFolder, contentDescription = "New folder", tint = colors.mutedText)
                            }
                            IconButton(onClick = { pickFile.launch(arrayOf("*/*")) }) {
                                Icon(Icons.Default.UploadFile, contentDescription = "Upload files", tint = colors.azurite)
                            }
                        }
                    }

                    if (childFolders.isNotEmpty()) {
                        item(key = "hdr-folders") { SectionLabel("Folders") }
                        items(childFolders, key = { "fld-${it.id}" }) { folder ->
                            ArzaCard(
                                onClick = { onGo(at.copy(folder = folder.id)) },
                                padding = PaddingValues(horizontal = 14.dp, vertical = 12.dp),
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    Box(
                                        modifier =
                                            Modifier.size(36.dp)
                                                .clip(RoundedCornerShape(9.dp))
                                                .background(colors.ochre.copy(alpha = 0.14f)),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(Icons.Default.Folder, null, tint = colors.ochre, modifier = Modifier.size(20.dp))
                                    }
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            folder.title,
                                            style = MaterialTheme.typography.bodyLarge,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        if (folder.metadata.builtin != null) {
                                            Text("Built-in", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                                        }
                                    }
                                }
                            }
                        }
                    }

                    if (!rows.isNullOrEmpty()) {
                        item(key = "hdr-files") {
                            SectionLabel(if (files.total > 1) "${"%,d".format(Locale.ENGLISH, files.total)} files" else "1 file")
                        }
                        items(rows, key = { it.id }) { f ->
                            val mime = f.metadata.mime.orEmpty()
                            val isImg = mime.startsWith("image/")
                            ArzaCard(onClick = { onOpenFile(f.id) }, padding = PaddingValues(horizontal = 12.dp, vertical = 10.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    if (isImg) {
                                        AsyncImage(
                                            model = app.api.thumbUrl(f.id, f.version.toString()),
                                            contentDescription = f.title,
                                            contentScale = ContentScale.Crop,
                                            modifier = Modifier.size(42.dp).clip(RoundedCornerShape(8.dp)),
                                        )
                                    } else {
                                        Box(
                                            modifier =
                                                Modifier.size(42.dp)
                                                    .clip(RoundedCornerShape(8.dp))
                                                    .background(colors.surfaceRaised)
                                                    .border(1.dp, colors.border, RoundedCornerShape(8.dp)),
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Icon(
                                                Icons.AutoMirrored.Filled.InsertDriveFile,
                                                null,
                                                tint = colors.slate,
                                                modifier = Modifier.size(20.dp),
                                            )
                                        }
                                    }
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            f.title,
                                            style = MaterialTheme.typography.bodyMedium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        val details =
                                            listOfNotNull(
                                                fileType(f.title, mime).ifEmpty { null },
                                                f.metadata.size?.takeIf { it > 0 }?.let(::formatBytes),
                                                formatRelativeTime(f.updatedAt).takeIf { it.isNotBlank() },
                                            )
                                        Text(
                                            details.joinToString(" · "),
                                            style = MaterialTheme.typography.bodySmall,
                                            color = colors.mutedText,
                                        )
                                    }
                                    if (f.locked) {
                                        Icon(
                                            Icons.Default.Lock,
                                            contentDescription = "Hidden from AI",
                                            tint = colors.subtleText,
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }

                    val why = files.error ?: foldersError
                    if (why != null) {
                        item(key = "files-error") {
                            if (rows.isNullOrEmpty() && childFolders.isEmpty()) ErrorState(why, onRetry = { reloads++ })
                            else InlineNotice(why) { reloads++ }
                        }
                    } else if (rows == null || fileFolders == null) {
                        item(key = "loading") { LoadingState() }
                    } else if (at.folder != null && curFolder == null) {
                        item(key = "gone") {
                            EmptyPlaceholder(
                                icon = Icons.Default.Folder,
                                title = "This folder no longer exists",
                                subtitle = "What was in it was deleted along with it.",
                                action = { OutlinedButton(onClick = { onGo(at.copy(folder = null)) }) { Text("All files") } },
                            )
                        }
                    } else if (childFolders.isEmpty() && rows.isEmpty()) {
                        item(key = "empty-files") {
                            EmptyPlaceholder(
                                icon = Icons.Default.Folder,
                                title = if (at.folder == null) "No files yet" else "This folder is empty",
                                subtitle = "Upload anything from your phone.",
                                action = { Button(onClick = { pickFile.launch(arrayOf("*/*")) }) { Text("Upload files") } },
                            )
                        }
                    }
                }
            }
        }
    }

    if (naming) {
        val isAlbum = section == ALBUMS_OF_PHOTOS
        NameDialog(
            title = if (isAlbum) "New album" else "New folder",
            initial = "",
            action = "Create",
            onDismiss = { naming = false },
            onDone = { name ->
                naming = false
                app.scope.launch {
                    val parent = if (isAlbum) photosRootId.ifBlank { null } else at.folder
                    if (app.editing.create(NewFileFolder(title = name, parentId = parent)) != null) app.touched()
                }
            },
        )
    }
}

private fun photosCount(n: Int) = if (n == 1) "1 photo" else "${"%,d".format(Locale.ENGLISH, n)} photos"

@Composable
fun FileDetailSheet(
    fileId: String,
    onClose: () -> Unit,
    onOpenEntity: (Entity) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current

    var file by remember { mutableStateOf<FileEntity?>(null) }
    var links by remember { mutableStateOf<EntityLinks?>(null) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var missing by remember { mutableStateOf<String?>(null) }
    var reloads by remember { mutableIntStateOf(0) }

    LaunchedEffect(fileId, reloads) {
        missing = null
        attempt { app.api.getItem(fileId) }
            .onSuccess { file = it as? FileEntity }
            .onFailure { missing = if (it is ApiException && it.code == 404) "This file no longer exists." else it.userMessage() }
        attempt { app.api.getEntityLinks(fileId) }.onSuccess { links = it }
    }

    val f = file
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (f == null) {
            missing?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
            return
        }
        val mime = f.metadata.mime.orEmpty()
        val isImg = mime.startsWith("image/")
        Text(f.title, style = MaterialTheme.typography.titleLarge)
        Text(
            listOfNotNull(fileType(f.title, mime).ifEmpty { null }, f.metadata.size?.takeIf { it > 0 }?.let(::formatBytes))
                .joinToString(" · "),
            style = MaterialTheme.typography.bodySmall,
            color = colors.mutedText,
        )
        if (isImg) {
            AsyncImage(
                model = app.api.previewUrl(f.id, f.version.toString()),
                contentDescription = f.title,
                contentScale = ContentScale.Fit,
                modifier = Modifier.fillMaxWidth().height(220.dp).clip(RoundedCornerShape(12.dp)).background(colors.surfaceRaised),
            )
        }
        if (error.isNotBlank()) {
            Text(error, style = MaterialTheme.typography.bodySmall, color = colors.rubric)
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(
                enabled = !busy,
                modifier = Modifier.weight(1f),
                onClick = {
                    busy = true
                    error = ""
                    scope.launch {
                        attempt {
                            downloadAndShareFile(context, app, f.id, f.title, mime, f.version.toString(), viewOnly = true)
                        }
                            .onFailure { error = it.userMessage() }
                        busy = false
                    }
                },
            ) {
                Icon(Icons.AutoMirrored.Filled.OpenInNew, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Open")
            }
            OutlinedButton(
                enabled = !busy,
                modifier = Modifier.weight(1f),
                onClick = {
                    busy = true
                    error = ""
                    scope.launch {
                        attempt {
                            downloadAndShareFile(context, app, f.id, f.title, mime, f.version.toString(), viewOnly = false)
                        }
                            .onFailure { error = it.userMessage() }
                        busy = false
                    }
                },
            ) {
                Icon(Icons.Default.Share, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Share")
            }
            OutlinedButton(
                enabled = !busy,
                onClick = {
                    busy = true
                    scope.launch {
                        if (remove(app, f.id, f.title)) onClose()
                        busy = false
                    }
                },
            ) {
                Icon(Icons.Default.Delete, contentDescription = "Delete", tint = colors.rubric, modifier = Modifier.size(18.dp))
            }
        }
        EntityLinksCard(links = links, onOpenEntity = onOpenEntity)
    }
}
