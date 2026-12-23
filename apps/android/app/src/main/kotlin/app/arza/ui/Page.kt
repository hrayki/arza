package app.arza.ui

import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.offset

val PageWidth = 640.dp
val PageMargin = 16.dp

val LocalBelow = staticCompositionLocalOf { 0.dp }

@Composable
fun pagePadding(top: Int = 8) = PaddingValues(start = PageMargin, end = PageMargin, top = top.dp, bottom = 32.dp + LocalBelow.current)

private fun Modifier.fadingWhereMoreFollows(scroll: ScrollState) = graphicsLayer {
    compositingStrategy = CompositingStrategy.Offscreen
}
    .drawWithContent {
        drawContent()
        val edge = 32.dp.toPx()
        val behind = (scroll.value / edge).coerceIn(0f, 1f)
        val ahead = if (scroll.maxValue == Int.MAX_VALUE) 0f else ((scroll.maxValue - scroll.value) / edge).coerceIn(0f, 1f)
        val part = Size(edge, size.height)
        val clear = Color.Black.copy(alpha = 1f - behind)
        if (behind > 0f)
            drawRect(Brush.horizontalGradient(listOf(clear, Color.Black), endX = edge), size = part, blendMode = BlendMode.DstIn)
        val from = size.width - edge
        val last = Color.Black.copy(alpha = 1f - ahead)
        if (ahead > 0f)
            drawRect(
                Brush.horizontalGradient(listOf(Color.Black, last), startX = from, endX = size.width),
                topLeft = Offset(from, 0f),
                size = part,
                blendMode = BlendMode.DstIn,
            )
    }

@Composable
fun Sideways(
    modifier: Modifier = Modifier,
    arrangement: Arrangement.Horizontal = Arrangement.Start,
    padding: PaddingValues = PaddingValues(),
    content: @Composable RowScope.() -> Unit,
) {
    val scroll = rememberScrollState()
    Row(
        modifier.fadingWhereMoreFollows(scroll).horizontalScroll(scroll).padding(padding),
        horizontalArrangement = arrangement,
        verticalAlignment = Alignment.CenterVertically,
        content = content,
    )
}

fun Modifier.bleed(by: Dp) = layout { item, limits ->
    val more = by.roundToPx()
    val placed = item.measure(limits.offset(horizontal = 2 * more))
    layout(placed.width - 2 * more, placed.height) { placed.place(-more, 0) }
}

@Composable
private fun rememberInView(chosen: Boolean): BringIntoViewRequester {
    val asks = remember { BringIntoViewRequester() }
    LaunchedEffect(chosen) { if (chosen) asks.bringIntoView() }
    return asks
}

@Composable
fun <T> PageTabs(options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    Box(modifier.fillMaxWidth(), contentAlignment = Alignment.BottomStart) {
        HorizontalDivider(Modifier.padding(horizontal = PageMargin), color = colors.border)
        Sideways(Modifier.selectableGroup(), padding = PaddingValues(horizontal = 8.dp)) {
            for ((value, label) in options) {
                val on = value == selected
                Column(
                    modifier =
                        Modifier.bringIntoViewRequester(rememberInView(on))
                            .clip(RowShape)
                            .selectable(selected = on, role = Role.Tab) { onSelect(value) }
                            .heightIn(min = 48.dp)
                            .width(IntrinsicSize.Max)
                            .padding(horizontal = 8.dp),
                    verticalArrangement = Arrangement.Bottom,
                ) {
                    Text(
                        label,
                        style = MaterialTheme.typography.bodyMedium.copy(fontWeight = if (on) FontWeight.Medium else FontWeight.Normal),
                        color = if (on) MaterialTheme.colorScheme.onBackground else colors.mutedText,
                        maxLines = 1,
                        modifier = Modifier.padding(top = 12.dp, bottom = 10.dp),
                    )
                    Box(Modifier.fillMaxWidth().height(2.dp).background(if (on) colors.rubric else Color.Transparent))
                }
            }
        }
    }
}

class Chip<T>(val id: T, val label: String, val count: Int? = null)

@Composable
fun <T> FilterChips(options: List<Chip<T>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier) =
    FilterChips(options, { it == selected }, onSelect, modifier)

@Composable
fun <T> FilterChips(options: List<Chip<T>>, isOn: (T) -> Boolean, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    Sideways(
        modifier.selectableGroup(),
        arrangement = Arrangement.spacedBy(6.dp),
        padding = PaddingValues(horizontal = PageMargin),
    ) {
        for (chip in options) {
            val on = isOn(chip.id)
            val ink = if (on) MaterialTheme.colorScheme.background else colors.mutedText
            Box(
                modifier =
                    Modifier.bringIntoViewRequester(rememberInView(on))
                        .selectable(selected = on, interactionSource = null, indication = null) { onSelect(chip.id) }
                        .heightIn(min = 48.dp),
                contentAlignment = Alignment.Center,
            ) {
                Row(
                    modifier =
                        Modifier.clip(CircleShape)
                            .background(if (on) MaterialTheme.colorScheme.onBackground else colors.muted)
                            .heightIn(min = 32.dp)
                            .padding(horizontal = 12.dp, vertical = 5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(chip.label, style = MaterialTheme.typography.bodySmall, color = ink, maxLines = 1)
                    if (chip.count != null)
                        Text(
                            counted(chip.count),
                            style = MaterialTheme.typography.bodySmall,
                            color = if (on) ink.copy(alpha = 0.75f) else ink,
                            maxLines = 1,
                        )
                }
            }
        }
    }
}

@Composable
fun PageTools(modifier: Modifier = Modifier, right: @Composable RowScope.() -> Unit = {}, left: @Composable () -> Unit) {
    Row(modifier.fillMaxWidth().heightIn(min = 48.dp), verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.weight(1f)) { left() }
        right()
        Spacer(Modifier.width(4.dp))
    }
}

