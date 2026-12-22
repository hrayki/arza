package app.arza.ui

import android.net.Uri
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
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
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.backup.PhotoBackup
import app.arza.data.Entity
import app.arza.data.EntityLinks
import app.arza.data.EntityType
import app.arza.data.FileEntity
import app.arza.data.FileFolderEntity
import app.arza.data.FileKind
import app.arza.data.NewFileFolder
import app.arza.data.PhotoAlbum
import app.arza.data.PhotoItem
import app.arza.data.userMessage
import coil3.compose.AsyncImage
import java.time.ZoneId
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VaultTab(
    refreshSignal: Int,
    onOpenSettings: () -> Unit,
    onOpenViewer: (List<PhotoItem>, Int) -> Unit,
    onOpenEntity: (Entity) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val backupStatus by PhotoBackup.status.collectAsState()

    var section by rememberSaveable { mutableIntStateOf(0) }
    var photosRootId by remember { mutableStateOf("") }
    var photos by remember { mutableStateOf<List<PhotoItem>>(emptyList()) }
    var albums by remember { mutableStateOf<List<PhotoAlbum>>(emptyList()) }
    var years by remember { mutableStateOf<List<Int>>(emptyList()) }
    var onThisDay by remember { mutableStateOf<List<PhotoItem>>(emptyList()) }
    var nextCursor by remember { mutableStateOf<String?>(null) }
    var favouritesOnly by rememberSaveable { mutableStateOf(false) }
    var selectedYear by rememberSaveable { mutableStateOf<Int?>(null) }
    var openAlbum by remember { mutableStateOf<PhotoAlbum?>(null) }
    var loadingPhotos by remember { mutableStateOf(true) }
    var uploading by remember { mutableStateOf(false) }

    var fileFolders by remember { mutableStateOf<List<FileFolderEntity>>(emptyList()) }
    var files by remember { mutableStateOf<List<FileEntity>>(emptyList()) }
    var currentFolderId by rememberSaveable { mutableStateOf<String?>(null) }
    var photosError by remember { mutableStateOf<String?>(null) }
    var filesError by remember { mutableStateOf<String?>(null) }
    var photoReloads by remember { mutableIntStateOf(0) }
    var fileReloads by remember { mutableIntStateOf(0) }
    var selectedFileId by remember { mutableStateOf<String?>(null) }
    var showNewFolderDialog by remember { mutableStateOf(false) }
    var newFolderTitle by remember { mutableStateOf("") }

    fun loadPhotos(reset: Boolean = true) {
        scope.launch {
            if (reset) loadingPhotos = true
            runCatching {
                app.api.listPhotos(
                    albumId = openAlbum?.id,
                    favourite = favouritesOnly,
                    year = selectedYear,
                    cursor = if (reset) null else nextCursor,
                    limit = 90,
                )
            }
                .onSuccess { page ->
                    if (page.rootId.isNotBlank()) photosRootId = page.rootId
                    photos = if (reset) page.photos else (photos + page.photos).distinctBy { it.id }
                    if (openAlbum == null) {
                        albums = page.albums
                        years = page.years
                    }
                    nextCursor = page.nextCursor
                    photosError = null
                }
                .onFailure { photosError = it.userMessage() }
            if (reset && openAlbum == null && !favouritesOnly && selectedYear == null) {
                runCatching { app.api.listPhotosOnThisDay(ZoneId.systemDefault().id) }.onSuccess { onThisDay = it }
            }
            loadingPhotos = false
        }
    }

    fun loadFiles() {
        scope.launch {
            runCatching {
                val list =
                    app.api.listEntities(
                        type = listOf(EntityType.File),
                        parentId = currentFolderId,
                        rootOnly = currentFolderId == null,
                        limit = 250,
                    )
                app.api.listAll<FileFolderEntity>() to list.filterIsInstance<FileEntity>()
            }
                .onSuccess { (f, list) ->
                    fileFolders = f
                    files = list
                    filesError = null
                }
                .onFailure { filesError = it.userMessage() }
        }
    }

    LaunchedEffect(refreshSignal, favouritesOnly, selectedYear, openAlbum, photoReloads) { loadPhotos(reset = true) }
    LaunchedEffect(refreshSignal, currentFolderId, section, fileReloads) { if (section == 2) loadFiles() }

    BackHandler(enabled = (section == 1 && openAlbum != null) || (section == 2 && currentFolderId != null)) {
        if (section == 1) openAlbum = null else currentFolderId = fileFolders.firstOrNull { it.id == currentFolderId }?.parentId
    }

    fun uploadUris(uris: List<Uri>, folderId: String?) {
        if (uris.isEmpty()) return
        scope.launch {
            uploading = true
            val errors = uris.mapNotNull { u -> runCatching { app.api.uploadUri(context, u, folderId) }.exceptionOrNull() }
            uploading = false
            if (errors.size == 1 && uris.size == 1) app.notify(errors.single().userMessage())
            else if (errors.isNotEmpty()) app.notify("${errors.size} of ${uris.size} couldn't be uploaded")
            if (section == 2) loadFiles() else loadPhotos(reset = true)
        }
    }

    val pickPhotos =
        rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia(20)) { uris ->
            val target = openAlbum?.id ?: photosRootId.ifBlank { null }
            uploadUris(uris, target)
        }

    val pickFile =
        rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris -> uploadUris(uris, currentFolderId) }

    Column(modifier = Modifier.fillMaxSize()) {
        Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) {
            SegmentedPills(
                options = listOf("Photos", "Albums", "Files"),
                selectedIndex = section,
                onSelect = {
                    section = it
                    if (it != 1) openAlbum = null
                },
            )
        }

        if (uploading) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.azurite)
                Text("Uploading to your library...", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
            }
        }

        when {
            section == 0 || (section == 1 && openAlbum != null) -> {
                if (openAlbum != null) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IconButton(onClick = { openAlbum = null }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to albums")
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            Text(openAlbum!!.title, style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp))
                            Text("${photos.size} items", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                        }
                        IconButton(
                            onClick = { pickPhotos.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo)) }
                        ) {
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
                                onClick = {
                                    pickPhotos.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
                                },
                            ) {
                                Icon(Icons.Default.CloudUpload, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("Upload")
                            }
                        }
                    }
                }

                LazyVerticalGrid(
                    columns = GridCells.Fixed(3),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 6.dp, bottom = 104.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    if (openAlbum == null && !favouritesOnly && selectedYear == null) {
                        item(span = { GridItemSpan(3) }, key = "backup-strip") {
                            ArzaCard(
                                onClick = { if (backupStatus.enabled) PhotoBackup.backupNow(context) else onOpenSettings() },
                                padding = PaddingValues(horizontal = 14.dp, vertical = 10.dp),
                                modifier = Modifier.padding(bottom = 6.dp),
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                    Icon(
                                        Icons.Default.CloudUpload,
                                        null,
                                        tint = if (backupStatus.enabled) colors.earth else colors.azurite,
                                        modifier = Modifier.size(20.dp),
                                    )
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            if (backupStatus.running) "Backing up camera roll..."
                                            else if (backupStatus.enabled) "Auto-backup is on" else "Back up your camera roll",
                                            style = MaterialTheme.typography.titleSmall,
                                        )
                                        Text(
                                            if (backupStatus.enabled)
                                                backupStatus.lastMessage.ifBlank {
                                                    "${backupStatus.uploadedCount} photos synced to your server"
                                                }
                                            else "Automatically upload new DCIM photos & videos over Wi-Fi",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = colors.mutedText,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                    Text(
                                        if (backupStatus.enabled) "Run" else "Set up",
                                        style = MaterialTheme.typography.labelLarge,
                                        color = colors.azurite,
                                    )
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

                    if (photosError != null) {
                        item(span = { GridItemSpan(3) }, key = "photos-error") {
                            if (photos.isEmpty()) ErrorState(photosError!!, onRetry = { photoReloads++ })
                            else InlineNotice(photosError!!) { photoReloads++ }
                        }
                    }
                    if (!loadingPhotos && photos.isEmpty() && photosError == null) {
                        item(span = { GridItemSpan(3) }, key = "empty-photos") {
                            EmptyPlaceholder(
                                icon = Icons.Default.PhotoLibrary,
                                title = if (favouritesOnly) "No favourites yet" else "No photos yet",
                                subtitle =
                                    if (favouritesOnly) "Tap the heart in the viewer to mark favourite shots."
                                    else "Upload photos or enable automatic camera roll backup.",
                                action = {
                                    Button(
                                        onClick = {
                                            pickPhotos.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
                                        }
                                    ) {
                                        Text("Upload photos")
                                    }
                                },
                            )
                        }
                    } else {
                        itemsIndexed(photos, key = { _, p -> p.id }) { idx, photo ->
                            if (idx >= photos.size - 12 && nextCursor != null) {
                                LaunchedEffect(nextCursor) { loadPhotos(reset = false) }
                            }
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

            section == 1 -> {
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
                            Text("${albums.size} albums", style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                            OutlinedButton(
                                onClick = {
                                    newFolderTitle = ""
                                    showNewFolderDialog = true
                                }
                            ) {
                                Icon(Icons.Default.CreateNewFolder, null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("New album")
                            }
                        }
                    }
                    if (albums.isEmpty()) {
                        item(span = { GridItemSpan(2) }, key = "empty-albums") {
                            EmptyPlaceholder(
                                icon = Icons.Default.PhotoLibrary,
                                title = "No photo albums yet",
                                subtitle = "Create an album inside Photos to group trips and events.",
                            )
                        }
                    } else {
                        items(albums, key = { it.id }) { album ->
                            ArzaCard(
                                onClick = { openAlbum = album },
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
                                        if (album.count == 1) "1 photo" else "${album.count} photos",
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
                val curFolder = fileFolders.firstOrNull { it.id == currentFolderId }
                val childFolders = fileFolders.filter { it.parentId == currentFolderId }.sortedBy { it.title.lowercase() }

                LazyColumn(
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
                            if (curFolder != null) {
                                IconButton(onClick = { currentFolderId = curFolder.parentId }) {
                                    Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Up")
                                }
                            }
                            Text(
                                curFolder?.title ?: "All files",
                                style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp),
                                modifier = Modifier.weight(1f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            IconButton(
                                onClick = {
                                    newFolderTitle = ""
                                    showNewFolderDialog = true
                                }
                            ) {
                                Icon(Icons.Default.CreateNewFolder, contentDescription = "New folder", tint = colors.mutedText)
                            }
                            IconButton(onClick = { pickFile.launch(arrayOf("*/*")) }) {
                                Icon(Icons.Default.UploadFile, contentDescription = "Upload file", tint = colors.azurite)
                            }
                        }
                    }

                    if (childFolders.isNotEmpty()) {
                        item(key = "hdr-folders") { SectionLabel("Folders") }
                        items(childFolders, key = { "fld-${it.id}" }) { folder ->
                            ArzaCard(
                                onClick = { currentFolderId = folder.id },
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

                    if (files.isNotEmpty()) {
                        item(key = "hdr-files") { SectionLabel("Files") }
                        items(files, key = { it.id }) { f ->
                            val mime = f.metadata.mime.orEmpty()
                            val isImg = mime.startsWith("image/")
                            ArzaCard(onClick = { selectedFileId = f.id }, padding = PaddingValues(horizontal = 12.dp, vertical = 10.dp)) {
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
                                                mime.substringAfter('/').takeIf { it.isNotBlank() }?.uppercase(),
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
                                            contentDescription = "Locked",
                                            tint = colors.rubric,
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }

                    if (filesError != null) {
                        item(key = "files-error") {
                            if (files.isEmpty() && childFolders.isEmpty()) ErrorState(filesError!!, onRetry = { fileReloads++ })
                            else InlineNotice(filesError!!) { fileReloads++ }
                        }
                    }
                    if (childFolders.isEmpty() && files.isEmpty() && filesError == null) {
                        item(key = "empty-files") {
                            EmptyPlaceholder(
                                icon = Icons.Default.Folder,
                                title = "Empty folder",
                                subtitle = "Upload documents, PDFs, or archives right from your phone.",
                                action = { Button(onClick = { pickFile.launch(arrayOf("*/*")) }) { Text("Upload file") } },
                            )
                        }
                    }
                }
            }
        }
    }

    if (showNewFolderDialog) {
        val isAlbum = section == 1
        AlertDialog(
            onDismissRequest = { showNewFolderDialog = false },
            title = { Text(if (isAlbum) "New album" else "New folder", style = MaterialTheme.typography.titleLarge) },
            text = {
                OutlinedTextField(
                    value = newFolderTitle,
                    onValueChange = { newFolderTitle = it },
                    label = { Text(if (isAlbum) "Album name" else "Folder name") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                Button(
                    enabled = newFolderTitle.isNotBlank(),
                    onClick = {
                        val name = newFolderTitle.trim()
                        showNewFolderDialog = false
                        scope.launch {
                            val parent = if (isAlbum) photosRootId.ifBlank { null } else currentFolderId
                            runCatching { app.api.createEntity(NewFileFolder(title = name, parentId = parent)) }
                                .onSuccess { if (isAlbum) loadPhotos(reset = true) else loadFiles() }
                                .onFailure { app.notify(it.userMessage()) }
                        }
                    },
                ) {
                    Text("Create")
                }
            },
            dismissButton = { TextButton(onClick = { showNewFolderDialog = false }) { Text("Cancel") } },
        )
    }

    selectedFileId?.let { fid ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { selectedFileId = null },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            FileDetailSheet(
                fileId = fid,
                onDismiss = { selectedFileId = null },
                onChanged = {
                    selectedFileId = null
                    loadFiles()
                },
                onOpenEntity = {
                    selectedFileId = null
                    onOpenEntity(it)
                },
            )
        }
    }
}

@Composable
fun FileDetailSheet(
    fileId: String,
    onDismiss: () -> Unit,
    onChanged: () -> Unit,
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

    LaunchedEffect(fileId) {
        runCatching { app.api.getItem(fileId) }.onSuccess { file = it as? FileEntity }
        runCatching { app.api.getEntityLinks(fileId) }.onSuccess { links = it }
    }

    val f = file
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (f == null) {
            Box(Modifier.fillMaxWidth().height(120.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.azurite)
            }
            return
        }
        val mime = f.metadata.mime.orEmpty()
        val isImg = mime.startsWith("image/")
        Text(f.title, style = MaterialTheme.typography.titleLarge)
        Text(
            listOfNotNull(f.metadata.mime, f.metadata.size?.takeIf { it > 0 }?.let(::formatBytes)).joinToString(" · "),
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
                        runCatching {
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
                        runCatching {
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
                        if (deleteWithUndo(app, f.id, f.title)) onChanged()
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
