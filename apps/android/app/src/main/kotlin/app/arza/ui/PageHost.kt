package app.arza.ui

import android.content.Intent
import android.view.accessibility.AccessibilityManager
import android.widget.FrameLayout
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imeAnimationTarget
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.getSystemService
import androidx.core.net.toUri
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import app.arza.arza
import app.arza.data.Edits
import app.arza.page.ArticleShown
import app.arza.page.FromPage
import app.arza.page.PageSession
import app.arza.page.Part
import app.arza.page.Spot
import app.arza.page.ToPage

private val spotSaver =
    Saver<Spot?, List<Int>>(
        save = { it?.let { spot -> listOf(spot.top, spot.from, spot.to) } ?: emptyList() },
        restore = { if (it.size == 3) Spot(it[0], it[1], it[2]) else null },
    )

@Composable
fun rememberPageSession(edits: Edits, article: Boolean, onHear: (FromPage) -> Unit): PageSession {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val hear by rememberUpdatedState(onHear)
    return remember(edits) { PageSession(app, edits, scope, article) { hear(it) } }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PageHost(
    session: PageSession,
    focus: Part?,
    article: ArticleShown?,
    about: (doc: Int) -> ToPage.About,
    aboutKey: Any,
) {
    val activity = LocalActivity.current ?: return
    val density = LocalDensity.current
    val colors = LocalArzaColors.current
    var spot by rememberSaveable(stateSaver = spotSaver) { mutableStateOf(null) }
    var wanted by remember { mutableStateOf(focus.takeIf { spot == null }) }
    val describe by rememberUpdatedState(about)
    val pickPictures = rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia(), session::attach)
    val pickFiles = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments(), session::attach)

    val below = with(density) { WindowInsets.navigationBars.getBottom(this).toDp() }
    val scale = with(density) { 16.sp.toDp() / 16.dp }
    val titleScale = with(density) { 32.sp.toDp() / 32.dp }
    val explored = remember { activity.getSystemService<AccessibilityManager>()?.isTouchExplorationEnabled == true }
    val look = ToPage.Look(colors.isDark, scale, titleScale, below.value, isWide(), explored)

    DisposableEffect(session, session.tries) {
        session.onPlace = { spot = it }
        session.open(activity, look, spot, wanted, article)
        onDispose { session.close() }
    }

    val page = session.page
    LaunchedEffect(page, look) { page?.send(look) }
    LaunchedEffect(page, aboutKey) { session.send { describe(it) } }

    val keyboard = WindowInsets.imeAnimationTarget.getBottom(density)
    val writing = session.writing.on == Part.Body && keyboard > 0
    val taken = with(density) { keyboard.toDp() } + if (writing) INSERT_BAR else 0.dp

    val typing = WindowInsets.isImeVisible
    var typed by remember { mutableStateOf(false) }
    LaunchedEffect(typing) {
        if (typed && !typing && session.writing.on != Part.Nothing) session.send { ToPage.Rest(it) }
        typed = typing
    }
    LaunchedEffect(session.drawn) {
        val part = wanted?.takeIf { session.drawn } ?: return@LaunchedEffect
        val view = page?.view ?: return@LaunchedEffect
        wanted = null
        view.requestFocus()
        session.send { ToPage.Focus(it, part) }
        WindowCompat.getInsetsController(activity.window, view).show(WindowInsetsCompat.Type.ime())
    }

    if (session.broken) return NoEditor()

    Box(Modifier.fillMaxSize()) {
        AndroidView(
            factory = { FrameLayout(it) },
            update = { frame ->
                val view = page?.view
                if (view == null) frame.removeAllViews()
                else if (view.parent !== frame) {
                    frame.removeAllViews()
                    frame.addView(view, FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT)
                }
            },
            modifier = Modifier.fillMaxSize().padding(bottom = taken).alpha(if (session.drawn) 1f else 0f),
        )
        if (!session.drawn) LoadingState()
        if (writing)
            InsertBar(
                session.writing,
                session::send,
                onPictures = {
                    pickPictures.launch(
                        PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo, isOrderedSelection = true)
                    )
                },
                onFiles = { pickFiles.launch(arrayOf("*/*")) },
                modifier = Modifier.align(Alignment.BottomCenter),
            )
    }
}

@Composable
fun NoEditor(modifier: Modifier = Modifier) {
    val context = LocalContext.current
    Teach(
        "Android System WebView is too old",
        "Notes and articles are shown with it. Update it, then open this again.",
        modifier.padding(horizontal = PageMargin),
    ) {
        MainButton({
            val store = Intent(Intent.ACTION_VIEW, "market://details?id=com.google.android.webview".toUri())
            runCatching { context.startActivity(store) }
        }) {
            Text("Update it")
        }
    }
}
