package app.arza.ui

import android.util.LruCache
import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.interaction.DragInteraction
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentWidth
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.arza
import app.arza.data.FileKind
import app.arza.data.PhotoItem
import app.arza.data.PhotoView
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.data.values
import app.arza.data.with
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZoneId
import kotlin.math.abs
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.filterIsInstance
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val LINGERS = 1_400L
private const val SETTLES = 70L
private const val FAR = 60
private const val LONG = 2.5f
private val GAP = 4.dp
private val WANTED = 118.dp
private val WANTED_WIDE = 170.dp

class LastSeen {
    var photo by mutableStateOf<Viewing.All?>(null)
    val laid = Laid()
}

val LocalLastSeen = staticCompositionLocalOf { LastSeen() }

private const val MONTHS_LAID = 60

class Laid {
    private class One(val of: List<PhotoItem>, val measures: Measures, val zone: ZoneId, val part: LaidMonth)

    private val done = LruCache<String, One>(MONTHS_LAID)
    private val doing = mutableMapOf<String, List<PhotoItem>>()
    private var turn by mutableIntStateOf(0)

    fun month(name: String, month: String, photos: List<PhotoItem>, measures: Measures, zone: ZoneId, scope: CoroutineScope): LaidMonth? {
        turn
        val known = done[name]?.takeIf { it.measures == measures && it.zone == zone }
        if (known?.of === photos || photos.isEmpty()) return known?.part
        if (doing[name] !== photos) {
            doing[name] = photos
            scope.launch {
                try {
                    val part = withContext(Dispatchers.Default) { layMonth(month, photos, measures) { dayTaken(it, zone) } }
                    done.put(name, One(photos, measures, zone, part))
                    turn++
                } finally {
                    if (doing[name] === photos) doing -= name
                }
            }
        }
        return known?.part
    }
}

private fun dayTaken(photo: PhotoItem, zone: ZoneId) = momentIn(photo.takenAt, zone)?.toLocalDate()

private class Chosen {
    var photos by mutableStateOf<Map<String, PhotoItem>?>(null)

    fun turn(some: List<PhotoItem>) {
        val now = photos.orEmpty()
        photos = if (some.all { it.id in now }) now - some.map { it.id }.toSet() else now + some.associateBy { it.id }
    }

    fun leaveOut(some: List<PhotoItem>) {
        photos = photos?.minus(some.map { it.id }.toSet())
    }
}

