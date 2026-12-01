package app.arza.ui

import android.content.Context
import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.Link
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalLocale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import app.arza.ArzaApp
import app.arza.data.Api
import app.arza.data.EntityLinks
import app.arza.data.EntitySummary
import coil3.compose.AsyncImage
import java.io.File
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.abs
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull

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
    onOpenEntity: (EntitySummary) -> Unit,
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
                                listOf(rel.item.type.replace('_', ' '), rel.label).filter { it.isNotBlank() }.joinToString(" · "),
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
                            Text(item.type.replace('_', ' '), style = MaterialTheme.typography.bodySmall, color = colors.mutedText)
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

fun JsonObject.str(key: String): String = (this[key] as? JsonPrimitive)?.contentOrNull.orEmpty()

fun JsonObject.bool(key: String): Boolean = (this[key] as? JsonPrimitive)?.booleanOrNull ?: false

fun JsonObject.intVal(key: String): Int = (this[key] as? JsonPrimitive)?.intOrNull ?: 0

fun JsonObject.longVal(key: String): Long = (this[key] as? JsonPrimitive)?.longOrNull ?: 0L

fun JsonObject.doubleVal(key: String): Double = (this[key] as? JsonPrimitive)?.doubleOrNull ?: 0.0

fun JsonObject.strList(key: String): List<String> =
    (this[key] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.contentOrNull }?.filter { it.isNotBlank() }.orEmpty()

fun posterUrlFor(metadata: JsonObject, api: Api, large: Boolean = false): String? {
    val size = if (large) "l" else "s"
    val alt = if (large) "s" else "l"
    fun pickCached(src: String?, cache: JsonObject?): String? {
        if (src.isNullOrBlank()) return null
        if (cache != null && cache.str("src") == src) {
            val hit = cache.str(size).ifBlank { cache.str(alt) }
            if (hit.isNotBlank()) return api.mediaUrl(hit)
        }
        return api.mediaUrl(src)
    }
    val ed = metadata["edition"] as? JsonObject
    if (ed != null && ed.str("cover").isNotBlank()) {
        return pickCached(ed.str("cover"), ed["cover_cache"] as? JsonObject)
    }
    val poster = metadata["poster"]
    if (poster is JsonObject) {
        val k = poster.str(size).ifBlank { poster.str(alt) }
        if (k.isNotBlank()) return api.mediaUrl("/media/$k")
    }
    if (poster is JsonPrimitive) {
        pickCached(poster.contentOrNull, metadata["poster_cache"] as? JsonObject)?.let {
            return it
        }
    }
    val fallback = metadata.str("poster_url").ifBlank { metadata.str("image") }
    return fallback.takeIf { it.isNotBlank() }?.let { api.mediaUrl(it) }
}

fun bookPagesFor(metadata: JsonObject): Int {
    val ed = metadata["edition"] as? JsonObject
    val edPages = ed?.intVal("pages") ?: 0
    return if (edPages > 0) edPages else metadata.intVal("pages")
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

fun formatRelativeTime(iso: String): String {
    val instant =
        runCatching { OffsetDateTime.parse(iso).toInstant() }.getOrElse { runCatching { Instant.parse(iso) }.getOrNull() } ?: return ""
    val mins = ((Instant.now().toEpochMilli() - instant.toEpochMilli()) / 60_000L).coerceAtLeast(0L)
    return when {
        mins < 1 -> "Just now"
        mins < 60 -> "${mins}m ago"
        mins < 60 * 24 -> "${mins / 60}h ago"
        mins < 60 * 24 * 7 -> "${mins / (60 * 24)}d ago"
        else -> instant.atZone(ZoneId.systemDefault()).toLocalDate().format(DateTimeFormatter.ofPattern("d MMM"))
    }
}

fun mediaStatusLabel(status: String, kind: String): String =
    when (status) {
        "want" ->
            when (kind) {
                "book",
                "article" -> "Want to read"
                "game" -> "Want to play"
                "podcast" -> "Want to listen"
                else -> "Want to watch"
            }
        "in_progress" ->
            when (kind) {
                "book",
                "article" -> "Reading"
                "game" -> "Playing"
                "podcast" -> "Listening"
                else -> "Watching"
            }
        "done" ->
            when (kind) {
                "book",
                "article" -> "Read"
                "game" -> "Played"
                "podcast" -> "Listened"
                else -> "Watched"
            }
        "dropped" -> "Dropped"
        else -> "No status"
    }

@Composable
fun mediaStatusColor(status: String): Color {
    val c = LocalArzaColors.current
    return when (status) {
        "in_progress" -> c.ochre
        "done" -> c.earth
        "dropped" -> c.mutedText
        else -> c.azurite
    }
}

suspend fun downloadAndShareFile(
    context: Context,
    app: ArzaApp,
    fileId: String,
    fileName: String,
    mime: String,
    version: String = "",
    viewOnly: Boolean = false,
) {
    val safeName = fileName.replace(Regex("""[^A-Za-z0-9._ -]"""), "_").ifBlank { "file" }
    val dir = File(context.cacheDir, "shared").apply { mkdirs() }
    val out = File(dir, safeName)
    app.api.downloadTo(app.api.fileUrl(fileId, "content", version), out)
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
    context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
}
