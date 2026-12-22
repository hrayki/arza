package app.arza.ui

import app.arza.data.EntityType
import app.arza.data.SeriesView
import app.arza.data.ShowCount
import app.arza.data.TitleEntity
import app.arza.data.TitleKind
import app.arza.data.TitleStatus
import app.arza.data.Typed
import app.arza.data.UpNextSeries
import app.arza.data.asA
import java.time.Instant

data class MediaStatus(val id: TitleStatus, val label: String, val auto: Boolean = false)

data class KindInfo(val plural: String, val noun: String, val statuses: List<MediaStatus>, val teach: String)

private fun statuses(want: String, inProgress: String, done: String, dropped: String = "Stopped", auto: Boolean = true) =
    listOf(
        MediaStatus(TitleStatus.Want, want),
        MediaStatus(TitleStatus.InProgress, inProgress, auto),
        MediaStatus(TitleStatus.Done, done),
        MediaStatus(TitleStatus.Dropped, dropped),
    )

fun kindInfo(kind: TitleKind): KindInfo =
    when (kind) {
        TitleKind.Movie ->
            KindInfo(
                "Movies",
                "movie",
                statuses("Want to watch", "Watching", "Watched"),
                "The movies you've seen and the ones you want to.",
            )
        TitleKind.Show ->
            KindInfo("Shows", "show", statuses("Want to watch", "Watching", "Finished"), "The shows you watch, episode by episode.")
        TitleKind.Book ->
            KindInfo(
                "Books",
                "book",
                statuses("Want to read", "Reading", "Read"),
                "What you've read, what you're reading and what's next.",
            )
        TitleKind.Game ->
            KindInfo(
                "Games",
                "game",
                statuses("Want to play", "Playing", "Played", auto = false),
                "The games you've played and the ones you want to.",
            )
        TitleKind.Podcast ->
            KindInfo(
                "Podcasts",
                "podcast",
                statuses("Want to listen", "Listening", "Caught up"),
                "The podcasts you follow, and the episodes you've heard.",
            )
        TitleKind.Article ->
            KindInfo(
                "Articles",
                "article",
                statuses("Read later", "Reading", "Read", dropped = "Archived"),
                "Articles to read later. Arza keeps a clean copy, even if the page changes or goes away.",
            )
    }

val mixedKinds = TitleKind.entries - TitleKind.Article

val mixedStatuses = statuses("Want", "In progress", "Done", auto = false)

val Typed.kind: TitleKind?
    get() = type?.asA<TitleKind>()

val SeriesView.titleKind: TitleKind?
    get() = kind?.asA<TitleKind>()

fun kindLabel(kind: TitleKind): String = if (kind == TitleKind.Show) "TV show" else kindInfo(kind).noun.replaceFirstChar { it.uppercase() }

fun typeName(type: EntityType?): String =
    when (type) {
        EntityType.Note -> "Note"
        EntityType.Folder,
        EntityType.FileFolder -> "Folder"
        EntityType.Event -> "Event"
        EntityType.Task -> "Task"
        EntityType.File -> "File"
        EntityType.Episode -> "Episode"
        EntityType.Album -> "Album"
        EntityType.Track -> "Song"
        EntityType.Artist -> "Artist"
        EntityType.Playlist -> "Playlist"
        EntityType.Series -> "Series"
        EntityType.Movie -> kindLabel(TitleKind.Movie)
        EntityType.Show -> kindLabel(TitleKind.Show)
        EntityType.Book -> kindLabel(TitleKind.Book)
        EntityType.Game -> kindLabel(TitleKind.Game)
        EntityType.Podcast -> kindLabel(TitleKind.Podcast)
        EntityType.Article -> kindLabel(TitleKind.Article)
        null -> "Item"
    }

fun doneVerb(kind: TitleKind?): String =
    when (kind) {
        TitleKind.Movie,
        TitleKind.Show -> "Watched"
        TitleKind.Book,
        TitleKind.Article -> "Read"
        TitleKind.Game -> "Played"
        TitleKind.Podcast -> "Listened"
        null -> "Done"
    }

fun mediaStatusLabel(status: TitleStatus?, kind: TitleKind? = null): String =
    (if (kind != null) kindInfo(kind).statuses else mixedStatuses).firstOrNull { it.id == status }?.label ?: "No status"

data class ShelfItem(val entity: TitleEntity, val episodesAired: Int = 0, val episodesWatched: Int = 0) {
    val id
        get() = entity.id

    val status
        get() = entity.properties.status

    val year: Int
        get() = entity.metadata.year ?: -1

    val createdAt: Instant = runCatching { Instant.parse(entity.createdAt) }.getOrDefault(Instant.EPOCH)
}