@Composable
fun PhotoTimeline(
    view: PhotoView,
    onView: (Viewing) -> Unit,
    above: Map<String, @Composable () -> Unit> = emptyMap(),
    empty: @Composable () -> Unit,
) {
    val photos = rememberPhotoMonths(view)
    val zone = rememberOwnersZone()
    val list = rememberLazyListState()
    val chosen = remember { Chosen() }
    val months = photos.months
    val density = LocalDensity.current
    val small = MaterialTheme.typography.bodySmall
    val seen = LocalLastSeen.current
    ToTop {
        seen.photo = null
        list.animateScrollToItem(0)
    }
    BackHandler(enabled = chosen.photos != null) { chosen.photos = null }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        val wide = maxWidth > 560.dp
        val measures =
            remember(maxWidth, density, wide) {
                with(density) {
                    Measures(
                        width = constraints.maxWidth - 2 * PageMargin.roundToPx(),
                        gap = GAP.roundToPx(),
                        wanted = (if (wide) WANTED_WIDE else WANTED).roundToPx(),
                        heading = 52.dp.roundToPx().coerceAtLeast(30.sp.roundToPx() + 16.dp.roundToPx()),
                        label = small.lineHeight.roundToPx() + 8.dp.roundToPx(),
                    )
                }
            }
        val dayOf = remember(zone) { { photo: PhotoItem -> dayTaken(photo, zone) } }
        val sparse = months != null && isSparse(months)
        val scope = rememberCoroutineScope()
        val parts = months?.let { all ->
            if (sparse) {
                val gathered = all.map { photos.photos(it.month) }
                if (gathered.any { it == null }) null
                else
                    remember(gathered, measures, dayOf) {
                        listOf(layMonth(TOGETHER, gathered.filterNotNull().flatten().distinctBy { it.id }, measures, dayOf))
                    }
            } else
                all.map { one ->
                    photos.photos(one.month)?.let { seen.laid.month("${one.month} ${view.name}", one.month, it, measures, zone, scope) }
                        ?: remember(one, measures) { WaitingMonth(one.month, one.count, measures) }
                }
        }
        val timeline = remember(parts) { parts?.let(::Timeline) }
        val headers = 1 + above.size
        KeepPlace(list, timeline, headers)
        Wanting(photos, list, timeline, headers, sparse)
        LaunchedEffect(seen.photo, timeline) {
            val photo = seen.photo?.takeIf { it.view == view } ?: return@LaunchedEffect
            val line = timeline?.find(photo.id)
            if (line == null) {
                val month = timeline?.waitingFor(photo.month)
                if (month != null) list.scrollToItem(headers + month)
                return@LaunchedEffect
            }
            seen.photo = null
            val shown = list.layoutInfo.visibleItemsInfo.firstOrNull { it.index == headers + line }
            val whole = shown != null && shown.offset >= 0 && shown.offset + shown.size <= list.layoutInfo.viewportEndOffset
            if (!whole) list.scrollToItem(headers + line, -list.layoutInfo.viewportSize.height / 3)
        }

        LaunchedEffect(list, view) {
            list.interactionSource.interactions.filterIsInstance<DragInteraction.Start>().collect { seen.photo = null }
        }

        LazyColumn(Modifier.fillMaxSize(), list, contentPadding = pagePadding(2)) {
            top { OutOfDate(photos.asked, onRetry = photos::refresh) }
            above.forEach { (key, content) -> item(key) { content() } }
            if (timeline == null) return@LazyColumn item(key = "waiting") { Waiting(photos) }
            if (timeline.parts.isEmpty()) return@LazyColumn item(key = "empty") { empty() }
            items(timeline.size, key = { timeline.line(it).key }, contentType = { timeline.line(it)::class }) { at ->
                val line = timeline.line(at)
                val month = timeline.part(at).month
                val high = with(density) { line.height.toDp() }
                when (line) {
                    is PhotoLine.Month ->
                        MonthHead(
                            if (month == TOGETHER) daysTogether(timeline.parts[0] as LaidMonth, dayOf)
                            else YearMonth.parse(month).let(::monthName),
                            line.count,
                            first = at == 0,
                            own =
                                if (month == TOGETHER) months.orEmpty().flatMap { photos.photos(it.month).orEmpty() }
                                else photos.photos(month),
                            chosen,
                            Modifier.height(high),
                        )
                    is PhotoLine.Waiting -> WaitingRow(photos, month, first = line.at == 0, Modifier.height(high))
                    is PhotoLine.Row ->
                        PhotoLineRow(
                            line,
                            measures,
                            chosen,
                            Modifier.height(high),
                            alone = month == TOGETHER,
                            onDay = { day ->
                                val own =
                                    if (month == TOGETHER) months.orEmpty().flatMap { photos.photos(it.month).orEmpty() }
                                    else photos.photos(month)
                                chosen.turn(own.orEmpty().filter { dayOf(it) == day })
                            },
                        ) { photo ->
                            onView(
                                Viewing.All(
                                    view,
                                    photo.id,
                                    months.orEmpty().firstOrNull { it.month == month }?.month ?: monthOf(photo, dayOf),
                                )
                            )
                        }
                }
            }
        }
        if (timeline != null && !sparse && chosen.photos == null)
            Years(timeline, list, headers, { seen.photo = null }, Modifier.align(Alignment.TopEnd))
        chosen.photos?.let { all ->
            ChosenBar(all.values.toList(), Modifier.align(Alignment.BottomCenter), chosen::leaveOut) { chosen.photos = null }
        }
    }
}

private fun monthOf(photo: PhotoItem, dayOf: (PhotoItem) -> LocalDate?) = dayOf(photo)?.let { YearMonth.from(it).toString() }.orEmpty()

private fun daysTogether(part: LaidMonth, dayOf: (PhotoItem) -> LocalDate?): String {
    val cells = part.lines.filterIsInstance<PhotoLine.Row>().flatMap { it.cells }
    val last = cells.firstOrNull()?.let { dayOf(it.photo) } ?: return ""
    val first = cells.last().let { dayOf(it.photo) } ?: return ""
    return daysInWords(first, last)
}

