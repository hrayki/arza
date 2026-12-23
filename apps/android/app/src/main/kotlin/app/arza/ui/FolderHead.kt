package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.data.Entity

@Composable
fun <F : Entity> FolderHead(
    here: F?,
    above: List<F>,
    gone: Boolean,
    onUp: () -> Unit,
    onOpen: (F) -> Unit,
    menu: @Composable MenuScope.() -> Unit,
) {
    val colors = LocalArzaColors.current
    Column(Modifier.padding(bottom = 14.dp)) {
        if (above.isNotEmpty())
            FlowRow(Modifier.padding(start = 36.dp), itemVerticalAlignment = Alignment.Bottom) {
                above.forEachIndexed { at, folder ->
                    if (at > 0)
                        Icon(
                            Lucide.ChevronRight,
                            null,
                            tint = colors.mutedText,
                            modifier = Modifier.padding(end = 6.dp, bottom = 3.dp).size(14.dp),
                        )
                    Text(
                        folder.title.ifBlank { "Untitled" },
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        modifier =
                            Modifier.clip(RowShape)
                                .clickable { onOpen(folder) }
                                .heightIn(min = 48.dp)
                                .wrapContentHeight(Alignment.Bottom)
                                .padding(end = 6.dp),
                    )
                }
            }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.bleedStart()) { BackIcon(onUp, "Up") }
            Text(
                if (gone) "This folder is gone" else here?.title?.ifBlank { "Untitled" }.orEmpty(),
                style = MaterialTheme.typography.headlineSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f).semantics { heading() },
            )
            if (here?.locked == true) SmallMark(Lucide.Lock, "Hidden from AI")
            if (here != null) MoreMenu("More for ${here.title}", items = menu)
        }
        HorizontalDivider(color = colors.border)
    }
}

private fun Modifier.bleedStart() = width(36.dp)

@Composable
fun SmallMark(icon: ImageVector, says: String) =
    Icon(icon, contentDescription = says, tint = LocalArzaColors.current.mutedText, modifier = Modifier.size(14.dp))

@Composable
fun FolderCell(
    folder: Entity,
    modifier: Modifier = Modifier,
    count: Int? = null,
    menu: @Composable MenuScope.() -> Unit,
    onOpen: () -> Unit,
) {
    val colors = LocalArzaColors.current
    Held(
        onOpen,
        folder.title,
        modifier.clip(CardShape).background(colors.card).border(1.dp, colors.border, CardShape),
        menu = menu,
    ) {
        Row(
            Modifier.heightIn(min = 52.dp).padding(start = 12.dp, end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Icon(Lucide.Folder, null, tint = typeColor(folder.type), modifier = Modifier.size(19.dp))
            Text(
                folder.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.labelLarge,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if (folder.locked) SmallMark(Lucide.Lock, "Hidden from AI")
            if (count != null) Text(counted(count), style = MaterialTheme.typography.labelMedium, color = colors.mutedText)
        }
    }
}
