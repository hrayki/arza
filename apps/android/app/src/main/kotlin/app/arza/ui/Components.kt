package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import java.util.Locale
import kotlin.math.abs
import kotlinx.coroutines.delay

@Composable
fun OnOff(on: Boolean, onChange: ((Boolean) -> Unit)?) {
    val colors = LocalArzaColors.current
    Switch(
        checked = on,
        onCheckedChange = onChange,
        colors =
            SwitchDefaults.colors(
                uncheckedThumbColor = colors.mutedText,
                uncheckedTrackColor = colors.muted,
                uncheckedBorderColor = colors.mutedText,
            ),
    )
}

@Composable
fun ArzaCard(
    modifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
    padding: PaddingValues = PaddingValues(14.dp),
    containerColor: Color = LocalArzaColors.current.card,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalArzaColors.current
    val shape = CardShape
    Column(
        modifier =
            modifier
                .clip(shape)
                .background(containerColor)
                .border(1.dp, colors.border, shape)
                .let { if (onClick != null) it.clickable(onClick = onClick) else it }
                .padding(padding),
        content = content,
    )
}

@Composable
fun DetailTopBar(
    title: String,
    onBack: () -> Unit,
    subtitle: String = "",
    actions: @Composable () -> Unit = {},
) {
    val colors = LocalArzaColors.current
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 6.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        BackIcon(onBack)
        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
            Text(
                title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.titleLarge,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle.isNotBlank()) {
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = colors.mutedText, maxLines = 1)
            }
        }
        actions()
    }
}

@Composable
fun StatusPill(label: String, tint: Color, modifier: Modifier = Modifier) {
    Box(modifier = modifier.clip(CircleShape).background(tint.copy(alpha = 0.14f)).padding(horizontal = 9.dp, vertical = 3.dp)) {
        Text(label, style = MaterialTheme.typography.labelSmall, color = tint, maxLines = 1)
    }
}

@Composable
fun ArtworkBox(
    imageUrl: String?,
    title: String,
    modifier: Modifier = Modifier,
    cornerRadius: Dp = 3.dp,
    seed: String = title,
) {
    val colors = LocalArzaColors.current
    val pigments =
        listOf(colors.rubric, colors.azurite, colors.ochre, colors.earth, colors.indigo, colors.madder, colors.verdigris, colors.tyrian)
    val accent = pigments[abs(seed.hashCode()) % pigments.size]
    val shape = RoundedCornerShape(cornerRadius)
    Box(
        modifier =
            modifier.clip(shape).background(accent.copy(alpha = if (colors.isDark) 0.24f else 0.14f)).border(1.dp, colors.border, shape),
        contentAlignment = Alignment.Center,
    ) {
        val initials =
            title
                .trim()
                .split(Regex("""\s+"""))
                .filter { it.isNotBlank() }
                .take(2)
                .mapNotNull { it.firstOrNull()?.uppercaseChar() }
                .joinToString("")
                .ifBlank { "A" }
        Text(initials, style = MaterialTheme.typography.titleLarge, color = accent)
        if (!imageUrl.isNullOrBlank()) {
            AsyncImage(
                model = imageUrl,
                contentDescription = title,
                contentScale = ContentScale.Crop,
                modifier = Modifier.matchParentSize(),
            )
        }
    }
}

fun formatDuration(seconds: Double): String {
    val all = seconds.toLong().coerceAtLeast(0L)
    val (hours, minutes, rest) = Triple(all / 3600, all / 60 % 60, all % 60)
    fun two(n: Long) = n.toString().padStart(2, '0')
    return if (hours > 0) "$hours:${two(minutes)}:${two(rest)}" else "$minutes:${two(rest)}"
}

fun formatDurationMs(ms: Long): String = formatDuration(ms / 1000.0)

private const val K = 1024.0

fun formatBytes(bytes: Long): String =
    when {
        bytes < K -> "$bytes B"
        bytes < K * K -> String.format(Locale.US, "%.0f KB", bytes / K)
        bytes < K * K * K -> String.format(Locale.US, "%.1f MB", bytes / (K * K))
        else -> String.format(Locale.US, "%.2f GB", bytes / (K * K * K))
    }

@Composable
fun ErrorState(message: String, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    Column(
        modifier = modifier.fillMaxWidth().padding(horizontal = 28.dp, vertical = 40.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(message, style = MaterialTheme.typography.bodyMedium, color = colors.mutedText, textAlign = TextAlign.Center)
        OutlineButton(onClick = onRetry) { Text("Try again") }
    }
}

private const val NOTICEABLE = 300L

@Composable
fun LoadingState(modifier: Modifier = Modifier) {
    var late by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(NOTICEABLE)
        late = true
    }
    Box(modifier.fillMaxWidth().padding(vertical = 48.dp).size(24.dp), contentAlignment = Alignment.Center) {
        if (late) CircularProgressIndicator(color = LocalArzaColors.current.mutedText, strokeWidth = 2.dp, modifier = Modifier.size(24.dp))
    }
}

@Composable
fun InlineNotice(text: String, modifier: Modifier = Modifier, onRetry: (() -> Unit)? = null) {
    val colors = LocalArzaColors.current
    Row(
        modifier = modifier.fillMaxWidth().padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(text, style = MaterialTheme.typography.bodySmall, color = colors.rubric, modifier = Modifier.weight(1f))
        if (onRetry != null) QuietButton(onClick = onRetry) { Text("Try again") }
    }
}

@Composable
fun <T> Segments(options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    FlowRow(
        modifier.fillMaxWidth().clip(RowShape).background(colors.muted).padding(3.dp).selectableGroup(),
        horizontalArrangement = Arrangement.spacedBy(3.dp),
        maxItemsInEachRow = if (textIsLarge()) 2 else options.size,
    ) {
        for ((value, label) in options) {
            val on = value == selected
            Box(
                Modifier.weight(1f)
                    .clip(RoundedCornerShape(3.dp))
                    .background(if (on) MaterialTheme.colorScheme.background else Color.Transparent)
                    .selectable(selected = on, role = Role.RadioButton) { onSelect(value) }
                    .heightIn(min = 44.dp)
                    .padding(horizontal = 2.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    label,
                    style = MaterialTheme.typography.labelLarge,
                    color = if (on) MaterialTheme.colorScheme.onBackground else colors.mutedText,
                    textAlign = TextAlign.Center,
                )
            }
        }
    }
}
