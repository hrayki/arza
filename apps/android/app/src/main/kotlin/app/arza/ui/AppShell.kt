package app.arza.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.PredictiveBackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.EnterExitState
import androidx.compose.animation.core.SeekableTransitionState
import androidx.compose.animation.core.rememberTransition
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import app.arza.arza
import app.arza.backup.Backup
import app.arza.data.Activity
import app.arza.data.ApiException
import app.arza.data.Entity
import app.arza.data.EntityType
import app.arza.data.PhotoItem
import app.arza.data.ReadNotificationsRequest
import app.arza.data.SharedContent
import app.arza.data.TitleKind
import app.arza.data.attempt
import app.arza.data.userMessage
import app.arza.music.Music
import app.arza.music.NowPlaying
import app.arza.music.Track
import app.arza.push.Shade
import java.io.File
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.nullable
import kotlinx.serialization.json.Json

@Serializable private data class ViewerState(val photos: List<PhotoItem>, val startIndex: Int)

private const val MOST_KEPT = 150
private const val SETTLED = 1_200L

private fun <T> stateSaver(serializer: KSerializer<T>, keep: (T) -> Boolean = { true }) =
    Saver<T, String>(
        save = { value -> if (keep(value)) Json.encodeToString(serializer, value) else null },
        restore = { saved -> runCatching { Json.decodeFromString(serializer, saved) }.getOrNull() },
    )

private data class Seen(val screen: Screen, val key: String) {
    constructor(stack: Stack) : this(stack.top, stack.keys.last())
}

@Composable
private fun Modifier.aboveNavigationBar(): Modifier {
    val below = WindowInsets.navigationBars.getBottom(LocalDensity.current)
    return layout { measurable, constraints ->
        val shown = measurable.measure(constraints)
        layout(shown.width, if (shown.height == 0) 0 else shown.height + below) { shown.place(0, 0) }
    }
}