@Composable
private fun Waiting(photos: PhotoMonths) {
    val problem = if (photos.months == null) photos.asked.problem else photos.trouble
    if (problem != null) ErrorState(problem.why, onRetry = photos::refresh) else LoadingState()
}

@Composable
private fun WaitingRow(photos: PhotoMonths, month: String, first: Boolean, modifier: Modifier) {
    val problem = photos.problem(month)
    Box(
        modifier.fillMaxWidth().padding(bottom = GAP).clip(PictureShape).background(LocalArzaColors.current.muted.copy(alpha = 0.6f)),
        contentAlignment = Alignment.Center,
    ) {
        if (problem != null && first)
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(
                    "These photos can't be loaded: ${problem.why}.",
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalArzaColors.current.mutedText,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(horizontal = PageMargin),
                )
                SmallButton("Try again") { photos.again(month) }
            }
    }
}

@Composable
private fun KeepPlace(list: LazyListState, timeline: Timeline?, headers: Int) {
    val was = remember { arrayOfNulls<Timeline>(1) }
    val before = was[0]
    was[0] = timeline
    if (before == null || timeline == null || before === timeline || before.size == 0 || timeline.size == 0) return
    SideEffect {
        val at = list.firstVisibleItemIndex - headers
        val line = if (at in 0 until before.size) before.line(at) else null
        if (line !is PhotoLine.Row || abs(before.size - timeline.size) <= FAR) return@SideEffect
        val now = timeline.find(line.cells[0].photo.id) ?: return@SideEffect
        if (abs(now - at) > FAR) list.requestScrollToItem(headers + now, list.firstVisibleItemScrollOffset)
    }
}

@Composable
private fun Wanting(photos: PhotoMonths, list: LazyListState, timeline: Timeline?, headers: Int, sparse: Boolean) {
    val now by rememberUpdatedState(timeline)
    val above by rememberUpdatedState(headers)
    if (sparse) LaunchedEffect(photos.months) { photos.want(photos.months.orEmpty().mapTo(hashSetOf()) { it.month }) }
    else
        LaunchedEffect(photos, photos.months) {
            snapshotFlow {
                val lines = now ?: return@snapshotFlow emptySet()
                if (lines.size == 0) return@snapshotFlow emptySet()
                val shown = list.layoutInfo.visibleItemsInfo
                val from = ((shown.firstOrNull()?.index ?: 0) - above - AHEAD).coerceIn(0, lines.size - 1)
                val to = ((shown.lastOrNull()?.index ?: 0) - above + AHEAD).coerceIn(0, lines.size - 1)
                (from..to step 2).mapTo(linkedSetOf()) { lines.part(it).month } + lines.part(to).month
            }
                .distinctUntilChanged()
                .collectLatest { near ->
                    if (list.isScrollInProgress && near.any { photos.photos(it) == null }) delay(SETTLES)
                    if (near.isNotEmpty()) photos.want(near)
                }
        }
}

private const val AHEAD = 6

@Composable
private fun MonthHead(title: String, count: Int, first: Boolean, own: List<PhotoItem>?, chosen: Chosen, modifier: Modifier) {
    val muted = LocalArzaColors.current.mutedText
    val now = chosen.photos
    Row(modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.weight(1f), verticalAlignment = Alignment.CenterVertically) {
            val style = MaterialTheme.typography.titleLarge.copy(fontFeatureSettings = "lnum")
            Text(
                title,
                style = style,
                maxLines = 1,
                autoSize = TextAutoSize.StepBased(minFontSize = 12.sp, maxFontSize = style.fontSize, stepSize = 1.sp),
                modifier = Modifier.weight(1f, fill = false).semantics { heading() },
            )
            Text(
                counted(count),
                style = MaterialTheme.typography.bodySmall,
                color = muted,
                maxLines = 1,
                modifier = Modifier.padding(start = 10.dp, top = 4.dp),
            )
        }
        if (now != null) {
            val all = !own.isNullOrEmpty() && own.all { it.id in now }
            QuietButton({ chosen.turn(own.orEmpty()) }, Modifier.offset(x = 12.dp), enabled = !own.isNullOrEmpty(), color = muted) {
                Text(if (all) "None" else "All")
            }
        } else if (first) QuietButton({ chosen.photos = emptyMap() }, Modifier.offset(x = 12.dp), color = muted) { Text("Select") }
    }
}

