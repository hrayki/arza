package app.arza.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.rememberModalBottomSheetState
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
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
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.nullable
import kotlinx.serialization.json.Json

@Serializable private data class ViewerState(val photos: List<PhotoItem>, val startIndex: Int)

private const val MOST_KEPT = 150

private fun <T> stateSaver(serializer: KSerializer<T>, keep: (T) -> Boolean = { true }) =
    Saver<T, String>(
        save = { value -> if (keep(value)) Json.encodeToString(serializer, value) else null },
        restore = { saved -> runCatching { Json.decodeFromString(serializer, saved) }.getOrNull() },
    )

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AppShell(asked: Asked?, shared: SharedContent?, onAsked: () -> Unit, onShared: () -> Unit) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val today = rememberToday()
    val playing by app.music.player.now.collectAsState()
    val unread by Shade.unread.collectAsState()
    val catchingUp by app.answers.catchingUp.collectAsState()

    var stack by rememberSaveable(stateSaver = stateSaver(Stack.serializer())) { mutableStateOf(Stack()) }
    var sheet by rememberSaveable(stateSaver = stateSaver(Sheet.serializer().nullable)) { mutableStateOf(null) }
    var viewer by
        rememberSaveable(stateSaver = stateSaver(ViewerState.serializer().nullable) { it == null || it.photos.size <= MOST_KEPT }) {
            mutableStateOf(null)
        }
    val states = rememberSaveableStateHolder()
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

    fun turn(next: Stack) {
        (stack.keys - next.keys.toSet() - Place.entries.map { it.name }.toSet()).forEach(states::removeState)
        stack = next
    }

    fun show(screen: Screen) = turn(stack.with(screen))

    fun back() = turn(stack.without())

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
            EntityType.Podcast,
            EntityType.Article -> show(Screen.Title(id))
            EntityType.Episode -> show(Screen.Title(parent ?: id))
            EntityType.Series -> sheet = Sheet.Series(id)
            EntityType.File -> sheet = Sheet.File(id)
            EntityType.Task -> sheet = Sheet.Task(id)
            EntityType.Event -> sheet = Sheet.Event(EventTarget(id = id))
            EntityType.Track -> show(Screen.Music(MusicAt(SONGS, song = id)))
            EntityType.Album -> show(Screen.Music(MusicAt(ALBUMS, open = id)))
            EntityType.Artist -> show(Screen.Music(MusicAt(ARTISTS, open = id)))
            EntityType.Playlist -> show(Screen.Music(MusicAt(PLAYLISTS, open = id)))
            EntityType.Folder -> show(Screen.Notes(id))
            EntityType.FileFolder -> show(Screen.Files(id))
            null -> app.notify("Update the app to open this.")
        }
    }

    fun open(item: Entity) = open(item.type, item.id, item.parentId)

    fun openId(id: String) {
        val here = app.editing.unsaved.value.firstOrNull { it.id == id }?.kind
        if (here != null) return open(here, id)
        scope.launch {
            attempt { app.api.getItem(id) }
                .onSuccess(::open)
                .onFailure {
                    if (it is ApiException && it.code == 404) app.notify("That item no longer exists")
                    else app.failed("It couldn't be opened: ${it.userMessage()}") { openId(id) }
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

    BackHandler(enabled = viewer != null || !stack.atHome) { if (viewer != null) viewer = null else back() }

    val screen = stack.top
    val page = screen.page

    Box(modifier = Modifier.fillMaxSize()) {
        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            snackbarHost = { SnackbarHost(snackbar, modifier = Modifier.imePadding()) },
            topBar = {
                if (page != null) {
                    MainBar(
                        page.label,
                        unread,
                        catchingUp,
                        onPlaces = { sheet = Sheet.Places },
                        onSearch = { show(Screen.Search) },
                        onReminders = { sheet = Sheet.Reminders },
                    )
                }
            },
            bottomBar = {
                Column(
                    modifier =
                        Modifier.background(MaterialTheme.colorScheme.background).let {
                            if (page != null) it else it.navigationBarsPadding()
                        }
                ) {
                    UnsavedBar(onOpenId = ::openId)
                    UploadBar(onOpenId = ::openId, onGo = ::go)
                    if (page != null) {
                        playing?.let { MiniPlayerBar(now = it, onOpenSheet = { sheet = Sheet.NowPlaying }) }
                        PlacesBar(page) {
                            val was = stack
                            if (it == Place.Media) start(Screen.Media(lastKind(context))) else go(it)
                            if (it == page) app.answers.refreshShown()
                            if (stack == was) toTop.tryEmit(Unit)
                        }
                    }
                }
            },
        ) { pad ->
            Box(modifier = Modifier.fillMaxSize().padding(pad).consumeWindowInsets(pad)) {
                CompositionLocalProvider(LocalToTop provides toTop) {
                    states.SaveableStateProvider(stack.keys.last()) {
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
                            Screen.Calendar -> ScheduleTab(today, onSheet = { sheet = it })
                            is Screen.Notes ->
                                NotesTab(
                                    reveal = screen.folder,
                                    onRevealed = { turn(stack.turnedTo(Screen.Notes())) },
                                    onOpenNote = { show(Screen.Note(it)) },
                                    onNewNote = { adding.note(parent = it) },
                                )
                            Screen.Articles ->
                                LibraryTab(
                                    TitleKind.Article,
                                    onKind = {},
                                    onOpenTitle = { show(Screen.Title(it)) },
                                    onSheet = { sheet = it },
                                )
                            is Screen.Media ->
                                LibraryTab(
                                    screen.kind,
                                    onKind = ::turnToKind,
                                    onOpenTitle = { show(Screen.Title(it)) },
                                    onSheet = { sheet = it },
                                )
                            is Screen.Music -> MusicTab(screen.at, onGo = { turn(stack.turnedTo(Screen.Music(it))) })
                            is Screen.Files ->
                                FilesTab(
                                    screen.folder,
                                    onFolder = { show(Screen.Files(it)) },
                                    onUp = { turn(stack.outOf(Screen.Files(it))) },
                                    onOpenFile = { sheet = Sheet.File(it) },
                                )
                            is Screen.Photos ->
                                PhotosTab(
                                    screen,
                                    onGo = { turn(stack.turnedTo(it)) },
                                    onAlbum = { show(Screen.Photos(it)) },
                                    onUp = { turn(stack.outOf(Screen.Photos(albums = true))) },
                                    onOpenBackup = { show(Screen.Backup) },
                                    onOpenViewer = { list, index -> viewer = ViewerState(list, index) },
                                )
                            Screen.Search ->
                                SearchScreen(
                                    adding = adding,
                                    onBack = ::back,
                                    onGo = ::go,
                                    onOpen = ::open,
                                    onSheet = { sheet = it },
                                    onPickFiles = ::askFiles,
                                    onPickPhotos = ::askPhotos,
                                )
                            Screen.Activity -> ActivityScreen(today, onBack = ::back, onOpenId = ::openId)
                            Screen.Settings -> SettingsScreen(onBack = ::back, onOpen = ::show)
                            Screen.Backup -> BackupScreen(onBack = ::back)
                            is Screen.Note ->
                                NoteDetailScreen(screen.id, screen.isNew, onBack = ::back, onOpenId = ::openId, onOpenEntity = ::open)
                            is Screen.Title ->
                                TitleDetailScreen(
                                    screen.id,
                                    screen.reading,
                                    today,
                                    onBack = ::back,
                                    onOpenId = ::openId,
                                    onOpenEntity = ::open,
                                )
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
            SnackbarHost(snackbar, modifier = Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = 72.dp))
        }
    }

    sheet?.let { shown ->
        key(shown) {
            Sheets(
                shown,
                today,
                here = page,
                onGo = ::go,
                onClose = { if (sheet == shown) sheet = null },
                onOpen = ::open,
                onOpenId = ::openId,
                onAdded = adding::confirm,
                notices = snackbar,
            )
        }
    }

    shared?.let {
        ModalBottomSheet(
            onDismissRequest = onShared,
            sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            ShareSheet(it, adding, onDone = onShared)
        }
    }
}

private const val NOTICEABLE = 400L

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun MainBar(
    title: String,
    unread: Int,
    catchingUp: Boolean,
    onPlaces: () -> Unit,
    onSearch: () -> Unit,
    onReminders: () -> Unit,
) {
    val colors = LocalArzaColors.current
    Column {
        TopAppBar(
            colors =
                TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.background,
                    titleContentColor = MaterialTheme.colorScheme.onBackground,
                ),
            title = {
                Row(
                    modifier =
                        Modifier.clip(RoundedCornerShape(8.dp))
                            .clickable(onClickLabel = "go to another page", onClick = onPlaces)
                            .heightIn(min = 48.dp)
                            .padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(title, style = MaterialTheme.typography.titleLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Icon(Icons.Default.ExpandMore, null, tint = colors.mutedText, modifier = Modifier.padding(top = 3.dp).size(20.dp))
                }
            },
            actions = {
                IconButton(onClick = onSearch) { Icon(Icons.Default.Add, contentDescription = "Add") }
                IconButton(onClick = onSearch) { Icon(Icons.Default.Search, contentDescription = "Search") }
                IconButton(onClick = onReminders) {
                    Box {
                        Icon(Icons.Default.Notifications, contentDescription = if (unread > 0) "Reminders, $unread new" else "Reminders")
                        if (unread > 0) Box(Modifier.align(Alignment.TopEnd).size(8.dp).clip(CircleShape).background(colors.rubric))
                    }
                }
            },
        )
        Box(Modifier.fillMaxWidth().height(2.dp)) {
            HorizontalDivider(color = colors.border)
            if (catchingUp) CatchingUp()
        }
    }
}

@Composable
private fun CatchingUp() {
    var late by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(NOTICEABLE)
        late = true
    }
    if (late)
        LinearProgressIndicator(
            color = LocalArzaColors.current.mutedText,
            trackColor = LocalArzaColors.current.border,
            modifier = Modifier.fillMaxWidth().height(2.dp),
        )
}

@Composable
private fun PlacesBar(here: Place, onGo: (Place) -> Unit) {
    val colors = LocalArzaColors.current
    HorizontalDivider(color = colors.border)
    NavigationBar(containerColor = MaterialTheme.colorScheme.background, tonalElevation = 0.dp) {
        for (place in barPlaces) {
            NavigationBarItem(
                selected = place == here,
                onClick = { onGo(place) },
                icon = { Icon(place.icon, null) },
                label = { Text(place.label, maxLines = 1) },
                colors =
                    NavigationBarItemDefaults.colors(
                        selectedIconColor = MaterialTheme.colorScheme.onBackground,
                        selectedTextColor = MaterialTheme.colorScheme.onBackground,
                        indicatorColor = colors.surfaceRaised,
                        unselectedIconColor = colors.mutedText,
                        unselectedTextColor = colors.mutedText,
                    ),
            )
        }
    }
}
