package app.arza.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.imePadding
import androidx.compose.material.icons.filled.Event
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.SheetValue
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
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
import kotlinx.serialization.Serializable

@Serializable
sealed interface Sheet {
    @Serializable data class Task(val id: String) : Sheet

    @Serializable data class Event(val target: EventTarget) : Sheet

    @Serializable data class File(val id: String) : Sheet

    @Serializable data class Series(val id: String) : Sheet

    @Serializable data class LookUp(val kind: TitleKind, val words: String = "") : Sheet

    @Serializable data object Reminders : Sheet

    @Serializable data object NowPlaying : Sheet
}

@Serializable
sealed interface Screen {
    @Serializable data object Search : Screen

    @Serializable data object Activity : Screen

    @Serializable data object Settings : Screen

    @Serializable data object Backup : Screen

    @Serializable data class Note(val id: String, val isNew: Boolean = false) : Screen

    @Serializable data class Title(val id: String) : Screen
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Sheets(
    sheet: Sheet,
    today: LocalDate,
    onClose: () -> Unit,
    onOpen: (Entity) -> Unit,
    onOpenId: (String) -> Unit,
    onAdded: (Entity) -> Unit,
    notices: SnackbarHostState,
) {
    val app = LocalContext.current.arza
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

    fun open(item: Entity) {
        onClose()
        onOpen(item)
    }

    fun openId(id: String) {
        onClose()
        onOpenId(id)
    }

    ModalBottomSheet(onDismissRequest = onClose, sheetState = state, containerColor = MaterialTheme.colorScheme.background) {
        BackHandler(enabled = unsaved != null) { asks = true }
        Box {
            when (sheet) {
                is Sheet.Task -> TaskSheet(sheet.id, today, onClose, ::openId)
                is Sheet.Event ->
                    EventSheet(
                        sheet.target,
                        onDirty = { unsaved = it },
                        onCancel = { if (unsaved == null) onClose() else asks = true },
                        onDone = onClose,
                        onAdded = onAdded,
                    )
                is Sheet.File -> FileDetailSheet(sheet.id, onClose = onClose, onOpenEntity = ::open)
                is Sheet.Series -> SeriesSheet(sheet.id, onOpenTitle = ::openId)
                is Sheet.LookUp -> AddCatalogSheet(sheet.kind, sheet.words, onClose = onClose, onOpen = ::openId)
                Sheet.Reminders -> NotificationsSheet(onOpenId = ::openId)
                Sheet.NowPlaying -> playing?.let { NowPlayingSheetContent(it) }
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
                TextButton(
                    onClick = {
                        (sheet as? Sheet.Event)?.let { app.events.drop(it.target.key) }
                        asks = false
                        onClose()
                    }
                ) {
                    Text("Leave", color = LocalArzaColors.current.rubric)
                }
            },
            dismissButton = { TextButton(onClick = { asks = false }) { Text("Cancel") } },
        )
    }
}