fun shelfItems(items: List<TitleEntity>, counts: List<ShowCount>): List<ShelfItem> {
    val byShow = counts.associateBy { it.id }
    return items
        .map { ShelfItem(it, episodesAired = byShow[it.id]?.aired ?: 0, episodesWatched = byShow[it.id]?.watched ?: 0) }
        .sortedByDescending { it.createdAt }
}

val UpNextSeries.number: String
    get() {
        val label = label.orEmpty()
        return when {
            label.isBlank() -> "#" + if (position % 1.0 == 0.0) position.toLong() else position
            label.all { it.isDigit() } -> "#$label"
            else -> label
        }
    }

private fun finished(it: ShelfItem) = it.status == TitleStatus.Done || it.status == TitleStatus.Dropped

fun underway(it: ShelfItem) = it.status == TitleStatus.InProgress || (it.episodesWatched > 0 && !finished(it))

data class Member(val item: ShelfItem, val number: String)

data class ShelfSeries(val view: SeriesView, val members: List<Member>, val matching: List<Member>, val current: Member?, val done: Int)

sealed interface ShelfEntry {
    data class Title(val item: ShelfItem) : ShelfEntry

    data class Series(val series: ShelfSeries) : ShelfEntry
}

fun membersOf(view: SeriesView, byId: Map<String, ShelfItem>): List<Member> {
    val out = mutableListOf<Member>()
    for (e in view.items) {
        val label = e.label?.trim().orEmpty().ifEmpty { (out.size + 1).toString() }
        val item = byId[e.item.id] ?: continue
        out += Member(item, if (label.all { it.isDigit() }) "#$label" else label)
    }
    return out
}

fun currentOf(members: List<Member>): Member? = members.firstOrNull { underway(it.item) } ?: members.firstOrNull { !finished(it.item) }

enum class ShelfSort(val label: String) {
    Added("Recently added"),
    Title("Title"),
    Year("Year"),
}

fun buildShelf(items: List<ShelfItem>, series: List<SeriesView>, status: TitleStatus?, sort: ShelfSort): List<ShelfEntry> {
    val byId = items.associateBy { it.id }
    val matches = { it: ShelfItem -> status == null || it.status == status }
    val grouped = mutableSetOf<String>()
    val entries = mutableListOf<ShelfEntry>()
    for (view in series) {
        if (!view.collapse) continue
        val members = membersOf(view, byId)
        if (members.size < 2) continue
        members.forEach { grouped += it.item.id }
        val matching = members.filter { matches(it.item) }
        if (matching.isEmpty()) continue
        entries +=
            ShelfEntry.Series(
                ShelfSeries(view, members, matching, currentOf(members), members.count { it.item.status == TitleStatus.Done })
            )
    }
    for (it in items) if (it.id !in grouped && matches(it)) entries += ShelfEntry.Title(it)
    val inside = { e: ShelfEntry ->
        if (e is ShelfEntry.Title) listOf(e.item) else (e as ShelfEntry.Series).series.matching.map { it.item }
    }
    return when (sort) {
        ShelfSort.Title ->
            entries.sortedWith { a, b ->
                naturalCompare(
                    if (a is ShelfEntry.Title) a.item.entity.title else (a as ShelfEntry.Series).series.view.series.title,
                    if (b is ShelfEntry.Title) b.item.entity.title else (b as ShelfEntry.Series).series.view.series.title,
                )
            }
        ShelfSort.Year -> entries.sortedByDescending { e -> inside(e).maxOf { it.year } }
        ShelfSort.Added -> entries.sortedByDescending { e -> inside(e).maxOf { it.createdAt } }
    }
}

fun seriesOnShelf(series: List<SeriesView>, items: List<ShelfItem>): Set<String> {
    val byId = items.associateBy { it.id }
    return series.filter { it.collapse && membersOf(it, byId).size >= 2 }.map { it.series.id }.toSet()
}

fun countLine(s: ShelfSeries, filtered: Boolean): String {
    val kind = s.view.titleKind
    val plural = kind?.let { kindInfo(it).plural.lowercase() } ?: "titles"
    if (filtered) return "${s.matching.size} of ${s.members.size} $plural"
    return "${s.members.size} $plural · ${s.done} ${mediaStatusLabel(TitleStatus.Done, kind).lowercase()}"
}

fun nextLine(s: ShelfSeries): Pair<TitleStatus?, String> {
    val kind = s.view.titleKind
    val cur = s.current
    return when {
        cur != null && underway(cur.item) ->
            TitleStatus.InProgress to "${mediaStatusLabel(TitleStatus.InProgress, kind)}: ${cur.item.entity.title}"
        cur != null -> cur.item.status to "Next: ${cur.item.entity.title}"
        s.done == s.members.size -> TitleStatus.Done to "All ${mediaStatusLabel(TitleStatus.Done, kind).lowercase()}"
        else -> TitleStatus.Dropped to mediaStatusLabel(TitleStatus.Dropped, kind)
    }
}
