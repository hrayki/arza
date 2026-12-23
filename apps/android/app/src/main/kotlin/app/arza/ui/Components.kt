package app.arza.ui

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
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
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Link
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.material3.rememberTimePickerState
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
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalLocale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import app.arza.ArzaApp
import app.arza.data.Entity
import app.arza.data.EntityLinks
import app.arza.data.TitleStatus
import app.arza.data.Unreadable
import coil3.compose.AsyncImage
import java.io.File
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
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
                uncheckedTrackColor = colors.surfaceRaised,
                uncheckedBorderColor = colors.mutedText,
            ),
    )
}

@Composable
fun ArzaCard(
    modifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
    padding: PaddingValues = PaddingValues(14.dp),
    containerColor: Color = LocalArzaColors.current.surfaceCard,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalArzaColors.current
    val shape = RoundedCornerShape(14.dp)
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
fun SectionLabel(
    text: String,
    modifier: Modifier = Modifier,
    trailing: (@Composable () -> Unit)? = null,
    accent: Color = LocalArzaColors.current.mutedText,
) {
    val locale = LocalLocale.current.platformLocale
    Row(
        modifier = modifier.fillMaxWidth().padding(top = 12.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text.uppercase(locale),
            style = MaterialTheme.typography.labelMedium.copy(letterSpacing = 1.1.sp, fontWeight = FontWeight.SemiBold),
            color = accent,
        )
        trailing?.invoke()
    }
}

@Composable
fun SegmentedPills(
    options: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalArzaColors.current
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surfaceRaised)
                .border(1.dp, colors.border, RoundedCornerShape(12.dp))
                .padding(3.dp),
        horizontalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        options.forEachIndexed { idx, label ->
            val active = idx == selectedIndex
            Box(
                modifier =
                    Modifier.weight(1f)
                        .clip(RoundedCornerShape(9.dp))
                        .background(if (active) colors.surfaceCard else Color.Transparent)
                        .let { if (active) it.border(1.dp, colors.border, RoundedCornerShape(9.dp)) else it }
                        .clickable { onSelect(idx) }
                        .padding(vertical = 8.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    label,
                    style = MaterialTheme.typography.labelLarge,
                    color = if (active) MaterialTheme.colorScheme.onBackground else colors.mutedText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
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
        IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
            Text(
                title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.titleLarge.copy(fontSize = 21.sp, lineHeight = 25.sp),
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
fun EmptyPlaceholder(
    icon: ImageVector,
    title: String,
    subtitle: String,
    modifier: Modifier = Modifier,
    action: (@Composable () -> Unit)? = null,
) {
    val colors = LocalArzaColors.current
    Column(
        modifier = modifier.fillMaxWidth().padding(horizontal = 28.dp, vertical = 48.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Box(
            modifier = Modifier.size(52.dp).clip(CircleShape).background(colors.surfaceRaised).border(1.dp, colors.border, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, null, tint = colors.mutedText, modifier = Modifier.size(24.dp))
        }
        Spacer(Modifier.height(4.dp))
        Text(title, style = MaterialTheme.typography.titleLarge.copy(fontSize = 22.sp))
        Text(subtitle, style = MaterialTheme.typography.bodyMedium, color = colors.mutedText)
        action?.let {
            Spacer(Modifier.height(8.dp))
            it()
        }
    }
}

@Composable
fun StatusPill(label: String, tint: Color, modifier: Modifier = Modifier) {
    Box(
        modifier =
            modifier.clip(RoundedCornerShape(999.dp)).background(tint.copy(alpha = 0.14f)).padding(horizontal = 9.dp, vertical = 3.dp)
    ) {
        Text(label, style = MaterialTheme.typography.labelSmall, color = tint, maxLines = 1)
    }
}

@Composable
fun ArtworkBox(
    imageUrl: String?,
    title: String,
    modifier: Modifier = Modifier,
    cornerRadius: Dp = 10.dp,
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

@Composable
fun EntityLinksCard(
    links: EntityLinks?,
    onOpenEntity: (Entity) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (links == null || (links.relations.isEmpty() && links.backlinks.isEmpty())) return
    val colors = LocalArzaColors.current
    Column(modifier = modifier.fillMaxWidth()) {
        if (links.relations.isNotEmpty()) {
            SectionLabel("Linked items")
            ArzaCard(padding = PaddingValues(vertical = 4.dp)) {
                links.relations.forEachIndexed { idx, rel ->
                    Row(
                        modifier =
                            Modifier.fillMaxWidth().clickable { onOpenEntity(rel.item) }.padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(Icons.Default.Link, null, tint = colors.azurite, modifier = Modifier.size(16.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                rel.item.title.ifBlank { "Untitled" },
                                style = MaterialTheme.typography.bodyMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                listOfNotNull(typeWords(rel.item), rel.label).joinToString(" · "),
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.mutedText,
                            )
                        }
                        Icon(Icons.AutoMirrored.Filled.ArrowForward, null, tint = colors.subtleText, modifier = Modifier.size(16.dp))
                    }
                    if (idx < links.relations.lastIndex) {
                        Box(Modifier.fillMaxWidth().padding(horizontal = 14.dp).height(1.dp).background(colors.border))
                    }
                }
            }
        }
        if (links.backlinks.isNotEmpty()) {
            SectionLabel("Mentioned in")
            ArzaCard(padding = PaddingValues(vertical = 4.dp)) {
                links.backlinks.forEachIndexed { idx, item ->
                    Row(
                        modifier = Modifier.fillMaxWidth().clickable { onOpenEntity(item) }.padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                item.title.ifBlank { "Untitled" },
                                style = MaterialTheme.typography.bodyMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(typeWords(item), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
                        }
                        Icon(Icons.AutoMirrored.Filled.ArrowForward, null, tint = colors.subtleText, modifier = Modifier.size(16.dp))
                    }
                    if (idx < links.backlinks.lastIndex) {
                        Box(Modifier.fillMaxWidth().padding(horizontal = 14.dp).height(1.dp).background(colors.border))
                    }
                }
            }
        }
    }
}

private fun typeWords(item: Entity): String = item.type?.value.orEmpty().replace('_', ' ')

fun formatDuration(seconds: Double): String {
    val total = seconds.toLong().coerceAtLeast(0L)
    val mins = total / 60
    val secs = total % 60
    return "$mins:${secs.toString().padStart(2, '0')}"
}

fun formatDurationMs(ms: Long): String = formatDuration(ms / 1000.0)

fun formatBytes(bytes: Long): String =
    when {
        bytes < 1024L -> "$bytes B"
        bytes < 1024L * 1024L -> "${bytes / 1024L} KB"
        bytes < 1024L * 1024L * 1024L -> String.format(Locale.US, "%.1f MB", bytes / (1024.0 * 1024.0))
        else -> String.format(Locale.US, "%.2f GB", bytes / (1024.0 * 1024.0 * 1024.0))
    }

fun localDay(iso: String, zone: ZoneId = ZoneId.systemDefault()): String = runCatching {
    OffsetDateTime.parse(iso).atZoneSameInstant(zone).toLocalDate().toString()
}
    .getOrDefault(iso.take(10))

fun formatShortDate(iso: String): String {
    if (iso.isBlank()) return ""
    runCatching {
        val d = LocalDate.parse(iso.take(10))
        val today = LocalDate.now()
        return when (d) {
            today -> "Today"
            today.plusDays(1) -> "Tomorrow"
            today.minusDays(1) -> "Yesterday"
            else ->
                if (d.year == today.year) d.format(DateTimeFormatter.ofPattern("d MMM"))
                else d.format(DateTimeFormatter.ofPattern("d MMM yyyy"))
        }
    }
    return iso.take(10)
}

fun fileType(name: String, mime: String): String {
    val ending = name.substringAfterLast('.', "")
    return ending.takeIf { it.length in 1..5 && it.all(Char::isLetterOrDigit) }?.uppercase()
        ?: mime.substringBefore('/').replaceFirstChar(Char::uppercase)
}

fun formatRelativeTime(iso: String): String {
    val instant =
        runCatching { OffsetDateTime.parse(iso).toInstant() }.getOrElse { runCatching { Instant.parse(iso) }.getOrNull() } ?: return ""
    val mins = ((Instant.now().toEpochMilli() - instant.toEpochMilli()) / 60_000L).coerceAtLeast(0L)
    fun ago(n: Long, unit: String) = "$n $unit${if (n == 1L) "" else "s"} ago"
    return when {
        mins < 1 -> "less than a minute ago"
        mins < 60 -> ago(mins, "minute")
        mins < 60 * 24 -> ago(mins / 60, "hour")
        mins < 60 * 24 * 7 -> ago(mins / (60 * 24), "day")
        else -> {
            val day = instant.atZone(ZoneId.systemDefault()).toLocalDate()
            day.format(DateTimeFormatter.ofPattern(if (day.year == LocalDate.now().year) "d MMM" else "d MMM yyyy"))
        }
    }
}

@Composable
fun mediaStatusColor(status: TitleStatus?): Color {
    val c = LocalArzaColors.current
    return when (status) {
        TitleStatus.Want -> c.azurite
        TitleStatus.InProgress -> c.ochre
        TitleStatus.Done -> c.earth
        TitleStatus.Dropped -> c.subtleText
        null -> c.border
    }
}

suspend fun downloadAndShareFile(
    context: Context,
    app: ArzaApp,
    fileId: String,
    fileName: String,
    mime: String,
    version: String? = null,
    viewOnly: Boolean = false,
) {
    val safeName = fileName.replace(Regex("""[^A-Za-z0-9._ -]"""), "_").ifBlank { "file" }
    val dir = File(context.cacheDir, "shared").apply { mkdirs() }
    val out = File(dir, safeName)
    app.api.downloadTo(app.api.contentUrl(fileId, version), out)
    val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", out)
    val safeMime = mime.ifBlank { "*/*" }
    val intent =
        if (viewOnly) {
            Intent(Intent.ACTION_VIEW).setDataAndType(uri, safeMime).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        } else {
            Intent.createChooser(
                Intent(Intent.ACTION_SEND)
                    .setType(safeMime)
                    .putExtra(Intent.EXTRA_STREAM, uri)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION),
                fileName,
            )
        }
    try {
        context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    } catch (e: ActivityNotFoundException) {
        throw Unreadable("No app on this phone opens this kind of file", e)
    }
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
        OutlinedButton(onClick = onRetry) { Text("Try again") }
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
        if (onRetry != null) TextButton(onClick = onRetry) { Text("Try again") }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DateField(
    label: String,
    value: String?,
    onChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    placeholder: String = "",
    onClear: (() -> Unit)? = null,
) {
    var open by remember { mutableStateOf(false) }
    PickerField(
        label = label,
        text = value?.let(::formatLongDate) ?: placeholder,
        empty = value == null,
        onOpen = { open = true },
        onClear = onClear.takeIf { value != null },
        modifier = modifier,
    )
    if (open) {
        val initial = runCatching { LocalDate.parse(value) }.getOrNull() ?: LocalDate.now()
        val state = rememberDatePickerState(initialSelectedDateMillis = initial.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli())
        DatePickerDialog(
            onDismissRequest = { open = false },
            confirmButton = {
                TextButton(
                    onClick = {
                        state.selectedDateMillis?.let { onChange(Instant.ofEpochMilli(it).atZone(ZoneOffset.UTC).toLocalDate().toString()) }
                        open = false
                    }
                ) {
                    Text("Done")
                }
            },
            dismissButton = { TextButton(onClick = { open = false }) { Text("Cancel") } },
        ) {
            DatePicker(state = state)
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TimeField(
    label: String,
    value: String?,
    onChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    placeholder: String = "",
    onClear: (() -> Unit)? = null,
) {
    var open by remember { mutableStateOf(false) }
    PickerField(
        label = label,
        text = value ?: placeholder,
        empty = value == null,
        onOpen = { open = true },
        onClear = onClear.takeIf { value != null },
        modifier = modifier,
    )
    if (open) {
        val parts = value.orEmpty().split(":")
        val state =
            rememberTimePickerState(
                initialHour = parts.getOrNull(0)?.toIntOrNull()?.coerceIn(0, 23) ?: 9,
                initialMinute = parts.getOrNull(1)?.toIntOrNull()?.coerceIn(0, 59) ?: 0,
                is24Hour = true,
            )
        AlertDialog(
            onDismissRequest = { open = false },
            confirmButton = {
                TextButton(
                    onClick = {
                        onChange("%02d:%02d".format(Locale.ROOT, state.hour, state.minute))
                        open = false
                    }
                ) {
                    Text("Done")
                }
            },
            dismissButton = { TextButton(onClick = { open = false }) { Text("Cancel") } },
            text = { TimePicker(state = state) },
        )
    }
}

@Composable
private fun PickerField(label: String, text: String, empty: Boolean, onOpen: () -> Unit, onClear: (() -> Unit)?, modifier: Modifier) {
    val colors = LocalArzaColors.current
    val shape = RoundedCornerShape(6.dp)
    Row(
        modifier =
            modifier
                .heightIn(min = 48.dp)
                .clip(shape)
                .border(1.dp, colors.border, shape)
                .clickable(onClickLabel = label, onClick = onOpen)
                .padding(start = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f).padding(vertical = 6.dp)) {
            Text(label, style = MaterialTheme.typography.labelSmall, color = colors.mutedText)
            Text(
                text,
                style = MaterialTheme.typography.bodyMedium,
                color = if (empty) colors.subtleText else MaterialTheme.colorScheme.onBackground,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (onClear != null) {
            IconButton(onClick = onClear) { Icon(Icons.Default.Close, contentDescription = "Clear $label", tint = colors.mutedText) }
        } else {
            Spacer(Modifier.width(12.dp))
        }
    }
}

fun formatLongDate(iso: String): String = runCatching {
    val d = LocalDate.parse(iso.take(10))
    d.format(DateTimeFormatter.ofPattern(if (d.year == LocalDate.now().year) "EEE d MMM" else "EEE d MMM yyyy", Locale.ENGLISH))
}
    .getOrDefault(iso)

@Composable
fun <T> ChoiceRow(options: List<Pair<T, String>>, selected: T?, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    val colors = LocalArzaColors.current
    val shape = RoundedCornerShape(6.dp)
    FlowRow(
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        options.forEach { (value, label) ->
            val on = value == selected
            Box(
                modifier =
                    Modifier.heightIn(min = 36.dp)
                        .clip(shape)
                        .border(1.dp, if (on) MaterialTheme.colorScheme.onBackground else colors.border, shape)
                        .background(if (on) colors.surfaceRaised else Color.Transparent)
                        .clickable { onSelect(value) }
                        .padding(horizontal = 12.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    label,
                    style = MaterialTheme.typography.labelLarge,
                    color = if (on) MaterialTheme.colorScheme.onBackground else colors.mutedText,
                )
            }
        }
    }
}

@Composable
fun <T> PickField(label: String, options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit, modifier: Modifier = Modifier) {
    var open by remember { mutableStateOf(false) }
    Box(modifier) {
        PickerField(
            label = label,
            text = options.firstOrNull { it.first == selected }?.second.orEmpty(),
            empty = false,
            onOpen = { open = true },
            onClear = null,
            modifier = Modifier.fillMaxWidth(),
        )
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            for ((value, words) in options) {
                DropdownMenuItem(
                    text = { Text(words) },
                    trailingIcon = { if (value == selected) Icon(Icons.Default.Check, null, modifier = Modifier.size(16.dp)) },
                    onClick = {
                        open = false
                        onSelect(value)
                    },
                )
            }
        }
    }
}