@Composable
fun Stepper(label: String, onStep: (Long) -> Unit, modifier: Modifier = Modifier, after: @Composable () -> Unit = {}) {
    FlowRow(
        modifier.padding(horizontal = 4.dp),
        verticalArrangement = Arrangement.Center,
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            BarIcon(Lucide.ChevronLeft, "Previous", tint = MaterialTheme.colorScheme.onBackground) { onStep(-1) }
            Text(
                label,
                style = MaterialTheme.typography.titleSmall,
                textAlign = TextAlign.Center,
                modifier = Modifier.widthIn(min = 84.dp),
            )
            BarIcon(Lucide.ChevronRight, "Next", tint = MaterialTheme.colorScheme.onBackground) { onStep(1) }
        }
        after()
    }
}

@Composable
fun <T> SortBy(options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit) {
    IconMenu(Lucide.ArrowDownWideNarrow, "Sort by") {
        for ((value, label) in options) Item(label, checked = value == selected) { onSelect(value) }
    }
}

@Composable
fun SectionTitle(
    title: String,
    modifier: Modifier = Modifier,
    note: String = "",
    color: Color = MaterialTheme.colorScheme.onBackground,
    action: (@Composable () -> Unit)? = null,
    onClick: (() -> Unit)? = null,
) {
    val colors = LocalArzaColors.current
    FlowRow(
        modifier = modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            modifier =
                Modifier.clip(RowShape)
                    .let { if (onClick == null) it else it.clickable(onClick = onClick) }
                    .heightIn(min = 48.dp)
                    .padding(end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            FlowRow(
                Modifier.weight(1f, fill = false),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                itemVerticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    title,
                    style = MaterialTheme.typography.titleLarge.copy(fontFeatureSettings = "lnum"),
                    color = color,
                    modifier = Modifier.semantics { heading() },
                )
                if (note.isNotEmpty())
                    Text(
                        note,
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        modifier = Modifier.padding(top = 4.dp),
                    )
            }
            if (onClick != null)
                Icon(Lucide.ChevronRight, null, tint = colors.mutedText, modifier = Modifier.padding(start = 4.dp, top = 3.dp).size(18.dp))
        }
        if (action != null) Box(Modifier.offset(x = if (textIsLarge()) (-12).dp else 12.dp)) { action() }
    }
}

@Composable
fun DayLabel(text: String, modifier: Modifier = Modifier, beside: String = "") {
    val colors = LocalArzaColors.current
    Row(modifier.padding(top = 14.dp, bottom = 2.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            text,
            style = MaterialTheme.typography.bodySmall,
            color = colors.mutedText,
            modifier = Modifier.semantics { heading() },
        )
        if (beside.isNotEmpty()) Text(beside, style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
    }
}

@Composable
fun Quiet(text: String, modifier: Modifier = Modifier) =
    Text(
        text,
        style = MaterialTheme.typography.bodyMedium,
        color = LocalArzaColors.current.mutedText,
        modifier = modifier.padding(vertical = 12.dp),
    )

@Composable
fun Teach(title: String, text: String, modifier: Modifier = Modifier, action: (@Composable () -> Unit)? = null) {
    Column(modifier.fillMaxWidth().padding(vertical = 24.dp)) {
        Text(title, style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            color = LocalArzaColors.current.mutedText,
            modifier = Modifier.padding(top = 4.dp),
        )
        if (action != null) Box(Modifier.padding(top = 14.dp)) { action() }
    }
}

@Composable
fun TeachButton(icon: ImageVector, label: String, onClick: () -> Unit) =
    MainButton(onClick) {
        ButtonIcon(icon)
        Text(label)
    }

@Composable
fun ThingBar(onBack: () -> Unit, modifier: Modifier = Modifier, actions: @Composable RowScope.() -> Unit) {
    Column(modifier) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            BackIcon(onBack)
            Spacer(Modifier.weight(1f))
            actions()
        }
        HorizontalDivider(color = LocalArzaColors.current.border)
    }
}

@Composable
fun BackIcon(onBack: () -> Unit, label: String = "Back") {
    IconButton(onClick = onBack) { Icon(Lucide.ArrowLeft, contentDescription = label, modifier = Modifier.size(22.dp)) }
}

@Composable
fun Missing(what: String, place: Place, onGo: (Place) -> Unit) {
    Column(
        Modifier.fillMaxWidth().padding(horizontal = 32.dp, vertical = 72.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text("This $what isn't here", style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center)
        Text(
            "It may have been deleted. What was deleted lately can be brought back from Recent activity.",
            style = MaterialTheme.typography.bodyMedium,
            color = LocalArzaColors.current.mutedText,
            textAlign = TextAlign.Center,
        )
        FlowRow(Modifier.padding(top = 10.dp), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
            OutlineButton({ onGo(Place.Activity) }) { Text("Recent activity") }
            MainButton({ onGo(place) }) { Text("Go to ${place.label}") }
        }
    }
}
