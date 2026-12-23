package app.arza.ui

import android.webkit.MimeTypeMap
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.FileKind
import app.arza.data.LiveTopic
import app.arza.data.PhotoItem
import app.arza.data.PhotoView
import app.arza.data.Problem
import app.arza.data.RotatePhotoRequest
import app.arza.data.attempt
import app.arza.data.userMessage
import coil3.compose.AsyncImage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable
sealed interface Viewing {
    val id: String

    @Serializable data class Some(val photos: List<PhotoItem>, override val id: String) : Viewing

    @Serializable data class All(val view: PhotoView, override val id: String, val month: String) : Viewing
}

private interface PhotoSource {
    val size: Int?

    fun at(place: Int): PhotoItem?

    fun placeOf(id: String): Int?

    fun near(place: Int) {}

    fun put(photo: PhotoItem) {}

    fun leaveOut(id: String) {}

    fun monthAt(place: Int): String? = null

    fun problemAt(place: Int): Problem? = null

    fun again(place: Int) {}

    val problem: Problem?
        get() = null

    fun lacks(id: String): Boolean = placeOf(id) == null
}

private class Some(photos: List<PhotoItem>) : PhotoSource {
    private var photos by mutableStateOf(photos)
    private val left = mutableMapOf<String, Int>()

    override val size: Int
        get() = photos.size

    override fun at(place: Int) = photos.getOrNull(place)

    override fun placeOf(id: String) = photos.indexOfFirst { it.id == id }.takeIf { it >= 0 }

    override fun put(photo: PhotoItem) {
        val back = left.remove(photo.id)
        photos =
            if (back != null) photos.toMutableList().apply { add(minOf(back, size), photo) }
            else photos.map { if (it.id == photo.id) photo else it }
    }

    override fun leaveOut(id: String) {
        left[id] = placeOf(id) ?: return
        photos = photos.filterNot { it.id == id }
    }
}

private class All(private val own: PhotoMonths, private val first: String) : PhotoSource {
    private val starts by derivedStateOf { own.months.orEmpty().runningFold(0) { at, month -> at + month.count } }

    override val size: Int?
        get() = own.months?.sumOf { it.count }

    private fun partAt(place: Int): Int {
        val at = starts.binarySearch(place, 0, maxOf(0, starts.size - 1))
        return if (at >= 0) at else -at - 2
    }

    override fun at(place: Int): PhotoItem? {
        val part = partAt(place)
        val month = own.months?.getOrNull(part) ?: return null
        return own.photos(month.month)?.getOrNull(place - starts[part])
    }

    override fun placeOf(id: String): Int? {
        own.months.orEmpty().forEachIndexed { part, month ->
            val at = own.photos(month.month)?.indexOfFirst { it.id == id } ?: -1
            if (at >= 0) return starts[part] + at
        }
        return null
    }

    override fun near(place: Int) {
        val months = own.months ?: return
        val part = if (place < 0) months.indexOfFirst { it.month == first } else partAt(place)
        own.want((part - 1..part + 1).mapNotNull { months.getOrNull(it)?.month }.toSet())
    }

    override fun put(photo: PhotoItem) = own.put(photo)

    override fun leaveOut(id: String) = own.leaveOut(id)

    override fun monthAt(place: Int) = own.months?.getOrNull(partAt(place))?.month

    override fun problemAt(place: Int) = monthAt(place)?.let(own::problem)

    override fun again(place: Int) {
        if (place < 0) own.refresh() else monthAt(place)?.let(own::again)
    }

    override val problem: Problem?
        get() = if (own.months.orEmpty().any { it.month == first }) own.problem(first) else own.asked.problem

    override fun lacks(id: String): Boolean {
        val months = own.asked.takeIf { it.sure }?.value ?: return false
        return placeOf(id) == null && (months.none { it.month == first } || own.isSure(first))
    }
}

