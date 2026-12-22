package app.arza.ui

import android.provider.Settings
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.automirrored.filled.MenuBook
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.Podcasts
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.SportsEsports
import androidx.compose.material.icons.filled.Tv
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.vector.ImageVector

enum class Place(val label: String, val icon: ImageVector) {
    Calendar("Calendar", Icons.Default.CalendarMonth),
    Notes("Notes", Icons.Default.Description),
    Articles("Articles", Icons.AutoMirrored.Filled.Article),
    Media("Media", Icons.AutoMirrored.Filled.LibraryBooks),
    Music("Music", Icons.Default.MusicNote),
    Files("Files", Icons.Default.FolderOpen),
    Photos("Photos", Icons.Default.PhotoLibrary),
    Movies("Movies", Icons.Default.Movie),
    Shows("Shows", Icons.Default.Tv),
    Books("Books", Icons.AutoMirrored.Filled.MenuBook),
    Games("Games", Icons.Default.SportsEsports),
    Podcasts("Podcasts", Icons.Default.Podcasts),
    Settings("Settings", Icons.Default.Settings),
    Activity("Recent activity", Icons.Default.History),
    Backup("Camera backup", Icons.Default.CloudUpload),
}

data class Asked(val entity: String? = null, val notification: String? = null, val place: Place? = null)
