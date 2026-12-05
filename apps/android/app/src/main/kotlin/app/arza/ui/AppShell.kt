package app.arza.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.PhotoLibrary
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
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshots.SnapshotStateList
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import app.arza.MainActivity
import app.arza.arza
import app.arza.data.AppNotification
import app.arza.data.EntitySummary
import app.arza.data.PhotoItem
import app.arza.data.SeriesView
import app.arza.data.SharedContent
import app.arza.health.HealthSync
import app.arza.push.Push
import app.arza.push.Shade
import kotlinx.coroutines.launch
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

private enum class MainTab(val label: String) {
    Schedule("Calendar"),
    Notes("Notes"),
    Vault("Photos"),
    Library("Media"),
    Music("Music"),
}

private sealed interface DetailRoute {
    data object Search : DetailRoute

    data object Settings : DetailRoute

    data class Note(val id: String) : DetailRoute

    data class Title(val id: String) : DetailRoute

    companion object {
        fun encode(r: DetailRoute): String =
            when (r) {
                Search -> "search"
                Settings -> "settings"
                is Note -> "note:${r.id}"
                is Title -> "title:${r.id}"
            }

        fun decode(s: String): DetailRoute? =
            when {
                s == "search" -> Search
                s == "settings" -> Settings
                s.startsWith("note:") -> Note(s.removePrefix("note:"))
                s.startsWith("title:") -> Title(s.removePrefix("title:"))
                else -> null
            }
    }
}

@Serializable private data class ViewerState(val photos: List<PhotoItem>, val startIndex: Int)

private val routesSaver =
    listSaver<SnapshotStateList<DetailRoute>, String>(
        save = { list -> list.map(DetailRoute::encode) },
        restore = { saved -> mutableStateListOf(*saved.mapNotNull(DetailRoute::decode).toTypedArray()) },
    )