@Composable
private fun rememberSource(viewing: Viewing): PhotoSource {
    if (viewing is Viewing.Some) return remember { Some(viewing.photos) }
    val all = viewing as Viewing.All
    val months = rememberPhotoMonths(all.view)
    return remember(months) { All(months, all.month) }
}

@Composable
fun PhotoViewer(viewing: Viewing, onNow: (Viewing) -> Unit, onOpen: (String) -> Unit, onClose: (last: String?) -> Unit) {
    val source = rememberSource(viewing)
    val size = source.size
    val start = if (size == null) null else source.placeOf(viewing.id)
    DarkBars()
    Box(Modifier.fillMaxSize().background(Color.Black).pointerInput(Unit) { awaitEachGesture { awaitFirstDown().consume() } }) {
        if (size == null || start == null) LaunchedEffect(source, size) { source.near(-1) }
        var begun by remember { mutableStateOf<Int?>(null) }
        if (begun == null && start != null) begun = start
        val first = begun
        when {
            size == 0 -> LaunchedEffect(Unit) { onClose(null) }
            first == null || size == null -> Finding(source, viewing.id) { onClose(null) }
            else -> Pages(viewing, source, size, first, onNow, onOpen, onClose)
        }
    }
}

@Composable
private fun Finding(source: PhotoSource, id: String, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    BackHandler(onBack = onClose)
    if (source.lacks(id))
        LaunchedEffect(Unit) {
            app.notify("That photo isn't here any more")
            onClose()
        }
    NotLoaded(source.problem) { source.again(-1) }
    CloseViewer(onClose)
}

@Composable
private fun BoxScope.Pages(
    viewing: Viewing,
    source: PhotoSource,
    size: Int,
    first: Int,
    onNow: (Viewing) -> Unit,
    onOpen: (String) -> Unit,
    onClose: (last: String?) -> Unit,
) {
    val count by rememberUpdatedState(size)
    val pager = rememberPagerState(first) { count }
    var bare by remember { mutableStateOf(false) }
    val place = pager.currentPage.coerceAtMost(size - 1)
    val now = source.at(place)
    val following = remember { Following(viewing.id, first) }
    var shown by remember { mutableStateOf(viewing.id) }
    val here = rememberCoroutineScope()
    var busy by remember { mutableStateOf(emptySet<String>()) }
    LaunchedEffect(place, source) { source.near(place) }
    LaunchedEffect(pager) {
        snapshotFlow { pager.settledPage.takeUnless { pager.isScrollInProgress }?.let { Triple(it, source.at(it)?.id, count) } }
            .filterNotNull()
            .collect { (page, there) ->
                val moved = following.settled(page, there, source::placeOf)
                shown = following.photo
                if (moved != null) pager.scrollToPage(moved)
            }
    }
    LaunchedEffect(shown) {
        onNow(
            when (viewing) {
                is Viewing.Some -> viewing.copy(id = shown)
                is Viewing.All -> viewing.copy(id = shown, month = source.monthAt(pager.settledPage) ?: viewing.month)
            }
        )
    }
    BackHandler { onClose(shown) }
    HorizontalPager(pager, Modifier.fillMaxSize(), beyondViewportPageCount = 1) { at ->
        val photo = source.at(at) ?: return@HorizontalPager NotLoaded(source.problemAt(at)) { source.again(at) }
        key(photo.id) { PhotoPage(photo, settled = pager.settledPage == at, bare, onTap = { bare = !bare }, onClose = { onClose(shown) }) }
    }
    if (now == null) return CloseViewer { onClose(shown) }
    if (!bare) {
        ViewerTop(now) { onClose(shown) }
        ViewerActions(now, source, here, now.id in busy, { id, on -> busy = if (on) busy + id else busy - id }, onOpen)
    }
    if (now.id in busy) CircularProgressIndicator(Modifier.align(Alignment.Center).size(34.dp), color = OnDark, strokeWidth = 3.dp)
}

@Composable
private fun CloseViewer(onClose: () -> Unit) =
    IconButton(onClose, Modifier.statusBarsPadding().padding(4.dp)) {
        Icon(Lucide.X, "Close", tint = OnDark, modifier = Modifier.size(22.dp))
    }

