package app.arza.ui

import android.content.Context
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.edit
import app.arza.arza
import app.arza.backup.Access
import app.arza.data.FileFolderEntity
import app.arza.data.PhotoView
import coil3.compose.AsyncImage
import java.time.LocalDate

private enum class PhotosShown(val label: String) {
    All("All"),
    Favourites("Favourites"),
    Albums("Albums"),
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
fun PhotosScreen(
    at: Screen.Photos,
    onTurn: (Screen.Photos) -> Unit,
    onShow: (Screen) -> Unit,
    onUp: (album: String?) -> Unit,
    onView: (Viewing) -> Unit,
    onGo: (Place) -> Unit,
) {
    val sap = LocalArzaColors.current.sap
    val pick = rememberPhotoPicker(at.album)
    var naming by rememberSaveable { mutableStateOf(false) }
    val upload = PageAct(UPLOAD_PHOTOS, "Upload photos", Lucide.Images, sap, pick)
    val fresh = PageAct("album", "New album", Lucide.FolderPlus, sap) { naming = true }
    if (at.albums) Adds(fresh, upload) else Adds(upload, fresh)

    when {
        at.album != null -> AlbumPhotos(at.album, pick, onShow, onUp, onView, onGo)
        at.loose -> LoosePhotos({ onUp(null) }, onView)
        else -> {
            val shown = if (at.albums) PhotosShown.Albums else if (at.favourites) PhotosShown.Favourites else PhotosShown.All
            Column(Modifier.fillMaxSize()) {
                PageTabs(
                    PhotosShown.entries.map { it to it.label },
                    shown,
                    { onTurn(Screen.Photos(albums = it == PhotosShown.Albums, favourites = it == PhotosShown.Favourites)) },
                    Modifier.padding(top = 4.dp),
                )
                when (shown) {
                    PhotosShown.All ->
                        key("all") {
                            PhotoTimeline(
                                PhotoView(),
                                onView,
                                above =
                                    mapOf(
                                        "backup" to { BackupLine { onShow(settingAt(SettingRow.Backup)) } },
                                        "on this day" to { OnThisDay(onView) },
                                    ),
                            ) {
                                Teach(
                                    "No photos yet",
                                    "Arza sorts your photos and videos by the day they were taken. Pictures you put in the Photos folder of Files show here too.",
                                ) {
                                    TeachButton(Lucide.Images, "Upload photos", pick)
                                }
                            }
                        }
                    PhotosShown.Favourites ->
                        key("favourites") {
                            PhotoTimeline(PhotoView(favourites = true), onView) {
                                Teach("No favourites yet", "Open a photo and press its heart, or select a few and favourite them together.")
                            }
                        }
                    PhotosShown.Albums -> Albums(onShow) { naming = true }
                }
            }
        }
    }
    if (naming) NewAlbumDialog({ naming = false }, inside = at.album) { onShow(Screen.Photos(it.id)) }
}

@Composable
private fun LoosePhotos(onUp: () -> Unit, onView: (Viewing) -> Unit) =
    PhotoTimeline(
        PhotoView(loose = true),
        onView,
        above =
            mapOf(
                "head" to
                    {
                        Row(Modifier.padding(bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                            Box(Modifier.width(36.dp)) { BackIcon(onUp, "Up") }
                            Text("In no album", style = MaterialTheme.typography.headlineSmall, modifier = Modifier.semantics { heading() })
                        }
                    }
            ),
    ) {
        Quiet("Every photo is in an album.")
    }

@Composable
private fun AlbumPhotos(
    id: String,
    onUpload: () -> Unit,
    onShow: (Screen) -> Unit,
    onUp: (album: String?) -> Unit,
    onView: (Viewing) -> Unit,
    onGo: (Place) -> Unit,
) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.item(id))
    val item by answer.now.collectAsState()
    val all by rememberAnswer(app.questions.albums).now.collectAsState()
    val folders by rememberAnswer(app.questions.fileFolders).now.collectAsState()
    var naming by rememberSaveable { mutableStateOf(false) }
    val album = item.value as? FileFolderEntity
    if (item.problem?.gone == true || (item.value != null && album == null)) return Missing("album", Place.Photos, onGo)
    val inside = all.value?.albums.orEmpty().filter { it.parentId == id }
    val above = pathTo(folders.value.orEmpty(), album?.parentId).filter { it.metadata.builtin == null }
    val up = { onUp(above.lastOrNull()?.id) }
    PhotoTimeline(
        PhotoView(album = id),
        onView,
        above =
            mapOf(
                "head" to
                    {
                        FolderHead(album, above, gone = false, up, onOpen = { onShow(Screen.Photos(it.id)) }) {
                            if (album == null) return@FolderHead
                            Item("Rename", Lucide.PenLine) { naming = true }
                            HideOrDelete(album, "Hide album from AI", onGone = up)
                        }
                    },
                "inside" to
                    {
                        Column(Modifier.padding(bottom = 6.dp)) {
                            for (pair in inside.chunked(2)) Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                for (one in pair) AlbumTile(one.title, one.count, one.coverId, one.coverVersion, Modifier.weight(1f)) {
                                    onShow(Screen.Photos(one.id))
                                }
                                if (pair.size == 1) Spacer(Modifier.weight(1f))
                            }
                        }
                    },
            ),
    ) {
        if (inside.isEmpty())
            Teach("Nothing in this album yet", "Upload photos into it, or select some among all your photos and move them here.") {
                TeachButton(Lucide.Images, "Upload photos", onUpload)
            }
    }
    if (naming && album != null) RenameDialog(album, "Rename album") { naming = false }
}

