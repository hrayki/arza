package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import app.arza.data.TitleKind

enum class Place(val label: String, val icon: ImageVector, val screen: Screen) {
    Home("Home", Lucide.House, Screen.Home),
    Calendar("Calendar", Lucide.CalendarDays, Screen.Calendar()),
    Notes("Notes", Lucide.NotebookPen, Screen.Notes()),
    Articles("Articles", Lucide.Newspaper, Screen.Articles()),
    Media("Media", Lucide.Library, Screen.Media()),
    Music("Music", Lucide.Music, Screen.Music()),
    Files("Files", Lucide.FolderOpen, Screen.Files()),
    Photos("Photos", Lucide.Image, Screen.Photos()),
    Movies("Movies", Lucide.Clapperboard, Screen.Media(TitleKind.Movie)),
    Shows("Shows", Lucide.Tv, Screen.Media(TitleKind.Show)),
    Books("Books", Lucide.BookOpen, Screen.Media(TitleKind.Book)),
    Games("Games", Lucide.Gamepad2, Screen.Media(TitleKind.Game)),
    Podcasts("Podcasts", Lucide.Mic, Screen.Media(TitleKind.Podcast)),
    Activity("Recent activity", Lucide.History, Screen.Activity),
    Settings("Settings", Lucide.Settings, Screen.Settings),
    Backup("Camera backup", Lucide.CloudUpload, Screen.Backup),
}

val barPlaces = listOf(Place.Home, Place.Notes, Place.Photos, Place.Media, Place.Music)

private val sheetPlaces =
    listOf(
        Place.Home,
        Place.Calendar,
        Place.Notes,
        Place.Articles,
        Place.Media,
        Place.Music,
        Place.Files,
        Place.Photos,
        Place.Activity,
        Place.Settings,
    )

@Composable
private fun colorOf(place: Place): Color {
    val colors = LocalArzaColors.current
    return when (place) {
        Place.Home -> colors.rubric
        Place.Calendar -> colors.azurite
        Place.Notes -> colors.tyrian
        Place.Articles -> colors.slate
        Place.Music -> colors.verdigris
        Place.Files -> colors.ochre
        Place.Photos,
        Place.Backup -> colors.sap
        Place.Activity,
        Place.Settings -> colors.mutedText
        else -> colors.indigo
    }
}

@Composable
fun PlacesSheet(here: Place?, onGo: (Place) -> Unit) {
    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp).padding(bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            "Go to",
            style = MaterialTheme.typography.titleLarge,
            modifier = Modifier.padding(start = 4.dp, bottom = 6.dp).semantics { heading() },
        )
        sheetPlaces.chunked(2).forEach { pair ->
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.height(IntrinsicSize.Min)) {
                pair.forEach { PlaceTile(it, on = it == here, Modifier.weight(1f).fillMaxHeight()) { onGo(it) } }
            }
        }
    }
}

@Composable
private fun PlaceTile(place: Place, on: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    val shape = CardShape
    Row(
        modifier =
            modifier
                .clip(shape)
                .background(colors.card)
                .border(1.dp, if (on) MaterialTheme.colorScheme.onBackground else colors.border, shape)
                .selectable(selected = on, onClick = onClick)
                .heightIn(min = 52.dp)
                .padding(horizontal = 14.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(place.icon, null, tint = colorOf(place), modifier = Modifier.size(20.dp))
        Text(
            place.label,
            style = MaterialTheme.typography.bodyLarge.copy(fontWeight = if (on) FontWeight.Medium else FontWeight.Normal),
        )
    }
}

data class Asked(val entity: String? = null, val notification: String? = null, val place: Place? = null)
