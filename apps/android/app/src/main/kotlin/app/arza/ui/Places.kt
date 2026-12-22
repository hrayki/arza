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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.automirrored.filled.MenuBook
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.Podcasts
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.SportsEsports
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import app.arza.data.TitleKind

enum class Place(val label: String, val icon: ImageVector, val screen: Screen) {
    Home("Home", Icons.Default.Home, Screen.Home),
    Calendar("Calendar", Icons.Default.CalendarMonth, Screen.Calendar),
    Notes("Notes", Icons.Default.Description, Screen.Notes()),
    Articles("Articles", Icons.AutoMirrored.Filled.Article, Screen.Articles),
    Media("Media", Icons.AutoMirrored.Filled.LibraryBooks, Screen.Media()),
    Music("Music", Icons.Default.MusicNote, Screen.Music()),
    Files("Files", Icons.Default.FolderOpen, Screen.Files()),
    Photos("Photos", Icons.Default.PhotoLibrary, Screen.Photos()),
    Movies("Movies", Icons.Default.Movie, Screen.Media(TitleKind.Movie)),
    Shows("Shows", Icons.Default.Tv, Screen.Media(TitleKind.Show)),
    Books("Books", Icons.AutoMirrored.Filled.MenuBook, Screen.Media(TitleKind.Book)),
    Games("Games", Icons.Default.SportsEsports, Screen.Media(TitleKind.Game)),
    Podcasts("Podcasts", Icons.Default.Podcasts, Screen.Media(TitleKind.Podcast)),
    Activity("Recent activity", Icons.Default.History, Screen.Activity),
    Settings("Settings", Icons.Default.Settings, Screen.Settings),
    Backup("Camera backup", Icons.Default.CloudUpload, Screen.Backup),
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
        Text("Go to", style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(start = 4.dp, bottom = 6.dp))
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
    val shape = RoundedCornerShape(12.dp)
    Row(
        modifier =
            modifier
                .clip(shape)
                .background(colors.surfaceCard)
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
            style = MaterialTheme.typography.bodyLarge.copy(fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal),
        )
    }
}

data class Asked(val entity: String? = null, val notification: String? = null, val place: Place? = null)
