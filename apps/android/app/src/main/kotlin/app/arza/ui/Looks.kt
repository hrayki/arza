package app.arza.ui

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.InsertDriveFile
import androidx.compose.material.icons.automirrored.filled.MenuBook
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.AudioFile
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Podcasts
import androidx.compose.material.icons.filled.SportsEsports
import androidx.compose.material.icons.filled.TaskAlt
import androidx.compose.material.icons.filled.Tv
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import app.arza.data.EntityType
import app.arza.data.FileKind
import app.arza.music.Track
import java.io.File

fun typeIcon(type: EntityType?): ImageVector =
    when (type) {
        EntityType.Note -> Icons.Default.Description
        EntityType.Folder -> Icons.Default.Folder
        EntityType.FileFolder -> Icons.Default.FolderOpen
        EntityType.Event -> Icons.Default.CalendarMonth
        EntityType.Task -> Icons.Default.TaskAlt
        EntityType.Movie -> Icons.Default.Movie
        EntityType.Show,
        EntityType.Episode -> Icons.Default.Tv
        EntityType.Book -> Icons.AutoMirrored.Filled.MenuBook
        EntityType.Game -> Icons.Default.SportsEsports
        EntityType.Podcast -> Icons.Default.Podcasts
        EntityType.Article -> Icons.AutoMirrored.Filled.Article
        EntityType.Series -> Icons.Default.Layers
        EntityType.Album -> Icons.Default.Album
        EntityType.Track -> Icons.Default.MusicNote
        EntityType.Artist -> Icons.Default.Person
        EntityType.Playlist -> Icons.AutoMirrored.Filled.QueueMusic
        EntityType.File,
        null -> Icons.AutoMirrored.Filled.InsertDriveFile
    }

@Composable
fun typeColor(type: EntityType?): Color {
    val colors = LocalArzaColors.current
    return when (type) {
        EntityType.Note,
        EntityType.Folder -> colors.tyrian
        EntityType.Event,
        EntityType.Task -> colors.azurite
        EntityType.File,
        EntityType.FileFolder -> colors.ochre
        EntityType.Article -> colors.slate
        EntityType.Album,
        EntityType.Track,
        EntityType.Artist,
        EntityType.Playlist -> colors.verdigris
        EntityType.Movie,
        EntityType.Show,
        EntityType.Episode,
        EntityType.Book,
        EntityType.Game,
        EntityType.Podcast,
        EntityType.Series -> colors.indigo
        null -> colors.mutedText
    }
}

fun fileIcon(kind: FileKind): ImageVector =
    when (kind) {
        FileKind.Image -> Icons.Default.Image
        FileKind.Video -> Icons.Default.Movie
        FileKind.Audio -> Icons.Default.AudioFile
        FileKind.Pdf,
        FileKind.Document,
        FileKind.Text -> Icons.Default.Description
        FileKind.Other -> Icons.AutoMirrored.Filled.InsertDriveFile
    }

@Composable
fun fileColor(kind: FileKind): Color {
    val colors = LocalArzaColors.current
    return when (kind) {
        FileKind.Image -> colors.madder
        FileKind.Pdf -> colors.ochre
        FileKind.Document -> colors.azurite
        FileKind.Video -> colors.tyrian
        FileKind.Audio -> colors.earth
        FileKind.Text,
        FileKind.Other -> colors.mutedText
    }
}

private val match = Regex("⟦([^⟧]*)⟧")

fun snippetText(snippet: String): AnnotatedString = buildAnnotatedString {
    val text = snippet.replace("**", "").replace('\n', ' ')
    var at = 0
    for (found in match.findAll(text)) {
        append(text.substring(at, found.range.first))
        withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(found.groupValues[1]) }
        at = found.range.last + 1
    }
    append(text.substring(at).replace("⟦", "").replace("⟧", ""))
}
