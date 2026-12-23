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
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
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
import androidx.core.content.FileProvider
import app.arza.ArzaApp
import app.arza.data.Entity
import app.arza.data.EntityLinks
import app.arza.data.TitleStatus
import app.arza.data.Unreadable
import coil3.compose.AsyncImage
import java.io.File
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

@Composable
fun EntityLinksCard(links: EntityLinks?, onOpenEntity: (Entity) -> Unit, modifier: Modifier = Modifier) {
    if (links == null || (links.relations.isEmpty() && links.backlinks.isEmpty())) return
    Column(modifier) {
        if (links.relations.isNotEmpty()) SectionTitle("Linked")
        links.relations.forEach { LinkedRow(it.item, it.label ?: typeName(it.item.type)) { onOpenEntity(it.item) } }
        if (links.backlinks.isNotEmpty()) SectionTitle("Mentioned in")
        links.backlinks.forEach { LinkedRow(it, typeName(it.type)) { onOpenEntity(it) } }
    }
}

@Composable
fun LinkedRow(item: Entity, about: String, modifier: Modifier = Modifier, onOpen: () -> Unit) {
    Row(
        modifier.fillMaxWidth().clip(RowShape).clickable(onClick = onOpen).heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(typeIcon(item.type), null, tint = typeColor(item.type), modifier = Modifier.size(18.dp))
        Text(
            item.title.ifBlank { "Untitled" },
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Text(about, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
    }
}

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

fun fileType(name: String, mime: String): String {
    val ending = name.substringAfterLast('.', "")
    return ending.takeIf { it.length in 1..5 && it.all(Char::isLetterOrDigit) }?.uppercase()
        ?: mime.substringBefore('/').replaceFirstChar(Char::uppercase)
}

@Composable
fun mediaStatusColor(status: TitleStatus?): Color {
    val c = LocalArzaColors.current
    return when (status) {
        TitleStatus.Want -> c.azurite
        TitleStatus.InProgress -> c.ochre
        TitleStatus.Done -> c.earth
        TitleStatus.Dropped -> c.faint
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
