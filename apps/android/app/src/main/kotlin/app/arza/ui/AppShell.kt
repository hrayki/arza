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
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.Podcasts
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.FloatingActionButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import app.arza.arza
import app.arza.backup.Backup
import app.arza.data.Activity
import app.arza.data.ApiException
import app.arza.data.Connection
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
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.nullable
import kotlinx.serialization.json.Json

private enum class MainTab(val label: String, val icon: ImageVector) {
    Schedule("Calendar", Icons.Default.CalendarMonth),
    Notes("Notes", Icons.Default.Description),
    Vault("Photos", Icons.Default.PhotoLibrary),
    Library("Media", Icons.AutoMirrored.Filled.LibraryBooks),
    Music("Music", Icons.Default.MusicNote),
}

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
    val changes by app.changes.collectAsState()
    val unread by Shade.unread.collectAsState()

    var tab by rememberSaveable { mutableStateOf(MainTab.Schedule) }
    var screens by rememberSaveable(stateSaver = stateSaver(ListSerializer(Screen.serializer()))) { mutableStateOf(emptyList()) }
    var sheet by rememberSaveable(stateSaver = stateSaver(Sheet.serializer().nullable)) { mutableStateOf(null) }
    var viewer by
        rememberSaveable(stateSaver = stateSaver(ViewerState.serializer().nullable) { it == null || it.photos.size <= MOST_KEPT }) {
            mutableStateOf(null)
        }
    var notesFolder by rememberSaveable { mutableStateOf<String?>(null) }
    var photosAt by rememberSaveable(stateSaver = stateSaver(PhotosAt.serializer())) { mutableStateOf(PhotosAt()) }
    var mediaKind by rememberSaveable { mutableStateOf(lastKind(context)) }
    var musicAt by rememberSaveable(stateSaver = stateSaver(MusicAt.serializer())) { mutableStateOf(MusicAt()) }
    val tabs = rememberSaveableStateHolder()
    val snackbar = remember { SnackbarHostState() }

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

    fun openTab(next: MainTab) {
        screens = emptyList()
        viewer = null
        tab = next
    }

    fun show(screen: Screen) {
        if (screens.lastOrNull() != screen) screens = screens + screen
    }

    fun back() {
        screens = screens.dropLast(1)
        app.touched()
    }

    fun openShelf(kind: TitleKind?) {
        mediaKind = kind
        keepKind(context, kind)
        openTab(MainTab.Library)
    }

    fun openMusic(at: MusicAt) {
        musicAt = at
        openTab(MainTab.Music)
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
            EntityType.Track -> openMusic(MusicAt(SONGS, song = id))
            EntityType.Album -> openMusic(MusicAt(ALBUMS, open = id))
            EntityType.Artist -> openMusic(MusicAt(ARTISTS, open = id))
            EntityType.Playlist -> openMusic(MusicAt(PLAYLISTS, open = id))
            EntityType.Folder -> {
                notesFolder = id
                openTab(MainTab.Notes)
            }
            EntityType.FileFolder -> {
                photosAt = PhotosAt(FILES, folder = id)
                openTab(MainTab.Vault)
            }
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

    fun go(place: Place) {
        when (place) {
            Place.Calendar -> openTab(MainTab.Schedule)
            Place.Notes -> openTab(MainTab.Notes)
            Place.Articles -> openShelf(TitleKind.Article)
            Place.Media -> openShelf(null)
            Place.Movies -> openShelf(TitleKind.Movie)
            Place.Shows -> openShelf(TitleKind.Show)
            Place.Books -> openShelf(TitleKind.Book)
            Place.Games -> openShelf(TitleKind.Game)
            Place.Podcasts -> openShelf(TitleKind.Podcast)
            Place.Music -> openMusic(MusicAt())
            Place.Files,
            Place.Photos -> {
                photosAt = PhotosAt(if (place == Place.Files) FILES else PHOTOS)
                openTab(MainTab.Vault)
            }
            Place.Settings -> show(Screen.Settings)
            Place.Activity -> show(Screen.Activity)
            Place.Backup -> show(Screen.Backup)
        }
    }

    val adding = remember { Adding(app, onOpen = ::open, onOpenNote = { show(Screen.Note(it, isNew = true)) }) }
    val pickPhotos =
        rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia()) { app.uploads.add(it, toPhotos = true) }
    val pickFiles =
        rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { app.uploads.add(it, toPhotos = false) }
    val askNotifications =
        rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { scope.launch { attempt { Shade.sync(app) } } }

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

    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            app.touched()
            while (true) {
                attempt { Shade.sync(app) }
                delay(LOOKS_FOR_REMINDERS)
            }
        }
    }
    val reached by Connection.reached.collectAsState()
    var missed by remember { mutableStateOf(false) }
    LaunchedEffect(reached) {
        if (reached && missed) app.touched()
        missed = !reached
        while (missed) {
            delay(ASKS_AGAIN)
            app.touched()
        }
    }
    val arrived by remember { app.uploads.now.map { it.arrived }.distinctUntilChanged() }.collectAsState(0)
    val backingUp by remember { app.backup.now.map { it.running }.distinctUntilChanged() }.collectAsState(false)
    LaunchedEffect(arrived, backingUp) {
        delay(SETTLES)
        app.touched()
    }

    BackHandler(enabled = viewer != null || screens.isNotEmpty() || tab != MainTab.Schedule) {
        when {
            viewer != null -> viewer = null
            screens.isNotEmpty() -> back()
            else -> tab = MainTab.Schedule
        }
    }

    val screen = screens.lastOrNull()

    Box(modifier = Modifier.fillMaxSize()) {
        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            snackbarHost = { SnackbarHost(snackbar, modifier = Modifier.imePadding()) },
            topBar = {
                if (screen == null) {
                    MainBar(
                        tab.label,
                        unread,
                        onReminders = { sheet = Sheet.Reminders },
                        onSearch = { show(Screen.Search) },
                        onSettings = { show(Screen.Settings) },
                    )
                }
            },
            floatingActionButton = {
                if (screen == null) {
                    FloatingActionButton(
                        onClick = { show(Screen.Search) },
                        shape = CircleShape,
                        containerColor = MaterialTheme.colorScheme.primary,
                        contentColor = MaterialTheme.colorScheme.onPrimary,
                        elevation = FloatingActionButtonDefaults.elevation(defaultElevation = 3.dp),
                    ) {
                        Icon(Icons.Default.Add, contentDescription = "Search or add")
                    }
                }
            },
            bottomBar = {
                Column(
                    modifier =
                        Modifier.background(MaterialTheme.colorScheme.background).let {
                            if (screen == null) it else it.navigationBarsPadding()
                        }
                ) {
                    UnsavedBar(onOpenId = ::openId)
                    UploadBar(onOpenId = ::openId, onGo = ::go)
                    if (screen == null) {
                        playing?.let { MiniPlayerBar(now = it, onOpenSheet = { sheet = Sheet.NowPlaying }) }
                        MainTabs(tab) { if (it == tab) app.touched() else tab = it }
                    }
                }
            },
        ) { pad ->
            Box(modifier = Modifier.fillMaxSize().padding(pad).consumeWindowInsets(pad)) {
                when (screen) {
                    null ->
                        tabs.SaveableStateProvider(tab) {
                            when (tab) {
                                MainTab.Schedule -> ScheduleTab(changes, today, onSheet = { sheet = it })
                                MainTab.Notes ->
                                    NotesTab(
                                        changes,
                                        reveal = notesFolder,
                                        onRevealed = { notesFolder = null },
                                        onOpenNote = { show(Screen.Note(it)) },
                                        onNewNote = { adding.note(parent = it) },
                                    )
                                MainTab.Vault ->
                                    VaultTab(
                                        changes,
                                        at = photosAt,
                                        onGo = { photosAt = it },
                                        onOpenBackup = { show(Screen.Backup) },
                                        onOpenViewer = { list, index -> viewer = ViewerState(list, index) },
                                        onOpenFile = { sheet = Sheet.File(it) },
                                    )
                                MainTab.Library ->
                                    LibraryTab(
                                        changes,
                                        mediaKind,
                                        onKind = ::openShelf,
                                        onOpenTitle = { show(Screen.Title(it)) },
                                        onSheet = { sheet = it },
                                    )
                                MainTab.Music -> MusicTab(changes, musicAt, onGo = { musicAt = it })
                            }
                        }

                    Screen.Search ->
                        SearchScreen(
                            adding = adding,
                            onBack = ::back,
                            onGo = ::go,
                            onOpen = ::open,
                            onSheet = { sheet = it },
                            onPickFiles = { pickFiles.launch(arrayOf("*/*")) },
                            onPickPhotos = {
                                pickPhotos.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
                            },
                        )
                    Screen.Activity -> ActivityScreen(today, onBack = ::back, onOpenId = ::openId)
                    Screen.Settings -> SettingsScreen(onBack = ::back, onOpen = ::show)
                    Screen.Backup -> BackupScreen(onBack = ::back)
                    is Screen.Note ->
                        key(screen.id) {
                            NoteDetailScreen(screen.id, screen.isNew, onBack = ::back, onOpenId = ::openId, onOpenEntity = ::open)
                        }
                    is Screen.Title ->
                        key(screen.id) { TitleDetailScreen(screen.id, today, onBack = ::back, onOpenId = ::openId, onOpenEntity = ::open) }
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
                onClose = {
                    if (sheet == shown) sheet = null
                    app.touched()
                },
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

private const val SETTLES = 400L
private const val ASKS_AGAIN = 10_000L
private const val LOOKS_FOR_REMINDERS = 60_000L

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun MainBar(title: String, unread: Int, onReminders: () -> Unit, onSearch: () -> Unit, onSettings: () -> Unit) {
    val colors = LocalArzaColors.current
    Column {
        TopAppBar(
            colors =
                TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.background,
                    titleContentColor = MaterialTheme.colorScheme.onBackground,
                ),
            title = { Text(title, style = MaterialTheme.typography.titleLarge) },
            actions = {
                IconButton(onClick = onReminders) {
                    Box {
                        Icon(Icons.Default.Notifications, contentDescription = if (unread > 0) "Reminders, $unread new" else "Reminders")
                        if (unread > 0) Box(Modifier.align(Alignment.TopEnd).size(8.dp).clip(CircleShape).background(colors.rubric))
                    }
                }
                IconButton(onClick = onSearch) { Icon(Icons.Default.Search, contentDescription = "Search or add") }
                IconButton(onClick = onSettings) { Icon(Icons.Default.Settings, contentDescription = "Settings") }
            },
        )
        HorizontalDivider(color = colors.border)
    }
}

@Composable
private fun MainTabs(selected: MainTab, onSelect: (MainTab) -> Unit) {
    val colors = LocalArzaColors.current
    HorizontalDivider(color = colors.border)
    NavigationBar(containerColor = MaterialTheme.colorScheme.background, tonalElevation = 0.dp) {
        for (one in MainTab.entries) {
            NavigationBarItem(
                selected = one == selected,
                onClick = { onSelect(one) },
                icon = { Icon(one.icon, null) },
                label = { Text(one.label) },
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