@Composable
private fun AlbumTile(title: String, count: Int, cover: String?, version: String?, modifier: Modifier = Modifier, onOpen: () -> Unit) {
    Column(modifier.clip(CardShape).clickable(onClick = onOpen).padding(bottom = 18.dp)) {
        AlbumPicture(cover, version, Modifier.fillMaxWidth().aspectRatio(1f))
        Text(
            title.ifBlank { "Untitled" },
            style = MaterialTheme.typography.titleMedium,
            maxLines = nameLines(),
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 8.dp),
        )
        Text(plural(count, "photo"), style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
    }
}

@Composable
private fun Albums(onShow: (Screen) -> Unit, onNew: () -> Unit) {
    val app = LocalContext.current.arza
    val answer = rememberAnswer(app.questions.albums)
    val now by answer.now.collectAsState()
    val loose by rememberAnswer(app.questions.loosePhotos).now.collectAsState()
    val grid = rememberLazyGridState()
    ToTop { grid.animateScrollToItem(0) }
    LazyVerticalGrid(
        GridCells.Adaptive(150.dp),
        Modifier.fillMaxSize(),
        grid,
        contentPadding = pagePadding(if (now.value?.albums?.isEmpty() == true) 2 else 14),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        fun whole(key: String, content: @Composable () -> Unit) = item(key = key, span = { GridItemSpan(maxLineSpan) }) { content() }
        top { OutOfDate(answer, now) }
        val meta = now.value ?: return@LazyVerticalGrid whole("waiting") { NotYet(answer, now) }
        val albums = meta.albums.filter { (it.parentId ?: meta.rootId) == meta.rootId }
        val left = loose.value?.total ?: 0
        if (albums.isEmpty() && left == 0)
            whole("none") {
                Teach("No albums yet", "An album is a folder in Photos. Make one, then move photos into it.") {
                    TeachButton(Lucide.FolderPlus, "New album", onNew)
                }
            }
        items(albums, key = { it.id }) { one ->
            AlbumTile(one.title, one.count, one.coverId, one.coverVersion) { onShow(Screen.Photos(one.id)) }
        }
        if (left > 0)
            item(key = "loose") {
                val first = loose.value?.photos?.firstOrNull()
                AlbumTile("In no album", left, first?.id, first?.version) { onShow(Screen.Photos(loose = true)) }
            }
    }
}

@Composable
private fun BackupLine(onOpen: () -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    val backup by app.backup.now.collectAsState()
    val prefs = remember { context.getSharedPreferences("home", Context.MODE_PRIVATE) }
    var hushed by remember { mutableStateOf(prefs.getBoolean("no backup line", false)) }
    val says =
        if (backup.on) backupTrouble(backup) ?: "Only some of this phone's photos are backed up.".takeIf { backup.access == Access.Some }
        else "This phone's photos aren't backed up.".takeIf { !hushed }
    if (says == null) return
    Row(verticalAlignment = Alignment.CenterVertically) {
        Row(
            Modifier.weight(1f).clip(RowShape).clickable(onClick = onOpen).heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(Lucide.CloudUpload, null, tint = colors.mutedText, modifier = Modifier.size(16.dp))
            Text(
                says,
                style = MaterialTheme.typography.bodySmall,
                color = if (backup.on && backup.failed.isNotEmpty()) colors.rubric else colors.mutedText,
                modifier = Modifier.weight(1f, fill = false),
            )
            if (!backup.on) Text("Set it up", style = MaterialTheme.typography.labelLarge)
        }
        if (!backup.on)
            BarIcon(Lucide.X, "Don't show this again") {
                prefs.edit { putBoolean("no backup line", true) }
                hushed = true
            }
    }
}

private const val MOST_OF_A_YEAR = 24

@Composable
private fun OnThisDay(onView: (Viewing) -> Unit) {
    val app = LocalContext.current.arza
    val now by rememberAnswer(app.questions.onThisDay).now.collectAsState()
    val zone = rememberOwnersZone()
    val years =
        remember(now.value, zone) {
            now.value.orEmpty().groupBy { momentIn(it.takenAt, zone)?.year }.mapNotNull { (year, photos) -> year?.let { it to photos } }
        }
    if (years.isEmpty()) return
    val today = LocalDate.now().year
    Column(Modifier.padding(top = 4.dp, bottom = 4.dp)) {
        SectionTitle("On this day")
        Sideways(Modifier.bleed(PageMargin), Arrangement.spacedBy(12.dp), PaddingValues(horizontal = PageMargin)) {
            for ((year, photos) in years) {
                val shown = photos.take(MOST_OF_A_YEAR)
                Box(Modifier.size(grown(128.dp), 160.dp).clip(CardShape).clickable { onView(Viewing.Some(shown, shown[0].id)) }) {
                    AsyncImage(
                        app.api.thumbUrl(shown[0].id, shown[0].version),
                        null,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize().background(LocalArzaColors.current.muted),
                    )
                    Column(
                        Modifier.align(Alignment.BottomStart)
                            .fillMaxWidth()
                            .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.75f))))
                            .padding(start = 12.dp, end = 8.dp, top = 40.dp, bottom = 10.dp)
                    ) {
                        Text(yearsAgo(year, today), style = MaterialTheme.typography.titleMedium, color = Color.White)
                        Text(plural(shown.size, "photo"), style = MaterialTheme.typography.bodySmall, color = Color.White)
                    }
                }
            }
        }
    }
}
