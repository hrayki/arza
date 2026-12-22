package app.arza.ui

import android.provider.Settings
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Action
import app.arza.data.Activity
import app.arza.data.ActorKind
import app.arza.data.Deleted
import app.arza.data.EntityType
import app.arza.data.Subject
import app.arza.data.asA
import app.arza.data.attempt
import app.arza.data.userMessage
import java.time.LocalDate
import java.time.temporal.ChronoUnit
import kotlinx.coroutines.launch

private const val PAGE = 50

private fun did(action: Action?): String =
    when (action) {
        Action.Created -> "added"
        Action.Updated,
        null -> "changed"
        Action.Deleted -> "deleted"
        Action.Linked -> "linked"
        Action.Unlinked -> "unlinked"
        Action.Fetched -> "fetched"
        Action.Shared -> "shared"
        Action.Requested -> "requested"
        Action.Downloaded -> "downloaded"
        Action.Started -> "started"
    }

private val undoable = setOf(Action.Created, Action.Updated, Action.Deleted, Action.Linked, Action.Unlinked)

private fun canUndo(a: Activity) = a.action in undoable && (a.entityId != null || a.changes.type == Subject.Settings)

private fun whatHappened(a: Activity): String {
    val who = if (a.actorKind == ActorKind.User) "You" else a.actorLabel.ifBlank { "An app" }
    return when (a.changes.type) {
        Subject.Settings -> "$who changed this setting"
        Subject.Address -> "$who ${did(a.action)} this address"
        Subject.Update -> "$who ${did(a.action)} this update"
        else -> "$who ${did(a.action)} this ${typeName(a.changes.type?.asA<EntityType>()).lowercase()}"
    }
}

private fun whenLabel(a: Activity, today: LocalDate): String {
    val day = runCatching { LocalDate.parse(localDay(a.createdAt)) }.getOrDefault(today)
    return when (ChronoUnit.DAYS.between(day, today)) {
        in Long.MIN_VALUE..0L -> "Today"
        1L -> "Yesterday"
        in 2L..6L -> "This week"
        else -> "Earlier"
    }
}

@Composable
fun ActivityScreen(today: LocalDate, onBack: () -> Unit, onOpenId: (String) -> Unit) {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val colors = LocalArzaColors.current
    var deleted by rememberSaveable { mutableStateOf(false) }
    var reloads by remember { mutableIntStateOf(0) }
    val pages =
        remember(deleted) {
            Pages<Activity>(PAGE, { it.id }) { limit, offset ->
                val got = app.api.listActivity(action = Action.Deleted.takeIf { deleted }, limit = minOf(limit, 200), offset = offset)
                Page(got, offset + got.size + if (got.size < minOf(limit, 200)) 0 else 1)
            }
        }
    val changes by app.changes.collectAsState()
    LaunchedEffect(pages, reloads, changes) { pages.refresh() }
    val list = rememberLazyListState()
    LoadMore(list, pages)

    fun undo(a: Activity) {
        scope.launch {
            attempt { app.api.undoActivity(a.id) }
                .onSuccess { app.notify(if (a.action == Action.Deleted) "Restored" else "Undone") }
                .onFailure { app.notify(it.userMessage()) }
            reloads++
        }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        DetailTopBar(title = "Recent activity", onBack = onBack)
        HorizontalDivider(color = colors.border)
        SegmentedPills(
            options = listOf("Everything", "Deleted"),
            selectedIndex = if (deleted) 1 else 0,
            onSelect = { deleted = it == 1 },
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
        )
        val items = pages.items
        when {
            items == null -> pages.error?.let { ErrorState(it, onRetry = { reloads++ }) } ?: LoadingState()
            items.isEmpty() ->
                Text(
                    if (deleted) "Nothing deleted." else "Nothing has changed yet.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = colors.mutedText,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth().padding(vertical = 48.dp),
                )
            else ->
                LazyColumn(state = list, modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 32.dp)) {
                    pages.error?.let { why ->
                        item(key = "error") { InlineNotice(why, Modifier.padding(horizontal = 16.dp)) { reloads++ } }
                    }
                    items
                        .groupBy { whenLabel(it, today) }
                        .forEach { (label, group) ->
                            item(key = label) { SectionLabel(label, Modifier.padding(horizontal = 16.dp)) }
                            items(group, key = { it.id }) { a -> ActivityRow(a, onOpenId, onUndo = { undo(a) }) }
                        }
                }
        }
    }
}

@Composable
private fun ActivityRow(a: Activity, onOpenId: (String) -> Unit, onUndo: () -> Unit) {
    val colors = LocalArzaColors.current
    val gone = if (a.action == Action.Deleted) a.undoneAt == null else a.action == Action.Created && a.undoneAt != null
    val id = a.entityId?.takeIf { !gone }
    val type = a.changes.type?.asA<EntityType>()
    Row(
        modifier =
            Modifier.fillMaxWidth()
                .let { if (id != null) it.clickable { onOpenId(id) } else it }
                .heightIn(min = 56.dp)
                .padding(start = 16.dp, end = 8.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(
            if (type != null) typeIcon(type) else Icons.Default.Settings,
            null,
            tint = typeColor(type),
            modifier = Modifier.size(20.dp),
        )
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                a.changes.title?.takeIf { it.isNotBlank() } ?: "Untitled",
                style = MaterialTheme.typography.bodyMedium,
                maxLines = if (a.action == Action.Fetched) Int.MAX_VALUE else 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                listOf(whatHappened(a), formatRelativeTime(a.createdAt)).filter { it.isNotBlank() }.joinToString(" · "),
                style = MaterialTheme.typography.bodySmall,
                color = colors.mutedText,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (canUndo(a)) {
            if (a.undoneAt != null) {
                Text(
                    "Undone",
                    style = MaterialTheme.typography.labelMedium,
                    color = colors.mutedText,
                    modifier = Modifier.padding(horizontal = 12.dp),
                )
            } else {
                TextButton(onClick = onUndo) { Text(if (a.action == Action.Deleted) "Restore" else "Undo") }
            }
        }
    }
}
