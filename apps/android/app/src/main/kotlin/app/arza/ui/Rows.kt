package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.arza.data.EventEntity
import app.arza.data.Priority
import app.arza.data.TaskEntity

val MARK_WIDTH = 36.dp
private const val LARGE = 1.5f

@Composable fun grown(width: Dp): Dp = width * (with(LocalDensity.current) { 12.sp.toDp() } / 12.dp)

@Composable fun textIsLarge() = LocalDensity.current.fontScale >= LARGE

@Composable fun nameLines() = if (textIsLarge()) 2 else 1

@Composable fun timeWidth(): Dp = if (textIsLarge()) 0.dp else grown(74.dp)

@Composable
fun PlanRow(
    time: String?,
    mark: @Composable () -> Unit,
    title: @Composable () -> Unit,
    first: Boolean = false,
    timeColor: Color = LocalArzaColors.current.mutedText,
    about: List<String> = emptyList(),
    repeats: String = "",
    end: @Composable RowScope.() -> Unit = {},
    onOpen: (() -> Unit)?,
) {
    val colors = LocalArzaColors.current
    val small = MaterialTheme.typography.bodySmall
    val above = textIsLarge()
    val beside = if (above && !time.isNullOrEmpty()) small else titleStyle(first)
    val markHeight = maxOf(48.dp, with(LocalDensity.current) { beside.lineHeight.toDp() } + 24.dp)
    Row(
        modifier =
            Modifier.fillMaxWidth().clip(RowShape).let { if (onOpen == null) it else it.clickable(onClick = onOpen) }.heightIn(min = 48.dp)
    ) {
        if (time != null && !above) Text(time, style = small, color = timeColor, modifier = Modifier.width(timeWidth()).alignByBaseline())
        Box(Modifier.width(MARK_WIDTH).height(markHeight), contentAlignment = Alignment.CenterStart) { mark() }
        Column(Modifier.weight(1f).alignByBaseline().padding(vertical = 12.dp)) {
            if (above && !time.isNullOrEmpty()) Text(time, style = small, color = timeColor)
            title()
            if (about.isNotEmpty() || repeats.isNotEmpty())
                FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), itemVerticalAlignment = Alignment.CenterVertically) {
                    about.forEach { Text(it, style = small, color = colors.mutedText) }
                    if (repeats.isNotEmpty())
                        Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically) {
                            Icon(Lucide.Repeat, null, tint = colors.mutedText, modifier = Modifier.size(12.dp))
                            Text(repeats, style = small, color = colors.mutedText)
                        }
                }
        }
        end()
    }
}

@Composable
fun EventDot(over: Boolean, faint: Boolean) {
    val colors = LocalArzaColors.current
    val shape = Modifier.size(8.dp).clip(CircleShape)
    Box(Modifier.width(20.dp), contentAlignment = Alignment.Center) {
        Box(
            if (over) shape.border(1.5.dp, colors.faint, CircleShape)
            else shape.background(if (faint) colors.azurite.copy(alpha = 0.4f) else colors.azurite)
        )
    }
}

@Composable
fun DayLine(line: Line, first: Boolean = false, onSheet: (Sheet) -> Unit, onTick: (TaskEntity) -> Unit) {
    val colors = LocalArzaColors.current
    val task = line.item as? TaskEntity
    val event = line.item as? EventEntity
    val over = line.state == LineState.Over
    PlanRow(
        time = line.time,
        first = first,
        timeColor =
            when {
                line.state == LineState.Late -> colors.rubric
                first -> MaterialTheme.colorScheme.onBackground
                else -> colors.mutedText
            },
        mark = {
            if (task != null) TaskCheck(task) { onTick(task) } else EventDot(over, faint = line.time == "All day" && line.hint.isEmpty())
        },
        title = { PlanTitle(line.item.title, first, over, struck = over && task != null) },
        about = if (over) emptyList() else listOf(line.until, event?.properties?.location.orEmpty()).filter { it.isNotEmpty() },
        repeats = if (over) "" else task?.properties?.let { repeatLabel(it.repeat, it.repeatEvery) }.orEmpty(),
        end = {
            if (line.hint.isNotEmpty())
                Text(
                    line.hint,
                    style = MaterialTheme.typography.bodySmall,
                    color = if (line.state == LineState.Now) colors.azurite else colors.mutedText,
                    modifier = Modifier.padding(start = 10.dp).alignByBaseline(),
                )
        },
        onOpen =
            when {
                line.item.version == 0 -> null
                task != null -> ({ onSheet(Sheet.Task(task.id)) })
                else -> ({ onSheet(Sheet.Event(EventTarget(id = line.item.id))) })
            },
    )
}

@Composable
fun TaskCheck(task: TaskEntity, onToggle: () -> Unit) {
    val colors = LocalArzaColors.current
    val ticked = rememberTicked()
    val p = task.properties
    val done = p.done
    val ring =
        when (p.priority.takeUnless { done }) {
            Priority.High -> colors.rubric
            Priority.Medium -> colors.ochre
            Priority.Low -> colors.azurite
            null -> colors.mutedText.copy(alpha = 0.7f)
        }
    Box(
        modifier =
            Modifier.width(20.dp)
                .requiredSize(48.dp)
                .clip(CircleShape)
                .toggleable(
                    value = done,
                    role = Role.Checkbox,
                    onValueChange = {
                        ticked(it)
                        onToggle()
                    },
                )
                .semantics {
                    contentDescription = task.title.ifBlank { "Untitled task" }
                    onClick(if (done) "Mark not done" else if (p.repeat != null) "Complete (moves to next date)" else "Complete", null)
                },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier =
                Modifier.size(20.dp).clip(CircleShape).background(if (done) ring else Color.Transparent).border(1.5.dp, ring, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (done) Icon(Lucide.CheckBold, null, tint = MaterialTheme.colorScheme.background, modifier = Modifier.size(12.dp))
        }
    }
}

@Composable
fun OverdueLine(task: TaskEntity, due: String, onSheet: (Sheet) -> Unit, onTick: (TaskEntity) -> Unit, onToday: (TaskEntity) -> Unit) {
    val p = task.properties
    PlanRow(
        time = due,
        timeColor = LocalArzaColors.current.rubric,
        mark = { TaskCheck(task) { onTick(task) } },
        title = { PlanTitle(task.title, over = p.done, struck = p.done) },
        repeats = repeatLabel(p.repeat, p.repeatEvery),
        end = { SmallButton("Today", Modifier.padding(start = 8.dp).align(Alignment.CenterVertically)) { onToday(task) } },
        onOpen = { onSheet(Sheet.Task(task.id)) },
    )
}

@Composable private fun titleStyle(first: Boolean) = MaterialTheme.typography.run { if (first) titleLarge else bodyMedium }

@Composable
fun PlanTitle(title: String, first: Boolean = false, over: Boolean = false, struck: Boolean = false) {
    Text(
        title.ifBlank { "Untitled" },
        style = titleStyle(first).copy(textDecoration = if (struck) TextDecoration.LineThrough else TextDecoration.None),
        color = if (over) LocalArzaColors.current.mutedText else MaterialTheme.colorScheme.onBackground,
    )
}

@Composable
fun More(text: String, indent: Boolean = true, onClick: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onClick).heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.bodySmall,
            color = LocalArzaColors.current.mutedText,
            modifier = Modifier.padding(start = if (indent) timeWidth() + MARK_WIDTH else 0.dp),
        )
    }
}