@Composable
private fun NotLoaded(problem: Problem?, onAgain: () -> Unit) {
    Column(Modifier.fillMaxSize().padding(32.dp), Arrangement.Center, Alignment.CenterHorizontally) {
        if (problem == null) return@Column CircularProgressIndicator(Modifier.size(30.dp), color = OnDark, strokeWidth = 2.dp)
        Text("This photo can't be loaded: ${problem.why}.", color = OnDark, textAlign = TextAlign.Center)
        QuietButton(onAgain, color = OnDark) { Text("Try again") }
    }
}

@Composable
private fun PhotoPage(photo: PhotoItem, settled: Boolean, bare: Boolean, onTap: () -> Unit, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val zoom = remember(photo.id, photo.version) { Zoom() }
    if (!settled) LaunchedEffect(Unit) { zoom.reset() }
    Zoomable(zoom, onTap, onClose) {
        if (photo.kind != FileKind.Video) {
            val whole = app.api.contentUrl(photo.id, photo.version).takeIf { drawable.containsMatchIn(photo.title) }
            CloserPicture(app.api.previewUrl(photo.id, photo.version), whole, photo.title, zoom)
        } else if (settled) VideoPage(photo, bare)
        else
            AsyncImage(
                app.api.thumbUrl(photo.id, photo.version),
                photo.title,
                contentScale = ContentScale.Fit,
                modifier = Modifier.fillMaxSize(),
            )
    }
}

private val drawable = Regex("""\.(jpe?g|png|webp|gif|avif)$""", RegexOption.IGNORE_CASE)

