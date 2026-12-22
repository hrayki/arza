package app.arza.ui

import app.arza.data.TitleKind
import kotlinx.serialization.Serializable

@Serializable
sealed interface Screen {
    @Serializable data object Home : Screen

    @Serializable data object Calendar : Screen

    @Serializable data class Notes(val folder: String? = null) : Screen

    @Serializable data object Articles : Screen

    @Serializable data class Media(val kind: TitleKind? = null) : Screen

    @Serializable data class Music(val at: MusicAt = MusicAt()) : Screen

    @Serializable data class Files(val folder: String? = null) : Screen

    @Serializable data class Photos(val album: String? = null, val albums: Boolean = false) : Screen

    @Serializable data object Search : Screen

    @Serializable data object Activity : Screen

    @Serializable data object Settings : Screen

    @Serializable data object Backup : Screen

    @Serializable data class Note(val id: String, val isNew: Boolean = false) : Screen

    @Serializable data class Title(val id: String, val reading: Boolean = false) : Screen
}

val Screen.page: Place?
    get() =
        when (this) {
            Screen.Home -> Place.Home
            Screen.Calendar -> Place.Calendar
            is Screen.Notes -> Place.Notes
            Screen.Articles -> Place.Articles
            is Screen.Media -> Place.Media
            is Screen.Music -> Place.Music
            is Screen.Files -> Place.Files
            is Screen.Photos -> Place.Photos
            else -> null
        }

private val Screen.inside: Boolean
    get() = (this is Screen.Files && folder != null) || (this is Screen.Photos && album != null)

@Serializable
data class Stack(val screens: List<Screen> = listOf(Screen.Home)) {
    val top: Screen
        get() = screens.last()

    val atHome: Boolean
        get() = screens.size == 1

    val keys: List<String>
        get() = screens.mapIndexed { i, screen -> screen.page?.name.takeUnless { screen.inside } ?: "$i $screen" }

    fun with(screen: Screen) = if (screen == top) this else Stack(screens + screen)

    fun turnedTo(screen: Screen) = Stack(screens.dropLast(1) + screen)

    fun without() = if (atHome) this else Stack(screens.dropLast(1))

    fun outOf(parent: Screen) = without().let { if (it.top == parent) it else turnedTo(parent) }

    fun startingAt(screen: Screen) = Stack(listOf(Screen.Home, screen).distinct())
}
