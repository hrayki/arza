package app.arza.ui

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
        EntityType.Note -> Lucide.FileText
        EntityType.Folder -> Lucide.Folder
        EntityType.FileFolder -> Lucide.FolderOpen
        EntityType.Event -> Lucide.CalendarDays
        EntityType.Task -> Lucide.CircleCheck
        EntityType.Movie -> Lucide.Clapperboard
        EntityType.Show -> Lucide.Tv
        EntityType.Episode -> Lucide.ListVideo
        EntityType.Book -> Lucide.BookOpen
        EntityType.Game -> Lucide.Gamepad2
        EntityType.Podcast -> Lucide.Mic
        EntityType.Article -> Lucide.Newspaper
        EntityType.Series -> Lucide.Layers
        EntityType.Album -> Lucide.Disc3
        EntityType.Track -> Lucide.Music
        EntityType.Artist -> Lucide.MicVocal
        EntityType.Playlist -> Lucide.ListMusic
        EntityType.File,
        null -> Lucide.File
    }

@Composable fun typeColor(type: EntityType?): Color = typeColors()(type)

@Composable
fun typeColors(): (EntityType?) -> Color {
    val colors = LocalArzaColors.current
    return { type -> colorOf(type, colors) }
}

private fun colorOf(type: EntityType?, colors: ArzaColors): Color =
    when (type) {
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

fun fileIcon(kind: FileKind): ImageVector =
    when (kind) {
        FileKind.Image -> Lucide.Image
        FileKind.Video -> Lucide.FileVideo
        FileKind.Audio -> Lucide.FileAudio
        FileKind.Pdf,
        FileKind.Document,
        FileKind.Text -> Lucide.FileText
        FileKind.Other -> Lucide.File
    }

@Composable
fun fileColor(kind: FileKind): Color {
    val colors = LocalArzaColors.current
    return when (kind) {
        FileKind.Image -> colors.madder
        FileKind.Pdf -> colors.umber
        FileKind.Document -> colors.cobalt
        FileKind.Video -> colors.tyrian
        FileKind.Audio -> colors.malachite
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
