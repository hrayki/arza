package app.arza.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.imePadding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SheetValue
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.TitleKind
import app.arza.music.NowPlaying
import java.io.File
import java.time.LocalDate
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable
sealed interface Sheet {
    @Serializable data class Task(val id: String) : Sheet

    @Serializable data class Event(val target: EventTarget) : Sheet

    @Serializable data class File(val id: String) : Sheet

    @Serializable data class LookUp(val kind: TitleKind, val words: String = "") : Sheet

    @Serializable data object Reminders : Sheet

    @Serializable data object NowPlaying : Sheet

    @Serializable data class ToPlaylist(val song: String) : Sheet

    @Serializable data object Places : Sheet

    @Serializable data object Add : Sheet
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Sheets(
    sheet: Sheet,
    today: LocalDate,
    here: Place?,
    ownActs: () -> List<PageAct>,
    ways: List<PageAct>,
    onGo: (Place) -> Unit,
    onClose: () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
    onAdded: (Entity) -> Unit,
    onShow: (Screen) -> Unit,
    onSheet: (Sheet) -> Unit,
    notices: SnackbarHostState,
) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val playing by app.music.player.now.collectAsState()
    var unsaved by remember(sheet) { mutableStateOf<String?>(null) }
    var asks by remember(sheet) { mutableStateOf(false) }
    val state =
        rememberModalBottomSheetState(
            skipPartiallyExpanded = true,
            confirmValueChange = { to -> (to != SheetValue.Hidden || unsaved == null).also { if (!it) asks = true } },
        )
    val stopped = sheet == Sheet.NowPlaying && playing == null
    LaunchedEffect(stopped) { if (stopped) onClose() }
    if (stopped) return

    fun close(then: () -> Unit = {}) {
        scope
            .launch { state.hide() }
            .invokeOnCompletion {
                onClose()
                then()
            }
    }

    fun open(item: Entity) = close { onOpen(item) }

    fun openId(id: String) = close { onOpenId(id) }

    BottomSheet(onClose, state) {
        BackHandler(enabled = unsaved != null) { asks = true }
        Box {
            when (sheet) {
                is Sheet.Task -> TaskSheet(sheet.id, today, ::close, ::openId)
                is Sheet.Event ->
                    EventSheet(
                        sheet.target,
                        onDirty = { unsaved = it },
                        onCancel = { if (unsaved == null) close() else asks = true },
                        onDone = {
                            unsaved = null
                            close()
                        },
                        onAdded = onAdded,
                    )
                is Sheet.File -> FileDetailSheet(sheet.id, onClose = ::close, onOpenEntity = ::open)
                is Sheet.LookUp -> AddTitleSheet(sheet.kind, sheet.words, onClose = ::close, onOpen = ::openId)
                Sheet.Reminders -> NotificationsSheet(onOpenId = ::openId)
                Sheet.NowPlaying -> playing?.let { NowPlayingSheet(it, onSheet, onShow = { screen -> close { onShow(screen) } }) }
                is Sheet.ToPlaylist -> PlaylistsSheet(sheet.song, onClose = ::close, onOpen = { onShow(Screen.MusicItem(it)) })
                Sheet.Places -> PlacesSheet(here) { place -> close { onGo(place) } }
                Sheet.Add -> {
                    val own = remember { ownActs() }
                    AddSheet(here?.label.orEmpty(), own, ways) { act -> close(act.run) }
                }
            }
            SnackbarHost(notices, modifier = Modifier.align(Alignment.BottomCenter).imePadding())
        }
    }
    if (asks) {
        AlertDialog(
            onDismissRequest = { asks = false },
            title = { Text("Leave without saving?", style = MaterialTheme.typography.titleLarge) },
            text = { Text("What you changed in ${unsaved?.trim()?.ifEmpty { null }?.let { "“$it”" } ?: "this event"} is dropped.") },
            confirmButton = {
                QuietButton(
                    onClick = {
                        (sheet as? Sheet.Event)?.let { app.events.drop(it.target.key) }
                        asks = false
                        unsaved = null
                        close()
                    }
                ) {
                    Text("Leave", color = LocalArzaColors.current.rubric)
                }
            },
            dismissButton = { QuietButton(onClick = { asks = false }) { Text("Cancel") } },
        )
    }
}
