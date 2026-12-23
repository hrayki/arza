package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.toMutableStateList
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Action
import app.arza.data.Activity
import app.arza.data.ActorKind
import app.arza.data.Deleted
import app.arza.data.EntityType
import app.arza.data.Fetched
import app.arza.data.Subject
import app.arza.data.asA
import app.arza.data.attempt
import app.arza.data.userMessage
import kotlinx.coroutines.launch

private val undoable = setOf(Action.Created, Action.Updated, Action.Deleted, Action.Linked, Action.Unlinked)

private fun canUndo(a: Activity) = a.changes.type == Subject.Settings || (a.entityId != null && a.action in undoable)

private fun titleOf(a: Activity) = a.changes.title?.ifBlank { null } ?: "Untitled"

@Composable
fun ActivityScreen(shown: ActivityShown, onTurn: (ActivityShown) -> Unit, onOpenId: (String) -> Unit, onShow: (Screen) -> Unit) {
    val app = LocalContext.current.arza
    val pages = remember(shown) { app.questions.activity(shown) }
    val answer = rememberAnswer(pages.question)
    val now by answer.now.collectAsState()
    val list = rememberLazyListState()
    val today = rememberToday()
    LoadMore(list, pages, answer)
    ToTop { list.animateScrollToItem(0) }
    val days = remember(now.value) { now.value?.items?.let(::arrangeActivity) }
    val open = rememberSaveable(saver = listSaver({ it.toList() }, { it.toMutableStateList() })) { mutableStateListOf<String>() }
    val undoing = remember { mutableStateListOf<String>() }

    fun undo(a: Activity) {
        undoing += a.id
        app.scope.launch {
            attempt { app.api.undoActivity(a.id) }
                .onSuccess { app.answers.changedEverything() }
                .onFailure {
                    app.notify("“${titleOf(a)}” wasn't ${if (a.action == Action.Deleted) "restored" else "undone"}: ${it.userMessage()}")
                }
            undoing -= a.id
        }
    }

    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
        PageTabs(ActivityShown.entries.map { it to it.label }, shown, onTurn, Modifier.padding(top = 4.dp))
        LazyColumn(Modifier.widthIn(max = PageWidth).fillMaxSize(), list, contentPadding = pagePadding(4)) {
            top { OutOfDate(answer, now) }
            if (days == null) return@LazyColumn item(key = "waiting") { NotYet(answer, now) }
            if (days.isEmpty()) item(key = "nothing") { Nothing(shown) { onShow(settingAt(SettingRow.Connect)) } }
            for ((day, rows) in days) {
                item(key = "day $day") { DayLabel(dayInWords(day, today)) }
                items(rows, key = { "$day ${it.key}" }) { row ->
                    Column {
                        when (row) {
                            is ActivityRow.Thing -> ThingRow(row.acts, undoing, onOpenId, ::undo)
                            is ActivityRow.Many ->
                                ManyRow(row.alike, row.key in open, undoing, onOpenId, ::undo) {
                                    if (!open.remove(row.key)) open += row.key
                                }
                        }
                        HorizontalDivider(color = LocalArzaColors.current.border)
                    }
                }
            }
            item(key = "rest") { NoMore(pages, answer, now) }
        }
    }
}

@Composable
private fun Nothing(shown: ActivityShown, onConnect: () -> Unit) {
    when (shown) {
        ActivityShown.Everything ->
            Teach("Nothing has changed yet", "What you and your AI add, change and delete shows up here, and can be undone.")
        ActivityShown.Deleted -> Teach("Nothing deleted", "What you delete stays here for 30 days, so you can bring it back.")
        ActivityShown.ByAi ->
            Teach(
                "No AI has done anything here yet",
                "Everything an AI you connect reads from the web, adds or changes shows up here, and can be undone.",
            ) {
                OutlineButton(onConnect) { Text("Connect an AI") }
            }
    }
}

@Composable
fun ByAI(name: String) {
    val color = LocalArzaColors.current.verdigris
    Row(
        Modifier.clip(CircleShape).background(color.copy(alpha = 0.12f)).padding(horizontal = 8.dp, vertical = 1.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(Lucide.Bot, null, tint = color, modifier = Modifier.size(14.dp))
        Text(name, style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Normal), color = color)
    }
}

@Composable
private fun By(a: Activity) {
    if (a.actorKind == ActorKind.User) return
    ByAI(if (a.actorKind == ActorKind.Client) a.actorLabel.ifEmpty { "An AI" } else "Arza")
}

private val WORDS_FROM = 32.dp