@Composable
private fun PhotoLineRow(
    line: PhotoLine.Row,
    m: Measures,
    chosen: Chosen,
    modifier: Modifier,
    alone: Boolean,
    onDay: (LocalDate) -> Unit,
    onOpen: (PhotoItem) -> Unit,
) {
    val muted = LocalArzaColors.current.mutedText
    val density = LocalDensity.current
    val picking = chosen.photos != null
    Layout(
        modifier = modifier.fillMaxWidth(),
        content = {
            for (cell in line.cells) PhotoTile(cell.photo, chosen, onOpen)
            for (cell in line.cells) {
                val day = cell.begins ?: continue
                val roomy = with(density) { cell.width.toDp() } > grown(150.dp)
                Text(
                    if (roomy) dayInWords(day) else if (alone) dayAndMonth(day) else weekdayAndDay(day),
                    style = MaterialTheme.typography.bodySmall,
                    color = muted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier =
                        Modifier.semantics { heading() }
                            .then(if (picking) Modifier.clickable(onClickLabel = "select the day") { onDay(day) } else Modifier),
                )
            }
        },
    ) { parts, limits ->
        val label = if (line.labelled) m.label else 0
        val high = line.height - label - m.gap
        val tiles = line.cells.mapIndexed { at, cell -> parts[at].measure(Constraints.fixed(cell.width, high)) }
        val named = line.cells.withIndex().filter { it.value.begins != null }
        val words = named.mapIndexed { at, (i) -> parts[line.cells.size + at].measure(Constraints(maxWidth = line.cells[i].width)) }
        layout(limits.maxWidth, line.height) {
            var left = 0
            val lefts = line.cells.map { cell -> left.also { left += cell.width + m.gap } }
            tiles.forEachIndexed { at, tile -> tile.place(lefts[at], label) }
            words.forEachIndexed { at, word -> word.place(lefts[named[at].index], label - word.height - m.gap) }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun PhotoTile(photo: PhotoItem, chosen: Chosen, onOpen: (PhotoItem) -> Unit) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val haptics = LocalHapticFeedback.current
    val picking = chosen.photos
    val on = picking?.containsKey(photo.id) == true
    Box(
        Modifier.clip(PictureShape)
            .background(if (on) colors.accent else colors.muted)
            .combinedClickable(
                onClickLabel = if (picking == null) "open" else if (on) "take it out" else "select",
                onLongClickLabel = "select",
                onLongClick = {
                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                    chosen.turn(listOf(photo))
                },
            ) {
                if (picking == null) onOpen(photo) else chosen.turn(listOf(photo))
            }
            .semantics {
                contentDescription = photo.title
                if (picking != null) selected = on
            }
    ) {
        Picture(
            app.api.thumbUrl(photo.id, photo.version).takeIf { photo.thumb },
            Modifier.fillMaxSize().then(if (on) Modifier.padding(9.dp).clip(PictureShape) else Modifier),
        ) {
            Icon(Lucide.Images, null, tint = colors.faint, modifier = Modifier.align(Alignment.Center).size(22.dp))
        }
        if (picking != null)
            Box(
                Modifier.padding(5.dp)
                    .size(22.dp)
                    .clip(CircleShape)
                    .background(if (on) MaterialTheme.colorScheme.onBackground else Color.Black.copy(alpha = 0.25f))
                    .border(1.5.dp, Color.White, CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                if (on) Icon(Lucide.CheckBold, null, tint = MaterialTheme.colorScheme.background, modifier = Modifier.size(12.dp))
            }
        if (photo.favourite)
            Icon(
                Lucide.HeartFilled,
                "Favourite",
                tint = Color.White,
                modifier = Modifier.align(Alignment.BottomEnd).padding(5.dp).size(15.dp),
            )
        if (photo.kind == FileKind.Video) VideoMark(photo.duration, Modifier.align(Alignment.TopEnd).padding(5.dp))
    }
}

@Composable
private fun VideoMark(length: Double?, modifier: Modifier) =
    Row(
        modifier.clip(PictureShape).background(Color.Black.copy(alpha = 0.6f)).padding(horizontal = 5.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Icon(Lucide.PlayFilled, "Video", tint = Color.White, modifier = Modifier.size(10.dp))
        if (length != null) Text(formatDuration(length), style = MaterialTheme.typography.labelSmall, color = Color.White)
    }

@Composable
private fun ChosenBar(photos: List<PhotoItem>, modifier: Modifier, onGone: (List<PhotoItem>) -> Unit, onDone: () -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val colors = LocalArzaColors.current
    var moving by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    val loved = photos.isNotEmpty() && photos.all { it.favourite }
    val ready = photos.isNotEmpty() && !busy
    val here = rememberCoroutineScope()

    fun act(scope: CoroutineScope = app.scope, work: suspend () -> Boolean) {
        busy = true
        scope.launch {
            val done = attempt { work() }.onFailure { app.notify(it.userMessage()) }.getOrDefault(false)
            busy = false
            if (done) onDone()
        }
    }
    val lift by animateDpAsState(if (LocalNoticeUp.current) grown(72.dp) else 0.dp, label = "lift")
    FlowRow(
        modifier
            .padding(bottom = lift)
            .padding(horizontal = 8.dp, vertical = 12.dp)
            .shadow(8.dp, CardShape)
            .clip(CardShape)
            .background(colors.popover)
            .border(1.dp, colors.border, CardShape)
            .padding(horizontal = 4.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            BarIcon(Lucide.X, "Stop selecting", onClick = onDone)
            if (busy)
                CircularProgressIndicator(Modifier.padding(horizontal = 24.dp).size(18.dp), color = colors.mutedText, strokeWidth = 2.dp)
            else
                Text(
                    if (photos.isEmpty()) "Pick photos" else "${counted(photos.size)} selected",
                    style = MaterialTheme.typography.labelLarge,
                    modifier = Modifier.padding(end = 8.dp).semantics { liveRegion = LiveRegionMode.Polite },
                )
        }
        val ink = MaterialTheme.colorScheme.onBackground
        Row {
            BarIcon(Lucide.FolderInput, "Move to an album", ready, ink) { moving = true }
            BarIcon(
                if (loved) Lucide.HeartFilled else Lucide.Heart,
                if (loved) "Remove from favourites" else "Favourite",
                ready,
                if (loved) colors.rubric else ink,
            ) {
                act { app.favourite(photos, !loved) }
            }
            BarIcon(Lucide.Share2, "Share", ready, ink) { act(here) { true.also { app.sharePhotos(context, photos) } } }
            BarIcon(Lucide.Trash2, "Delete", ready, colors.rubric) { act { app.deletePhotos(photos).also(onGone).size == photos.size } }
        }
    }
    if (moving) AlbumSheet(photos, { moving = false }, onMoved = onDone)
}

@Composable
private fun Years(timeline: Timeline, list: LazyListState, headers: Int, onJump: () -> Unit, modifier: Modifier) {
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    var dragged by remember { mutableStateOf<Float?>(null) }
    var visible by remember { mutableStateOf(false) }
    val moving = list.isScrollInProgress
    LaunchedEffect(moving, dragged != null) {
        if (moving || dragged != null) visible = true
        else {
            delay(LINGERS)
            visible = false
        }
    }
    val shown = animateFloatAsState(if (visible) 1f else 0f, tween(180), label = "years")
    val seen by remember { derivedStateOf { shown.value > 0f } }
    if (!seen) return
    BoxWithConstraints(modifier.fillMaxHeight().width(120.dp).padding(vertical = 8.dp).graphicsLayer { alpha = shown.value }) {
        val high = constraints.maxHeight
        val over = timeline.height - high
        if (over < high * (LONG - 1)) return@BoxWithConstraints
        val handle = with(density) { 48.dp.roundToPx() }
        val track = (high - handle).coerceAtLeast(1)

        fun share(top: Int) = (top / over.toFloat()).coerceIn(0f, 1f)

        fun part(): Float {
            val held = dragged
            if (held != null) return held
            val at = (list.firstVisibleItemIndex - headers).coerceIn(-1, timeline.size - 1)
            return share(if (at < 0) 0 else timeline.top(at) + list.firstVisibleItemScrollOffset)
        }

        fun jump(to: Float) {
            onJump()
            val (line, past) = timeline.lineAt((to * over).toInt())
            scope.launch { if (to <= 0f) list.scrollToItem(0) else list.scrollToItem(headers + line, past) }
        }
        val now by rememberUpdatedState(Track(::part, track, ::jump))
        val month by
            remember(timeline, headers, high) {
                derivedStateOf { timeline.parts[timeline.partAt((part() * over).toInt() + high / 3)].month }
            }
        val percent by remember(timeline, headers, high) { derivedStateOf { (part() * 100).toInt() } }
        val colors = LocalArzaColors.current
        val room =
            with(density) { maxOf(48.dp.roundToPx(), MaterialTheme.typography.labelMedium.lineHeight.roundToPx() + 8.dp.roundToPx()) }
        val years =
            remember(timeline, track, room) {
                val marks = mutableListOf<Triple<String, Int, Int>>()
                timeline.parts.forEachIndexed { i, one ->
                    val year = one.month.take(4)
                    val y = handle / 2 + (share(timeline.topOf(i)) * track).toInt()
                    if (marks.lastOrNull()?.first != year && (marks.isEmpty() || y - marks.last().third >= room))
                        marks += Triple(year, timeline.topOf(i), y)
                }
                marks
            }
        for ((year, from, y) in years) Box(
            Modifier.align(Alignment.TopEnd)
                .offset { IntOffset(-32.dp.roundToPx(), y - room / 2) }
                .clip(CircleShape)
                .clickable { jump(share(from)) }
                .size(56.dp, with(density) { room.toDp() }),
            contentAlignment = Alignment.CenterEnd,
        ) {
            Text(
                year,
                style = MaterialTheme.typography.labelMedium,
                color = if (month.startsWith(year)) MaterialTheme.colorScheme.onBackground else colors.mutedText,
                maxLines = 1,
                softWrap = false,
                modifier =
                    Modifier.clip(CircleShape).background(colors.popover.copy(alpha = 0.92f)).padding(horizontal = 9.dp, vertical = 4.dp),
            )
        }
        Box(
            Modifier.align(Alignment.TopEnd)
                .offset { IntOffset(0, (part() * track).toInt()) }
                .size(34.dp, 48.dp)
                .shadow(3.dp, HandleShape)
                .clip(HandleShape)
                .background(colors.popover)
                .border(1.dp, colors.border, HandleShape)
                .pointerInput(Unit) {
                    detectVerticalDragGestures(
                        onDragStart = { dragged = now.part() },
                        onDragEnd = { dragged = null },
                        onDragCancel = { dragged = null },
                    ) { change, by ->
                        change.consume()
                        val to = ((dragged ?: 0f) + by / now.track).coerceIn(0f, 1f)
                        dragged = to
                        now.jump(to)
                    }
                }
                .semantics {
                    contentDescription = "Month"
                    stateDescription = monthName(YearMonth.parse(month))
                    progressBarRangeInfo = ProgressBarRangeInfo(percent / 100f, 0f..1f)
                    setProgress { to -> true.also { jump(to.coerceIn(0f, 1f)) } }
                },
            contentAlignment = Alignment.Center,
        ) {
            Icon(Lucide.ChevronsUpDown, null, tint = colors.mutedText, modifier = Modifier.size(17.dp))
        }
        if (dragged != null)
            Text(
                monthName(YearMonth.parse(month)),
                style = MaterialTheme.typography.titleMedium.copy(fontFeatureSettings = "lnum"),
                color = MaterialTheme.colorScheme.background,
                maxLines = 1,
                softWrap = false,
                modifier =
                    Modifier.align(Alignment.TopEnd)
                        .wrapContentWidth(Alignment.End, unbounded = true)
                        .offset { IntOffset(-84.dp.roundToPx(), (part() * track).toInt() + 4.dp.roundToPx()) }
                        .clip(RowShape)
                        .background(MaterialTheme.colorScheme.onBackground)
                        .padding(horizontal = 12.dp, vertical = 5.dp),
            )
    }
}

private class Track(val part: () -> Float, val track: Int, val jump: (Float) -> Unit)

private val HandleShape = RoundedCornerShape(topStart = 12.dp, bottomStart = 12.dp)
