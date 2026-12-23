package app.arza.ui

import android.app.Activity
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.RotateRight
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import app.arza.arza
import app.arza.data.EntityChange
import app.arza.data.FileKind
import app.arza.data.LiveTopic
import app.arza.data.PhotoItem
import app.arza.data.RotatePhotoRequest
import app.arza.data.attempt
import app.arza.data.fileChange
import app.arza.data.userMessage
import coil3.compose.AsyncImage
import kotlinx.coroutines.launch

@Composable
fun PhotoViewerOverlay(
    photos: List<PhotoItem>,
    startIndex: Int,
    onDismiss: () -> Unit,
    onUpdated: (PhotoItem) -> Unit,
    onDeleted: (String) -> Unit,
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val zone = rememberOwnersZone()

    val pagerState = rememberPagerState(initialPage = startIndex.coerceIn(0, photos.lastIndex)) { photos.size }
    var chromeVisible by remember { mutableStateOf(true) }
    var busy by remember { mutableStateOf(false) }
    val current = photos.getOrNull(pagerState.currentPage) ?: return

    val view = LocalView.current
    DisposableEffect(view, colors.isDark) {
        val bars = (context as? Activity)?.let { WindowCompat.getInsetsController(it.window, view) }
        bars?.isAppearanceLightStatusBars = false
        onDispose { bars?.isAppearanceLightStatusBars = !colors.isDark }
    }

    Box(modifier = Modifier.fillMaxSize().background(Color(0xFF0E0C0A))) {
        HorizontalPager(
            state = pagerState,
            modifier = Modifier.fillMaxSize(),
            key = { photos[it].id },
        ) { page ->
            val photo = photos[page]
            var scale by remember(photo.id, photo.version) { mutableFloatStateOf(1f) }
            var offset by remember(photo.id, photo.version) { mutableStateOf(Offset.Zero) }
            Box(
                modifier =
                    Modifier.fillMaxSize()
                        .pointerInput(photo.id) {
                            detectTapGestures(
                                onTap = { chromeVisible = !chromeVisible },
                                onDoubleTap = {
                                    if (scale > 1.2f) {
                                        scale = 1f
                                        offset = Offset.Zero
                                    } else {
                                        scale = 2.4f
                                    }
                                },
                            )
                        }
                        .pointerInput(photo.id) {
                            detectTransformGestures { _, pan, zoom, _ ->
                                val nextScale = (scale * zoom).coerceIn(1f, 4.5f)
                                scale = nextScale
                                offset = if (nextScale > 1.02f) offset + pan else Offset.Zero
                            }
                        },
                contentAlignment = Alignment.Center,
            ) {
                AsyncImage(
                    model =
                        if (photo.kind == FileKind.Video) app.api.thumbUrl(photo.id, photo.version)
                        else app.api.previewUrl(photo.id, photo.version),
                    contentDescription = photo.title,
                    contentScale = ContentScale.Fit,
                    modifier =
                        Modifier.fillMaxSize().graphicsLayer {
                            scaleX = scale
                            scaleY = scale
                            translationX = offset.x
                            translationY = offset.y
                        },
                )
            }
        }

        if (chromeVisible) {
            Row(
                modifier =
                    Modifier.fillMaxWidth()
                        .align(Alignment.TopCenter)
                        .background(Brush.verticalGradient(listOf(Color(0xCC0E0C0A), Color.Transparent)))
                        .statusBarsPadding()
                        .padding(horizontal = 8.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(onClick = onDismiss) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Close", tint = Color(0xFFF1E8D8))
                }
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(
                        current.title.ifBlank { "Photo" },
                        style = MaterialTheme.typography.titleMedium,
                        color = Color(0xFFF1E8D8),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    val meta = buildList {
                        if (current.takenAt.isNotBlank()) add(formatShortDate(localDay(current.takenAt, zone)))
                        if (current.width != null && current.height != null) add("${current.width} × ${current.height}")
                        if (current.kind == FileKind.Video) current.duration?.let { add(formatDuration(it)) }
                    }
                    if (meta.isNotEmpty()) {
                        Text(meta.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = Color(0xFFB5AA98))
                    }
                }
            }

            Row(
                modifier =
                    Modifier.fillMaxWidth()
                        .align(Alignment.BottomCenter)
                        .background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xD90E0C0A))))
                        .navigationBarsPadding()
                        .padding(horizontal = 24.dp, vertical = 16.dp),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ViewerAction(
                    icon = if (current.favourite) Icons.Default.Favorite else Icons.Default.FavoriteBorder,
                    label = "Favourite",
                    does = if (current.favourite) "Remove from favourites" else "Favourite",
                    tint = if (current.favourite) colors.rubric else Color(0xFFF1E8D8),
                    enabled = !busy,
                    onClick = {
                        val next = !current.favourite
                        val before = current
                        onUpdated(before.copy(favourite = next))
                        app.scope.launch {
                            if (app.change(before.id, EntityChange(properties = fileChange { favourite = next })) == null) onUpdated(before)
                        }
                    },
                )
                if (current.kind == FileKind.Image) {
                    ViewerAction(
                        icon = Icons.AutoMirrored.Filled.RotateRight,
                        label = "Rotate",
                        tint = Color(0xFFF1E8D8),
                        enabled = !busy,
                        onClick = {
                            busy = true
                            scope.launch {
                                attempt { app.api.rotatePhoto(current.id, RotatePhotoRequest(degrees = 90)) }
                                    .onSuccess { updated ->
                                        onUpdated(updated)
                                        app.answers.changed(LiveTopic.File)
                                    }
                                    .onFailure { app.notify("The photo wasn't rotated: ${it.userMessage()}") }
                                busy = false
                            }
                        },
                    )
                }
                ViewerAction(
                    icon = Icons.Default.Share,
                    label = if (current.kind == FileKind.Video) "Open" else "Share",
                    tint = Color(0xFFF1E8D8),
                    enabled = !busy,
                    onClick = {
                        busy = true
                        scope.launch {
                            val mime = if (current.kind == FileKind.Video) "video/*" else "image/*"
                            attempt {
                                downloadAndShareFile(
                                    context = context,
                                    app = app,
                                    fileId = current.id,
                                    fileName = current.title.ifBlank { "photo.jpg" },
                                    mime = mime,
                                    version = current.version,
                                    viewOnly = current.kind == FileKind.Video,
                                )
                            }
                                .onFailure { app.notify(it.userMessage()) }
                            busy = false
                        }
                    },
                )
                ViewerAction(
                    icon = Icons.Default.Delete,
                    label = "Delete",
                    tint = Color(0xFFEC6F50),
                    enabled = !busy,
                    onClick = {
                        busy = true
                        scope.launch {
                            if (remove(app, current.id, current.title)) onDeleted(current.id)
                            busy = false
                        }
                    },
                )
            }
        }

        if (busy) {
            CircularProgressIndicator(
                color = Color(0xFFF1E8D8),
                modifier = Modifier.align(Alignment.Center).size(36.dp),
            )
        }
    }
}

@Composable
private fun ViewerAction(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    tint: Color,
    enabled: Boolean,
    does: String = label,
    onClick: () -> Unit,
) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        IconButton(enabled = enabled, onClick = onClick) { Icon(icon, contentDescription = does, tint = tint) }
        Spacer(Modifier.size(1.dp))
        Text(label, style = MaterialTheme.typography.labelSmall, color = Color(0xFFD6CCBB))
    }
}
