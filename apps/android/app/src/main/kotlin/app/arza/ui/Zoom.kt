package app.arza.ui

import android.app.Activity
import androidx.compose.animation.core.animate
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateCentroid
import androidx.compose.foundation.gestures.calculatePan
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChanged
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.view.WindowCompat
import kotlin.math.abs
import kotlinx.coroutines.launch

private const val MOST = 5f
private const val CLOSER = 2.5f
private const val ZOOMED = 1.02f
private val FAR = 110.dp

@Stable
class Zoom {
    var scale by mutableFloatStateOf(1f)
        private set

    var offset by mutableStateOf(Offset.Zero)
        private set

    var pulled by mutableFloatStateOf(0f)

    var size by mutableStateOf(IntSize.Zero)

    val zoomed: Boolean
        get() = scale > ZOOMED

    fun change(centre: Offset, pan: Offset, by: Float) {
        val next = (scale * by).coerceIn(1f, MOST)
        val from = centre - Offset(size.width / 2f, size.height / 2f)
        place(next, (offset - from) * (next / scale) + from + pan)
    }

    fun turn(at: Offset) = if (zoomed) place(1f, Offset.Zero) else change(at, Offset.Zero, CLOSER)

    fun reset() = place(1f, Offset.Zero)

    private fun place(to: Float, at: Offset) {
        scale = to
        val wide = size.width * (to - 1) / 2
        val high = size.height * (to - 1) / 2
        offset = Offset(at.x.coerceIn(-wide, wide), at.y.coerceIn(-high, high))
    }
}

@Composable
fun Zoomable(zoom: Zoom, onTap: () -> Unit, onClose: () -> Unit, modifier: Modifier = Modifier, content: @Composable BoxScope.() -> Unit) {
    val scope = rememberCoroutineScope()
    val tap by rememberUpdatedState(onTap)
    val close by rememberUpdatedState(onClose)
    Box(
        modifier
            .fillMaxSize()
            .onSizeChanged { zoom.size = it }
            .pointerInput(zoom) { detectTapGestures(onTap = { tap() }, onDoubleTap = zoom::turn) }
            .pointerInput(zoom) {
                awaitEachGesture {
                    awaitFirstDown(requireUnconsumed = false)
                    var moved = Offset.Zero
                    var pulls = false
                    do {
                        val event = awaitPointerEvent()
                        val pan = event.calculatePan()
                        val fingers = event.changes.count { it.pressed }
                        moved += pan
                        when {
                            fingers > 1 || zoom.zoomed -> {
                                val by = event.calculateZoom()
                                if (by != 1f || pan != Offset.Zero) zoom.change(event.calculateCentroid(useCurrent = false), pan, by)
                                event.changes.forEach { if (it.positionChanged()) it.consume() }
                            }
                            pulls || (moved.y > viewConfiguration.touchSlop && moved.y > 2 * abs(moved.x)) -> {
                                pulls = true
                                zoom.pulled = maxOf(0f, zoom.pulled + pan.y)
                                event.changes.forEach { it.consume() }
                            }
                        }
                    } while (event.changes.any { it.pressed })
                    if (zoom.pulled > FAR.toPx()) close()
                    else if (zoom.pulled > 0f) scope.launch { animate(zoom.pulled, 0f) { now, _ -> zoom.pulled = now } }
                }
            }
            .graphicsLayer {
                scaleX = zoom.scale
                scaleY = zoom.scale
                translationX = zoom.offset.x
                translationY = zoom.offset.y + zoom.pulled
            },
        contentAlignment = Alignment.Center,
        content = content,
    )
}

@Composable
fun DarkBars() {
    val context = LocalContext.current
    val view = LocalView.current
    val isDark = LocalArzaColors.current.isDark
    DisposableEffect(view, isDark) {
        val bars = (context as? Activity)?.let { WindowCompat.getInsetsController(it.window, view) }
        bars?.isAppearanceLightStatusBars = false
        bars?.isAppearanceLightNavigationBars = false
        onDispose {
            bars?.isAppearanceLightStatusBars = !isDark
            bars?.isAppearanceLightNavigationBars = !isDark
        }
    }
}

val OnDark = Color(0xFFF1E8D8)
val QuietOnDark = Color(0xFFB5AA98)

@Composable
fun CloseUp(count: Int, first: Int, onClose: () -> Unit, page: @Composable (at: Int, zoom: Zoom) -> Unit) {
    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        val pager = rememberPagerState(first) { count }
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            HorizontalPager(pager, Modifier.fillMaxSize()) { at ->
                val zoom = remember { Zoom() }
                if (pager.settledPage != at) LaunchedEffect(Unit) { zoom.reset() }
                Zoomable(zoom, onTap = {}, onClose) { page(at, zoom) }
            }
            IconButton(onClose, Modifier.statusBarsPadding().padding(4.dp)) {
                Icon(Lucide.X, "Close", tint = OnDark, modifier = Modifier.size(22.dp))
            }
            if (count > 1)
                Text(
                    "${pager.currentPage + 1} of $count",
                    style = MaterialTheme.typography.bodySmall,
                    color = OnDark,
                    modifier =
                        Modifier.align(Alignment.BottomCenter)
                            .navigationBarsPadding()
                            .padding(bottom = 12.dp)
                            .clip(CircleShape)
                            .background(Color.Black.copy(alpha = 0.6f))
                            .padding(horizontal = 12.dp, vertical = 5.dp),
                )
        }
    }
}