@Composable
private fun BoxScope.VideoPage(photo: PhotoItem, bare: Boolean) {
    val app = LocalContext.current.arza
    val player = rememberFilePlayer(remember { app.api.contentUrl(photo.id, photo.version) }, sound = false, starts = true)
    val shape = player.shape.takeIf { it > 0f } ?: shapeOf(photo)
    VideoSurface(player, Modifier.aspectRatio(shape).align(Alignment.Center))
    if (!player.drawn)
        AsyncImage(app.api.thumbUrl(photo.id, photo.version), null, contentScale = ContentScale.Fit, modifier = Modifier.fillMaxSize())
    if (player.waiting) CircularProgressIndicator(Modifier.size(36.dp), color = Color.White, strokeWidth = 3.dp)
    if (bare && player.problem == null) return
    Column(
        Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(start = 12.dp, end = 12.dp, bottom = 84.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        player.problem?.let { Text(it, style = MaterialTheme.typography.bodyMedium, color = OnDark) }
        PlayingRow(player, photo.duration, OnDark, QuietOnDark, Modifier.clip(CardShape).background(Color.Black.copy(alpha = 0.5f)))
    }
}

@Composable
private fun BoxScope.ViewerTop(photo: PhotoItem, onClose: () -> Unit) {
    val app = LocalContext.current.arza
    val taken = momentIn(photo.takenAt, rememberOwnersZone())
    val albums by rememberAnswer(app.questions.albums).now.collectAsState()
    val album = albums.value?.albums?.firstOrNull { it.id == photo.albumId }?.title
    Row(
        Modifier.align(Alignment.TopCenter)
            .fillMaxWidth()
            .background(Brush.verticalGradient(listOf(Color.Black.copy(alpha = 0.75f), Color.Transparent)))
            .statusBarsPadding()
            .padding(start = 4.dp, end = 16.dp, top = 4.dp, bottom = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(onClose) { Icon(Lucide.X, "Close", tint = OnDark, modifier = Modifier.size(22.dp)) }
        Column(Modifier.weight(1f)) {
            Text(
                taken?.let { dayInWords(it.toLocalDate()) } ?: photo.title,
                style = MaterialTheme.typography.titleSmall,
                color = OnDark,
                maxLines = nameLines(),
                overflow = TextOverflow.Ellipsis,
            )
            val about = listOfNotNull(taken?.let(::timeOf), album).joinToString(" · ")
            if (about.isNotEmpty())
                Text(
                    about,
                    style = MaterialTheme.typography.bodySmall,
                    color = QuietOnDark,
                    maxLines = nameLines(),
                    overflow = TextOverflow.Ellipsis,
                )
        }
    }
}

@Composable
private fun BoxScope.ViewerActions(
    photo: PhotoItem,
    source: PhotoSource,
    here: CoroutineScope,
    busy: Boolean,
    onBusy: (id: String, on: Boolean) -> Unit,
    onOpen: (String) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    var moving by remember(photo.id) { mutableStateOf(false) }

    fun act(failed: String, scope: CoroutineScope = app.scope, work: suspend () -> Unit) {
        onBusy(photo.id, true)
        scope.launch {
            attempt { work() }.onFailure { app.notify("$failed: ${it.userMessage()}") }
            onBusy(photo.id, false)
        }
    }
    Row(
        Modifier.align(Alignment.BottomCenter)
            .fillMaxWidth()
            .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.8f))))
            .navigationBarsPadding()
            .padding(start = 8.dp, end = 8.dp, top = 22.dp, bottom = 6.dp),
        horizontalArrangement = Arrangement.SpaceEvenly,
    ) {
        val loved = photo.favourite
        ViewerAction(
            if (loved) Lucide.HeartFilled else Lucide.Heart,
            "Favourite",
            !busy,
            does = if (loved) "Remove from favourites" else "Favourite",
        ) {
            source.put(photo.copy(favourite = !loved))
            app.scope.launch { if (!app.favourite(listOf(photo), !loved)) source.put(photo) }
        }
        ViewerAction(Lucide.FolderInput, "Move", !busy, does = "Move to an album") { moving = true }
        if (photo.kind == FileKind.Image)
            ViewerAction(Lucide.RotateCw, "Turn", !busy, does = "Turn it to the right") {
                act("The photo wasn't turned") {
                    source.put(app.api.rotatePhoto(photo.id, RotatePhotoRequest(degrees = 90)))
                    app.answers.changed(LiveTopic.File)
                }
            }
        ViewerAction(Lucide.Share2, "Share", !busy) { act("It couldn't be shared", here) { app.sharePhotos(context, listOf(photo)) } }
        ViewerAction(Lucide.Trash2, "Delete", !busy) {
            act("The photo wasn't deleted") { if (app.deletePhotos(listOf(photo), source::put).isNotEmpty()) source.leaveOut(photo.id) }
        }
        Box {
            var open by remember { mutableStateOf(false) }
            ViewerAction(Lucide.Ellipsis, "More", !busy) { open = true }
            Menu(open, onClose = { open = false }) {
                Item("Save to this phone", Lucide.Download) {
                    act("It couldn't be saved") {
                        val mime = if (photo.kind == FileKind.Video) "video/*" else "image/*"
                        app.saveToPhone(context, photo.id, photo.version.orEmpty(), photo.title, mimeOf(photo.title) ?: mime)
                    }
                }
                Item("Open in Files", Lucide.FolderOpen) { onOpen(photo.id) }
            }
        }
    }
    if (moving) AlbumSheet(listOf(photo), { moving = false }, source::put)
}

private fun mimeOf(name: String) = MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substringAfterLast('.', "").lowercase())

@Composable
private fun ViewerAction(icon: ImageVector, label: String, enabled: Boolean, does: String = label, onClick: () -> Unit) {
    Column(
        Modifier.clip(RowShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .widthIn(min = 56.dp)
            .heightIn(min = 48.dp)
            .padding(vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(icon, does, tint = if (enabled) OnDark else QuietOnDark, modifier = Modifier.size(22.dp))
        if (!textIsLarge())
            Text(
                label,
                style = MaterialTheme.typography.labelSmall,
                color = QuietOnDark,
                modifier = Modifier.padding(top = 4.dp).clearAndSetSemantics {},
            )
    }
}
