package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.Entity
import app.arza.data.EntityLinks
import kotlinx.coroutines.launch

fun LazyListScope.linked(links: EntityLinks?, id: String, onOpen: (Entity) -> Unit, onLink: () -> Unit) {
    if (links == null) return
    if (links.relations.isNotEmpty()) item(key = "linked") { SectionTitle("Linked", Modifier.padding(top = 14.dp)) }
    itemsIndexed(links.relations, key = { at, it -> "linked $at ${it.item.id}" }) { _, linked ->
        val app = LocalContext.current.arza
        LinkedRow(linked.item, linked.label ?: typeName(linked.item.type), onUnlink = { app.scope.launch { unlink(app, id, linked) } }) {
            onOpen(linked.item)
        }
    }
    item(key = "link") {
        Box(Modifier.fillMaxWidth().padding(top = 6.dp)) {
            QuietButton(onLink, Modifier.offset(x = (-12).dp), color = LocalArzaColors.current.mutedText) {
                ButtonIcon(Lucide.Link2)
                Text("Link something")
            }
        }
    }
    if (links.backlinks.isNotEmpty()) item(key = "mentioned") { SectionTitle("Mentioned in") }
    items(links.backlinks, key = { "mentioned ${it.id}" }) { item -> LinkedRow(item, typeName(item.type)) { onOpen(item) } }
}

@Composable
fun LinkedRow(item: Entity, about: String, modifier: Modifier = Modifier, onUnlink: (() -> Unit)? = null, onOpen: () -> Unit) {
    Row(modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Row(
            Modifier.weight(1f).clip(RowShape).clickable(onClick = onOpen).heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Icon(typeIcon(item.type), null, tint = typeColor(item.type), modifier = Modifier.size(18.dp))
            Text(
                item.title.ifBlank { "Untitled" },
                style = MaterialTheme.typography.bodyMedium,
                maxLines = nameLines(),
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
            Text(about, style = MaterialTheme.typography.bodySmall, color = LocalArzaColors.current.mutedText)
        }
        if (onUnlink != null) BarIcon(Lucide.Unlink, "Unlink ${item.title}", onClick = onUnlink)
    }
}