@Composable
private fun Face(a: Activity) {
    val type = a.changes.type?.asA<EntityType>()
    Icon(
        when {
            type != null -> typeIcon(type)
            a.changes.type == Subject.Address -> Lucide.Globe
            else -> Lucide.Settings
        },
        null,
        tint = typeColor(type),
        modifier = Modifier.width(WORDS_FROM).padding(end = 14.dp).size(18.dp),
    )
}

@Composable
private fun ThingRow(acts: List<Activity>, undoing: List<String>, onOpenId: (String) -> Unit, onUndo: (Activity) -> Unit) {
    val a = acts[0]
    val gone = if (a.action == Action.Deleted) a.undoneAt == null else a.action == Action.Created && a.undoneAt != null
    val id = a.entityId.takeUnless { gone }
    Column(Modifier.padding(vertical = 6.dp)) {
        Row(
            Modifier.fillMaxWidth().clip(RowShape).clickable(enabled = id != null) { id?.let(onOpenId) }.heightIn(min = 40.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Face(a)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), itemVerticalAlignment = Alignment.CenterVertically) {
                Text(titleOf(a), style = MaterialTheme.typography.bodyMedium)
                By(a)
            }
        }
        acts.forEachIndexed { at, act -> ActRow(act, sayActivity(act), fixed = gone && at > 0, act.id in undoing) { onUndo(act) } }
    }
}

@Composable
private fun ActRow(a: Activity, says: String, fixed: Boolean, busy: Boolean, onSays: (() -> Unit)? = null, onUndo: () -> Unit) {
    val muted = LocalArzaColors.current.mutedText
    val small = MaterialTheme.typography.bodySmall
    val deleted = a.action == Action.Deleted
    val back = if (deleted) "Restore" else "Undo"
    val at = momentIn(a.createdAt)?.let(::timeOf).orEmpty()
    Row(Modifier.fillMaxWidth().heightIn(min = 40.dp).padding(start = WORDS_FROM), verticalAlignment = Alignment.CenterVertically) {
        if (!textIsLarge()) Text(at, style = small, color = muted, modifier = Modifier.width(grown(44.dp)))
        Text(
            if (textIsLarge()) "$at  $says" else says,
            style = small.copy(textDecoration = if (a.undoneAt != null) TextDecoration.LineThrough else TextDecoration.None),
            color = muted,
            modifier =
                Modifier.weight(1f)
                    .let { if (onSays == null) it else it.clip(RowShape).clickable(onClick = onSays) }
                    .padding(vertical = 8.dp),
        )
        if (fixed || !canUndo(a)) return@Row
        if (a.undoneAt != null)
            Text(if (deleted) "Restored" else "Undone", style = small, color = muted, modifier = Modifier.padding(start = 12.dp))
        else
            QuietButton(
                onUndo,
                Modifier.offset(x = 12.dp).semantics { contentDescription = "$back: ${titleOf(a)}, $says" },
                enabled = !busy,
            ) {
                ButtonIcon(Lucide.RotateCcw)
                Text(back)
            }
    }
}

private const val NAMED = 6

@Composable
private fun ManyRow(
    alike: List<Activity>,
    open: Boolean,
    undoing: List<String>,
    onOpenId: (String) -> Unit,
    onUndo: (Activity) -> Unit,
    onTurn: () -> Unit,
) {
    val a = alike[0]
    val colors = LocalArzaColors.current
    val name = typeName(a.changes.type?.asA<EntityType>()).lowercase()
    val things = plural(alike.size, name, if (name == "series") name else "${name}s")
    Column(Modifier.padding(vertical = 6.dp)) {
        Row(
            Modifier.fillMaxWidth()
                .clip(RowShape)
                .clickable(onClickLabel = if (open) "close" else "show each", onClick = onTurn)
                .heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Face(a)
            Column(Modifier.weight(1f)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), itemVerticalAlignment = Alignment.CenterVertically) {
                    Text(
                        if (a.action == Action.Fetched) "Read ${plural(alike.size, "page")}"
                        else "${sayActivity(a).substringBefore(' ')} $things",
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    By(a)
                }
                if (!open)
                    Text(
                        "${momentIn(a.createdAt)?.let(::timeOf).orEmpty()}  ${alike.take(NAMED).joinToString(", ", transform = ::titleOf)}",
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        maxLines = nameLines(),
                        overflow = TextOverflow.Ellipsis,
                    )
            }
            Icon(if (open) Lucide.ChevronDown else Lucide.ChevronRight, null, tint = colors.mutedText, modifier = Modifier.size(18.dp))
        }
        if (open)
            for (act in alike) {
                val id = act.entityId.takeUnless { act.action == Action.Deleted && act.undoneAt == null }
                ActRow(act, titleOf(act), fixed = false, act.id in undoing, onSays = id?.let { { onOpenId(it) } }) { onUndo(act) }
            }
    }
}