@Composable private fun navigationBarHeight() = with(LocalDensity.current) { WindowInsets.navigationBars.getBottom(this).toDp() }

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun AppShell(asked: Asked?, shared: SharedContent?, onAsked: () -> Unit, onShared: () -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val today = rememberToday()
    val playing by remember { app.music.player.now.map { it != null }.distinctUntilChanged() }.collectAsState(false)
    val unread by Shade.unread.collectAsState()
    val catchingUp by app.answers.catchingUp.collectAsState()

    var stack by rememberSaveable(stateSaver = stateSaver(Stack.serializer())) { mutableStateOf(Stack()) }
    var sheet by rememberSaveable(stateSaver = stateSaver(Sheet.serializer().nullable)) { mutableStateOf(null) }
    var viewer by
        rememberSaveable(stateSaver = stateSaver(ViewerState.serializer().nullable) { it == null || it.photos.size <= MOST_KEPT }) {
            mutableStateOf(null)
        }
    val states = rememberSaveableStateHolder()
    val acts = remember { PageActs() }
    var motion by remember { mutableStateOf(Motion.Switch) }
    val snackbar = remember { SnackbarHostState() }
    val toTop = remember { MutableSharedFlow<Unit>(extraBufferCapacity = 1) }

    LaunchedEffect(Unit) {
        app.notices.collect { n ->
            snackbar.currentSnackbarData?.dismiss()
            launch {
                val answer =
                    snackbar.showSnackbar(
                        n.text,
                        actionLabel = n.action,
                        withDismissAction = n.action == null || n.stays,
                        duration =
                            when {
                                n.stays -> SnackbarDuration.Indefinite
                                n.action != null -> SnackbarDuration.Long
                                else -> SnackbarDuration.Short
                            },
                    )
                if (answer == SnackbarResult.ActionPerformed) n.onAction?.let { act -> app.scope.launch { act() } }
            }
        }
    }

    fun turn(next: Stack, how: Motion = Motion.Switch) {
        motion = how
        (stack.keys - next.keys.toSet() - Place.entries.map { it.name }.toSet()).forEach(states::removeState)
        stack = next
    }

    fun show(screen: Screen) = turn(stack.with(screen), Motion.Forward)

    fun back() = turn(stack.without(), Motion.Back)

    fun leave(screen: Screen) {
        if (stack.top == screen) back()
    }

    fun leave(screen: Screen, to: Screen) {
        if (stack.top == screen) turn(stack.outOf(to), Motion.Back)
    }

    fun start(screen: Screen) {
        viewer = null
        turn(stack.startingAt(screen))
    }

    fun go(place: Place) = if (place.screen.page == null) show(place.screen) else start(place.screen)

    fun turnToKind(kind: TitleKind?) {
        keepKind(context, kind)
        turn(stack.turnedTo(Screen.Media(kind)))
    }

    fun open(type: EntityType?, id: String, parent: String? = null) {
        when (type) {
            EntityType.Note -> show(Screen.Note(id))
            EntityType.Book,
            EntityType.Movie,
            EntityType.Show,
            EntityType.Game,
            EntityType.Podcast -> show(Screen.Title(id))
            EntityType.Article -> show(Screen.Read(id))
            EntityType.Episode -> show(Screen.Title(parent ?: id))
            EntityType.Series -> show(Screen.Series(id))
            EntityType.File -> show(Screen.File(id))
            EntityType.Task -> sheet = Sheet.Task(id)
            EntityType.Event -> sheet = Sheet.Event(EventTarget(id = id))
            EntityType.Track -> show(Screen.MusicItem(id))
            EntityType.Album -> show(Screen.MusicItem(id))
            EntityType.Artist -> show(Screen.MusicItem(id))
            EntityType.Playlist -> show(Screen.MusicItem(id))
            EntityType.Folder -> show(Screen.Notes(folder = id))
            EntityType.FileFolder -> show(Screen.Files(id))
            null -> app.notify("Update the app to open this.")
        }
    }

    fun open(item: Entity) = open(item.type, item.id, item.parentId)

    fun openId(id: String) {
        val here = app.editing.unsaved.value.firstOrNull { it.id == id }?.kind
        if (here != null) return open(here, id)
        scope.launch {
            app.answers
                .of(app.questions.item(id))
                .now
                .first { !it.looking }
                .value
                ?.let {
                    return@launch open(it)
                }
            attempt { app.api.getItem(id) }
                .onSuccess(::open)
                .onFailure {
                    if (it is ApiException && it.code == 404) app.notify("That item no longer exists")
                    else app.notify("It couldn't be opened: ${it.userMessage()}", "Try again") { openId(id) }
                }
        }
    }

    val adding = remember { Adding(app, onOpen = ::open, onOpenNote = { show(Screen.Note(it, isNew = true)) }) }
    val pickPhotos =
        rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia()) { app.uploads.add(it, toPhotos = true) }
    val pickFiles =
        rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { app.uploads.add(it, toPhotos = false) }
    val askNotifications =
        rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { scope.launch { attempt { Shade.sync(app) } } }

    fun askFiles() = pickFiles.launch(arrayOf("*/*"))

    fun askPhotos() = pickPhotos.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))

    LaunchedEffect(asked) {
        if (asked == null) return@LaunchedEffect
        onAsked()
        sheet = null
        viewer = null
        asked.notification?.let { id ->
            app.scope.launch {
                attempt {
                    app.api.readNotifications(ReadNotificationsRequest(ids = listOf(id)))
                    Shade.sync(app, post = false)
                }
            }
        }
        when {
            asked.entity != null -> openId(asked.entity)
            asked.place != null -> go(asked.place)
        }
    }

    LaunchedEffect(Unit) {
        delay(SETTLED)
        app.pages.warm()
    }

    LaunchedEffect(Unit) {
        app.music.player.attach()
        if (Build.VERSION.SDK_INT >= 33) {
            val prefs = context.getSharedPreferences("push", Context.MODE_PRIVATE)
            val granted =
                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
            if (!granted && !prefs.getBoolean("asked", false)) {
                prefs.edit { putBoolean("asked", true) }
                askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    val seen = Seen(stack)
    val seek = remember { SeekableTransitionState(seen) }
    LaunchedEffect(seen) { seek.animateTo(seen) }

    PredictiveBackHandler(enabled = !stack.atHome) { progress ->
        val under = Seen(stack.without())
        try {
            motion = Motion.Back
            progress.collect { seek.seekTo(it.progress, under) }
            back()
        } catch (e: CancellationException) {
            scope.launch { seek.animateTo(Seen(stack)) }
            throw e
        }
    }
    BackHandler(enabled = viewer != null) { viewer = null }

    val ways =
        waysToAdd(
            onNote = { adding.note() },
            onTask = { show(Screen.Search(forTask = true)) },
            onSheet = { sheet = it },
            onPickFiles = ::askFiles,
            onPickPhotos = ::askPhotos,
        )

    @Composable
    fun Shown(screen: Screen) {
        when (screen) {
            Screen.Home ->
                HomeScreen(
                    onGo = ::show,
                    onOpen = ::open,
                    onSheet = { sheet = it },
                    onPhotos = { photos, at -> viewer = ViewerState(photos, at) },
                    onAdded = { task, made -> adding.confirm(made, aboutTask(task)) },
                    onWriteNote = { adding.note() },
                    onUpload = ::askFiles,
                )
            is Screen.Calendar ->
                CalendarScreen(
                    screen,
                    today,
                    onTurn = { turn(stack.turnedTo(it)) },
                    onShow = ::show,
                    onOpen = ::open,
                    onSheet = { sheet = it },
                    onPhotos = { photos, at -> viewer = ViewerState(photos, at) },
                    onAdded = { task, made -> adding.confirm(made, aboutTask(task)) },
                )
            is Screen.Notes ->
                NotesScreen(
                    screen,
                    onTurn = { turn(stack.turnedTo(it)) },
                    onShow = ::show,
                    onUp = { leave(screen) },
                    onNewNote = { adding.note(parent = it) },
                )
            is Screen.Articles ->
                ArticlesScreen(
                    screen.shown,
                    onTurn = { turn(stack.turnedTo(Screen.Articles(it))) },
                    onRead = { id, quote -> show(Screen.Read(id, quote)) },
                    onSheet = { sheet = it },
                )
            is Screen.Media -> MediaScreen(screen.kind, onKind = ::turnToKind, onOpen = ::open, onSheet = { sheet = it })
            is Screen.Music ->
                MusicScreen(screen.shown, onTurn = { turn(stack.turnedTo(Screen.Music(it))) }, onShow = ::show, onSheet = { sheet = it })
            is Screen.MusicItem ->
                MusicItemScreen(
                    screen,
                    onBack = { leave(screen) },
                    onSearch = { show(Screen.Search()) },
                    onShow = ::show,
                    onSheet = { sheet = it },
                    onOpenId = ::openId,
                    onGo = ::go,
                )
            is Screen.Files ->
                FilesScreen(
                    screen.folder,
                    onFolder = { show(Screen.Files(it)) },
                    onUp = { leave(screen, Screen.Files(it)) },
                    onOpen = ::open,
                )
            is Screen.Photos ->
                PhotosTab(
                    screen,
                    onGo = { turn(stack.turnedTo(it)) },
                    onAlbum = { show(Screen.Photos(it)) },
                    onUp = { leave(screen, Screen.Photos(albums = true)) },
                    onOpenBackup = { show(settingAt(SettingRow.Backup)) },
                    onOpenViewer = { list, index -> viewer = ViewerState(list, index) },
                )
            is Screen.Search ->
                SearchScreen(
                    forTask = screen.forTask,
                    adding = adding,
                    ways = ways,
                    onBack = { leave(screen) },
                    onGo = ::go,
                    onOpen = ::open,
                    onSheet = { sheet = it },
                    onShow = ::show,
                )
            is Screen.Activity ->
                ActivityScreen(
                    screen.shown,
                    onTurn = { turn(stack.turnedTo(Screen.Activity(it))) },
                    onOpenId = ::openId,
                    onShow = ::show,
                )
            is Screen.Settings -> SettingsScreen(screen) { show(Screen.Activity(ActivityShown.ByAi)) }
            is Screen.Note ->
                NoteScreen(
                    screen.id,
                    screen.isNew,
                    onBack = { leave(screen) },
                    onSearch = { show(Screen.Search()) },
                    onOpenId = ::openId,
                    onOpenFolder = { show(Screen.Notes(folder = it)) },
                    onGo = ::go,
                )
            is Screen.Read ->
                ArticleScreen(
                    screen.id,
                    screen.quote,
                    onBack = { leave(screen) },
                    onSearch = { show(Screen.Search()) },
                    onOpenId = ::openId,
                    onNext = { turn(stack.turnedTo(Screen.Read(it)), Motion.Forward) },
                    onGo = ::go,
                )
            is Screen.Title ->
                TitleScreen(
                    screen.id,
                    today,
                    onBack = { leave(screen) },
                    onSearch = { show(Screen.Search()) },
                    onOpen = ::open,
                    onOpenId = ::openId,
                    onGo = ::go,
                )
            is Screen.File ->
                FileScreen(
                    screen.id,
                    onBack = { leave(screen) },
                    onSearch = { show(Screen.Search()) },
                    onOpen = ::open,
                    onOpenId = ::openId,
                    onGo = ::go,
                )
            is Screen.Series ->
                SeriesScreen(
                    screen.id,
                    onBack = { leave(screen) },
                    onSearch = { show(Screen.Search()) },
                    onOpen = ::open,
                    onOpenId = ::openId,
                    onGo = ::go,
                )
        }
    }

    val wide = isWide()

    fun choose(here: Place?, place: Place) {
        val was = stack
        if (place == Place.Media) start(Screen.Media(lastKind(context))) else go(place)
        if (place == here) app.answers.refreshShown()
        if (stack == was) toTop.tryEmit(Unit)
    }

    CompositionLocalProvider(LocalToTop provides toTop, LocalPageActs provides acts) {
        Box(Modifier.fillMaxSize()) {
            rememberTransition(seek, label = "screen").AnimatedContent(
                contentKey = { it.key },
                transitionSpec = { motion.transform() },
            ) { now ->
                val page = now.screen.page
                val toTheEdge = page == null && now.screen !is Screen.Search
                val typing = now.screen.written != null && WindowInsets.isImeVisible
                val leaves = motion == Motion.Back && transition.targetState == EnterExitState.PostExit
                val lifted = if (leaves) Modifier.shadow(12.dp, RoundedCornerShape(24.dp)) else Modifier
                Row(Modifier.fillMaxSize().then(lifted).background(MaterialTheme.colorScheme.background)) {
                    if (wide && page != null) PlacesRail(page) { choose(page, it) }
                    Scaffold(
                        containerColor = MaterialTheme.colorScheme.background,
                        contentWindowInsets =
                            WindowInsets.systemBars.union(WindowInsets.displayCutout).let {
                                when {
                                    toTheEdge -> it.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal)
                                    wide && page != null -> it.only(WindowInsetsSides.Vertical + WindowInsetsSides.End)
                                    else -> it
                                }
                            },
                        snackbarHost = {
                            val lifted = if (toTheEdge) Modifier.navigationBarsPadding() else Modifier
                            Notices(snackbar, lifted.imePadding().padding(bottom = if (typing) INSERT_BAR else 0.dp))
                        },
                        topBar = {
                            if (page != null) {
                                MainBar(
                                    page.label,
                                    unread,
                                    catchingUp,
                                    beside = wide,
                                    onPlaces = { sheet = Sheet.Places },
                                    onAdd = { sheet = Sheet.Add },
                                    onSearch = { show(Screen.Search()) },
                                    onReminders = { sheet = Sheet.Reminders },
                                )
                            }
                        },
                        bottomBar = {
                            Column(
                                Modifier.background(MaterialTheme.colorScheme.background).let {
                                    if (page != null && !wide) it else it.aboveNavigationBar()
                                }
                            ) {
                                if (!typing) UnsavedBar(onOpenId = ::openId)
                                if (!typing) UploadBar(now.screen.written, onOpenId = ::openId, onGo = ::go)
                                if (playing && !WindowInsets.isImeVisible) PlayerBar { sheet = Sheet.NowPlaying }
                                if (page != null && !wide) PlacesBar(page) { choose(page, it) }
                            }
                        },
                    ) { pad ->
                        Box(Modifier.fillMaxSize().padding(pad).consumeWindowInsets(pad)) {
                            states.SaveableStateProvider(now.key) {
                                val below = if (toTheEdge && pad.calculateBottomPadding() == 0.dp) navigationBarHeight() else 0.dp
                                CompositionLocalProvider(LocalPageKey provides now.key, LocalBelow provides below) { Shown(now.screen) }
                            }
                        }
                    }
                }
            }

            viewer?.let { shown ->
                PhotoViewerOverlay(
                    photos = shown.photos,
                    startIndex = shown.startIndex,
                    onDismiss = { viewer = null },
                    onUpdated = { updated ->
                        viewer = viewer?.let { v -> v.copy(photos = v.photos.map { if (it.id == updated.id) updated else it }) }
                    },
                    onDeleted = { id ->
                        val left = viewer?.photos.orEmpty().filterNot { it.id == id }
                        viewer = if (left.isEmpty()) null else ViewerState(left, shown.startIndex.coerceAtMost(left.lastIndex))
                    },
                )
                Notices(snackbar, Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = 72.dp))
            }
        }
    }

    sheet?.let { shown ->
        key(shown) {
            Sheets(
                shown,
                today,
                here = stack.top.page,
                ownActs = { acts.of(stack.keys.last()) },
                ways = ways,
                onGo = ::go,
                onClose = { if (sheet == shown) sheet = null },
                onOpen = ::open,
                onOpenId = ::openId,
                onAdded = adding::confirm,
                onShow = ::show,
                onSheet = { sheet = it },
                notices = snackbar,
            )
        }
    }

    shared?.let { BottomSheet(onShared) { ShareSheet(it, adding, onDone = onShared) } }
}