private fun <T> jsonSaver(serializer: KSerializer<T>, keep: (T) -> Boolean = { true }) =
    Saver<MutableState<T?>, String>(
        save = { state -> state.value?.takeIf(keep)?.let { Json.encodeToString(serializer, it) } ?: "" },
        restore = { saved ->
            mutableStateOf(if (saved.isBlank()) null else runCatching { Json.decodeFromString(serializer, saved) }.getOrNull())
        },
    )

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AppShell(
    open: String? = null,
    openEntityId: String? = null,
    openNotificationId: String? = null,
    sharedContent: SharedContent? = null,
    onOpened: () -> Unit = {},
    onSharedHandled: () -> Unit = {},
) {
    val context = LocalContext.current
    val app = context.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    val playing by app.music.player.now.collectAsState()

    var tab by rememberSaveable { mutableStateOf(MainTab.Schedule) }
    val backStack = rememberSaveable(saver = routesSaver) { mutableStateListOf() }
    var refreshSignal by remember { mutableIntStateOf(0) }
    var notifications by remember { mutableStateOf<List<AppNotification>>(emptyList()) }
    var showNotifications by rememberSaveable { mutableStateOf(false) }
    var showQuickCapture by rememberSaveable { mutableStateOf(false) }
    var showNowPlaying by rememberSaveable { mutableStateOf(false) }
    var viewerState by rememberSaveable(saver = jsonSaver(ViewerState.serializer()) { it.photos.size <= 150 }) { mutableStateOf(null) }
    var openFileSheetId by rememberSaveable { mutableStateOf<String?>(null) }
    var openSeriesSheet by rememberSaveable(saver = jsonSaver(SeriesView.serializer())) { mutableStateOf(null) }
    val snackbar = remember { SnackbarHostState() }

    LaunchedEffect(Unit) {
        app.notices.collect { n ->
            launch {
                val result =
                    snackbar.showSnackbar(
                        n.text,
                        actionLabel = n.action,
                        withDismissAction = n.action == null,
                        duration = if (n.action != null) SnackbarDuration.Long else SnackbarDuration.Short,
                    )
                if (result == SnackbarResult.ActionPerformed) n.onAction?.let { act -> app.scope.launch { act() } }
            }
        }
    }

    val askNotifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}

    fun refreshNotifications() {
        scope.launch { runCatching { app.api.notifications() }.onSuccess { notifications = it } }
    }

    fun navigateToEntityType(id: String, type: String) {
        when (type) {
            "note" -> backStack.add(DetailRoute.Note(id))
            "book",
            "movie",
            "show",
            "game",
            "podcast",
            "article" -> backStack.add(DetailRoute.Title(id))
            "series" -> scope.launch { runCatching { app.api.getSeries(id) }.onSuccess { openSeriesSheet = it } }
            "file" -> openFileSheetId = id
            "task",
            "event" -> {
                backStack.clear()
                tab = MainTab.Schedule
            }
            "track",
            "album",
            "artist",
            "playlist" -> {
                backStack.clear()
                tab = MainTab.Music
            }
            else -> backStack.add(DetailRoute.Note(id))
        }
    }

    fun navigateToEntityId(id: String) {
        scope.launch {
            runCatching { app.api.getEntity(id) }
                .onSuccess { e ->
                    if (e.type == "episode" && e.parentId != null) {
                        backStack.add(DetailRoute.Title(e.parentId))
                    } else {
                        navigateToEntityType(e.id, e.type)
                    }
                }
        }
    }

    LaunchedEffect(open, openEntityId, openNotificationId) {
        if (openNotificationId != null) {
            scope.launch {
                runCatching { app.api.markNotificationsRead(listOf(openNotificationId)) }
                runCatching { Shade.sync(app, post = false) }
                refreshNotifications()
            }
        }
        when (open) {
            MainActivity.OPEN_SCHEDULE -> {
                backStack.clear()
                tab = MainTab.Schedule
            }
            MainActivity.OPEN_MUSIC -> {
                backStack.clear()
                tab = MainTab.Music
            }
        }
        if (openEntityId != null) {
            navigateToEntityId(openEntityId)
        }
        if (open != null || openEntityId != null || openNotificationId != null) onOpened()
    }

    LaunchedEffect(Unit) {
        app.music.player.attach()
        refreshNotifications()
        if (Push.available && Build.VERSION.SDK_INT >= 33) {
            val prefs = context.getSharedPreferences("push", Context.MODE_PRIVATE)
            val granted =
                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
            if (!granted && !prefs.getBoolean("asked", false)) {
                prefs.edit { putBoolean("asked", true) }
                askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
        HealthSync.syncIfDue(app)
        app.flushDrafts { id, title ->
            app.notify("“${title.ifBlank { "Untitled" }}” changed somewhere else before your edit on this phone was saved.", "Open") {
                navigateToEntityId(id)
            }
        }
    }

    BackHandler(enabled = viewerState != null || backStack.isNotEmpty() || tab != MainTab.Schedule) {
        if (viewerState != null) {
            viewerState = null
        } else if (backStack.isNotEmpty()) {
            backStack.removeAt(backStack.lastIndex)
            refreshSignal++
        } else {
            tab = MainTab.Schedule
        }
    }

    val currentDetail = backStack.lastOrNull()
    val unreadCount = remember(notifications) { notifications.count { it.readAt == null } }

    Box(modifier = Modifier.fillMaxSize()) {
        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            snackbarHost = { SnackbarHost(snackbar) },
            topBar = {
                if (currentDetail == null) {
                    Column {
                        TopAppBar(
                            colors =
                                TopAppBarDefaults.topAppBarColors(
                                    containerColor = MaterialTheme.colorScheme.background,
                                    titleContentColor = MaterialTheme.colorScheme.onBackground,
                                ),
                            title = { Text(tab.label, style = MaterialTheme.typography.titleLarge) },
                            actions = {
                                IconButton(
                                    onClick = {
                                        refreshNotifications()
                                        showNotifications = true
                                    }
                                ) {
                                    Box {
                                        Icon(
                                            Icons.Default.Notifications,
                                            contentDescription = if (unreadCount > 0) "Reminders, $unreadCount new" else "Reminders",
                                        )
                                        if (unreadCount > 0) {
                                            Box(
                                                modifier =
                                                    Modifier.align(Alignment.TopEnd).size(8.dp).clip(CircleShape).background(colors.rubric)
                                            )
                                        }
                                    }
                                }
                                IconButton(onClick = { backStack.add(DetailRoute.Search) }) {
                                    Icon(Icons.Default.Search, contentDescription = "Search")
                                }
                                IconButton(onClick = { backStack.add(DetailRoute.Settings) }) {
                                    Icon(Icons.Default.Settings, contentDescription = "Settings")
                                }
                            },
                        )
                        HorizontalDivider(color = colors.border, thickness = 1.dp)
                    }
                }
            },
            floatingActionButton = {
                if (currentDetail == null && tab != MainTab.Music) {
                    FloatingActionButton(
                        onClick = { showQuickCapture = true },
                        shape = CircleShape,
                        containerColor = MaterialTheme.colorScheme.primary,
                        contentColor = MaterialTheme.colorScheme.onPrimary,
                        elevation = FloatingActionButtonDefaults.elevation(defaultElevation = 3.dp),
                    ) {
                        Icon(Icons.Default.Add, contentDescription = "Quick capture")
                    }
                }
            },
            bottomBar = {
                if (currentDetail == null) {
                    Column(modifier = Modifier.background(MaterialTheme.colorScheme.background)) {
                        playing?.let { now -> MiniPlayerBar(now = now, onOpenSheet = { showNowPlaying = true }) }
                        HorizontalDivider(color = colors.border, thickness = 1.dp)
                        NavigationBar(
                            containerColor = MaterialTheme.colorScheme.background,
                            tonalElevation = 0.dp,
                        ) {
                            val itemColors =
                                NavigationBarItemDefaults.colors(
                                    selectedIconColor = MaterialTheme.colorScheme.onBackground,
                                    selectedTextColor = MaterialTheme.colorScheme.onBackground,
                                    indicatorColor = colors.surfaceRaised,
                                    unselectedIconColor = colors.mutedText,
                                    unselectedTextColor = colors.mutedText,
                                )
                            NavigationBarItem(
                                selected = tab == MainTab.Schedule,
                                onClick = {
                                    if (tab == MainTab.Schedule) refreshSignal++
                                    tab = MainTab.Schedule
                                },
                                icon = { Icon(Icons.Default.CalendarMonth, null) },
                                label = { Text(MainTab.Schedule.label) },
                                colors = itemColors,
                            )
                            NavigationBarItem(
                                selected = tab == MainTab.Notes,
                                onClick = {
                                    if (tab == MainTab.Notes) refreshSignal++
                                    tab = MainTab.Notes
                                },
                                icon = { Icon(Icons.Default.Description, null) },
                                label = { Text(MainTab.Notes.label) },
                                colors = itemColors,
                            )
                            NavigationBarItem(
                                selected = tab == MainTab.Vault,
                                onClick = {
                                    if (tab == MainTab.Vault) refreshSignal++
                                    tab = MainTab.Vault
                                },
                                icon = { Icon(Icons.Default.PhotoLibrary, null) },
                                label = { Text(MainTab.Vault.label) },
                                colors = itemColors,
                            )
                            NavigationBarItem(
                                selected = tab == MainTab.Library,
                                onClick = {
                                    if (tab == MainTab.Library) refreshSignal++
                                    tab = MainTab.Library
                                },
                                icon = { Icon(Icons.AutoMirrored.Filled.LibraryBooks, null) },
                                label = { Text(MainTab.Library.label) },
                                colors = itemColors,
                            )
                            NavigationBarItem(
                                selected = tab == MainTab.Music,
                                onClick = {
                                    if (tab == MainTab.Music) refreshSignal++
                                    tab = MainTab.Music
                                },
                                icon = { Icon(Icons.Default.MusicNote, null) },
                                label = { Text(MainTab.Music.label) },
                                colors = itemColors,
                            )
                        }
                    }
                }
            },
        ) { pad ->
            Box(modifier = Modifier.fillMaxSize().padding(pad)) {
                when (val detail = currentDetail) {
                    null ->
                        when (tab) {
                            MainTab.Schedule -> ScheduleTab(refreshSignal = refreshSignal)
                            MainTab.Notes ->
                                NotesTab(
                                    refreshSignal = refreshSignal,
                                    onOpenNote = { backStack.add(DetailRoute.Note(it)) },
                                )
                            MainTab.Vault ->
                                VaultTab(
                                    refreshSignal = refreshSignal,
                                    onOpenSettings = { backStack.add(DetailRoute.Settings) },
                                    onOpenViewer = { list, idx -> viewerState = ViewerState(list, idx) },
                                    onOpenEntitySummary = { e -> navigateToEntityType(e.id, e.type) },
                                )
                            MainTab.Library ->
                                LibraryTab(
                                    refreshSignal = refreshSignal,
                                    onOpenTitle = { backStack.add(DetailRoute.Title(it)) },
                                )
                            MainTab.Music -> MusicTab(refreshSignal = refreshSignal)
                        }

                    DetailRoute.Search ->
                        SearchAndActivityScreen(
                            onBack = { backStack.removeAt(backStack.lastIndex) },
                            onOpenEntitySummary = { e -> navigateToEntityType(e.id, e.type) },
                            onOpenEntityId = { id -> navigateToEntityId(id) },
                        )

                    DetailRoute.Settings -> SettingsScreen(onBack = { backStack.removeAt(backStack.lastIndex) })

                    is DetailRoute.Note ->
                        NoteDetailScreen(
                            noteId = detail.id,
                            onBack = {
                                backStack.removeAt(backStack.lastIndex)
                                refreshSignal++
                            },
                            onOpenEntityId = { id -> navigateToEntityId(id) },
                            onOpenEntitySummary = { e -> navigateToEntityType(e.id, e.type) },
                        )

                    is DetailRoute.Title ->
                        TitleDetailScreen(
                            entityId = detail.id,
                            onBack = {
                                backStack.removeAt(backStack.lastIndex)
                                refreshSignal++
                            },
                            onOpenEntityId = { id -> navigateToEntityId(id) },
                            onOpenEntitySummary = { e -> navigateToEntityType(e.id, e.type) },
                        )
                }
            }
        }

        viewerState?.let { vs ->
            PhotoViewerOverlay(
                photos = vs.photos,
                startIndex = vs.startIndex,
                onDismiss = {
                    viewerState = null
                    refreshSignal++
                },
                onUpdated = { updated -> viewerState = vs.copy(photos = vs.photos.map { if (it.id == updated.id) updated else it }) },
                onDeleted = { deletedId ->
                    val next = vs.photos.filterNot { it.id == deletedId }
                    if (next.isEmpty()) {
                        viewerState = null
                        refreshSignal++
                    } else {
                        viewerState = ViewerState(next, vs.startIndex.coerceAtMost(next.lastIndex))
                    }
                },
            )
        }
    }

    if (showNotifications) {
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { showNotifications = false },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            NotificationsSheet(
                notifications = notifications,
                onMarkAllRead = {
                    scope.launch {
                        markAllReadAndSync(app)
                        refreshNotifications()
                    }
                },
                onTapNotification = { n ->
                    showNotifications = false
                    scope.launch {
                        if (n.readAt == null) {
                            runCatching { app.api.markNotificationsRead(listOf(n.id)) }
                            runCatching { Shade.sync(app, post = false) }
                            refreshNotifications()
                        }
                    }
                    n.entityId?.let { navigateToEntityId(it) }
                },
            )
        }
    }

    if (showQuickCapture) {
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { showQuickCapture = false },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            QuickCaptureSheet(
                onCreatedNote = { noteId ->
                    showQuickCapture = false
                    refreshSignal++
                    backStack.add(DetailRoute.Note(noteId))
                },
                onDone = {
                    showQuickCapture = false
                    refreshSignal++
                },
            )
        }
    }

    if (showNowPlaying && playing != null) {
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { showNowPlaying = false },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            NowPlayingSheetContent(now = playing!!)
        }
    }

    openFileSheetId?.let { fid ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { openFileSheetId = null },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            FileDetailSheet(
                fileId = fid,
                onDismiss = { openFileSheetId = null },
                onChanged = {
                    openFileSheetId = null
                    refreshSignal++
                },
                onOpenEntity = { e: EntitySummary ->
                    openFileSheetId = null
                    navigateToEntityType(e.id, e.type)
                },
            )
        }
    }

    openSeriesSheet?.let { series ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = { openSeriesSheet = null },
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            SeriesDetailSheet(
                series = series,
                onOpenTitle = { titleId ->
                    openSeriesSheet = null
                    backStack.add(DetailRoute.Title(titleId))
                },
            )
        }
    }

    sharedContent?.let { sc ->
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(
            onDismissRequest = onSharedHandled,
            sheetState = sheetState,
            containerColor = MaterialTheme.colorScheme.background,
        ) {
            ShareIntakeSheet(
                shared = sc,
                onDone = {
                    onSharedHandled()
                    refreshSignal++
                },
            )
        }
    }
}
