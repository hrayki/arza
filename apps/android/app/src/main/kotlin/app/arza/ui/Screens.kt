package app.arza.ui

import app.arza.data.TitleKind
import kotlinx.serialization.Serializable

@Serializable
sealed interface Screen {
    @Serializable data object Home : Screen

    @Serializable data class Calendar(val view: CalendarView? = null, val day: String? = null, val opened: Boolean = false) : Screen

    @Serializable data class Notes(val folder: String? = null, val folders: Boolean = false) : Screen

    @Serializable data class Articles(val shown: ArticlesShown = ArticlesShown.ToRead) : Screen

    @Serializable data class Media(val kind: TitleKind? = null) : Screen

    @Serializable data class Music(val shown: MusicShown = MusicShown.Songs) : Screen

    @Serializable data class File(val id: String) : Screen

    @Serializable data class Files(val folder: String? = null) : Screen

    @Serializable
    data class Photos(val album: String? = null, val albums: Boolean = false, val favourites: Boolean = false, val loose: Boolean = false) :
        Screen

    @Serializable data class Search(val forTask: Boolean = false) : Screen

    @Serializable data class Activity(val shown: ActivityShown = ActivityShown.Everything) : Screen

    @Serializable data class Settings(val at: SettingRow? = null, val asked: Long = 0) : Screen

    @Serializable data class Note(val id: String, val isNew: Boolean = false) : Screen

    @Serializable data class Title(val id: String) : Screen

    @Serializable data class Series(val id: String) : Screen

    @Serializable data class MusicItem(val id: String, val song: String? = null) : Screen

    @Serializable data class Read(val id: String, val quote: Int? = null) : Screen
}

val Screen.page: Place?
    get() =
        when (this) {
            Screen.Home -> Place.Home
            is Screen.Calendar -> Place.Calendar
            is Screen.Notes -> Place.Notes
            is Screen.Articles -> Place.Articles
            is Screen.Media -> Place.Media
            is Screen.Music -> Place.Music
            is Screen.Files -> Place.Files
            is Screen.Photos -> Place.Photos
            is Screen.Activity -> Place.Activity
            is Screen.Settings -> Place.Settings
            else -> null
        }

val Screen.written: String?
    get() =
        when (this) {
            is Screen.Note -> id
            is Screen.Read -> id
            else -> null
        }

enum class CalendarView(val label: String) {
    Month("Month"),
    Week("Week"),
    Day("Day"),
    Tasks("Tasks"),
}

enum class ArticlesShown(val label: String) {
    ToRead("To read"),
    Read("Read"),
    Highlights("Highlights"),
}

enum class MusicShown(val label: String) {
    Songs("Songs"),
    Playlists("Playlists"),
    Albums("Albums"),
    Artists("Artists"),
    Stats("Stats"),
}

fun settingAt(row: SettingRow) = Screen.Settings(row, System.nanoTime())

enum class ActivityShown(val label: String) {
    Everything("Everything"),
    ByAi("By an AI"),
    Deleted("Deleted"),
}

private fun Screen.key(at: Int): String =
    when {
        this is Screen.Calendar && opened -> "$at day"
        this is Screen.Files && folder != null -> "$at $this"
        this is Screen.Photos && (album != null || loose) -> "$at $this"
        this is Screen.Notes && folder != null -> "$at $this"
        else -> page?.name ?: "$at $this"
    }

@Serializable
data class Stack(val screens: List<Screen> = listOf(Screen.Home)) {
    val top: Screen
        get() = screens.last()

    val atHome: Boolean
        get() = screens.size == 1

    val keys: List<String>
        get() = screens.mapIndexed { i, screen -> screen.key(i) }

    fun with(screen: Screen) =
        when {
            screen == top -> this
            screen.key(screens.size) == keys.last() -> turnedTo(screen)
            else -> Stack(screens + screen)
        }

    fun turnedTo(screen: Screen) = Stack(screens.dropLast(1) + screen)

    fun without() = if (atHome) this else Stack(screens.dropLast(1))

    fun outOf(parent: Screen) = without().let { if (it.top == parent) it else turnedTo(parent) }

    fun startingAt(screen: Screen) = Stack(listOf(Screen.Home, screen).distinct())
}
