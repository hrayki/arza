package app.arza.ui

import app.arza.data.EntitySummary
import app.arza.data.SeriesView
import java.time.LocalDate
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.intOrNull

data class MediaStatus(val id: String, val label: String, val auto: Boolean = false)

data class KindInfo(val kind: String, val plural: String, val noun: String, val statuses: List<MediaStatus>, val teach: String)

private fun watch(done: String) =
    listOf(
        MediaStatus("want", "Want to watch"),
        MediaStatus("in_progress", "Watching", auto = true),
        MediaStatus("done", done),
        MediaStatus("dropped", "Stopped"),
    )

val mediaKinds: List<KindInfo> =
    listOf(
        KindInfo("movie", "Movies", "movie", watch("Watched"), "The movies you've seen and the ones you want to."),
        KindInfo("show", "Shows", "show", watch("Finished"), "The shows you watch, episode by episode."),
        KindInfo(
            "book",
            "Books",
            "book",
            listOf(
                MediaStatus("want", "Want to read"),
                MediaStatus("in_progress", "Reading", auto = true),
                MediaStatus("done", "Read"),
                MediaStatus("dropped", "Stopped"),
            ),
            "What you've read, what you're reading and what's next.",
        ),
        KindInfo(
            "game",
            "Games",
            "game",
            listOf(
                MediaStatus("want", "Want to play"),
                MediaStatus("in_progress", "Playing"),
                MediaStatus("done", "Played"),
                MediaStatus("dropped", "Stopped"),
            ),
            "The games you've played and the ones you want to.",
        ),
        KindInfo(
            "podcast",
            "Podcasts",
            "podcast",
            listOf(
                MediaStatus("want", "Want to listen"),
                MediaStatus("in_progress", "Listening", auto = true),
                MediaStatus("done", "Caught up"),
                MediaStatus("dropped", "Stopped"),
            ),
            "The podcasts you follow, and the episodes you've heard.",
        ),
        KindInfo(
            "article",
            "Articles",
            "article",
            listOf(
                MediaStatus("want", "Read later"),
                MediaStatus("in_progress", "Reading", auto = true),
                MediaStatus("done", "Read"),
                MediaStatus("dropped", "Archived"),
            ),
            "Articles to read later. Arza keeps a clean copy, even if the page changes or goes away.",
        ),
    )

val mixedKinds = listOf("movie", "show", "book", "game", "podcast")

val mixedStatuses =
    listOf(
        MediaStatus("want", "Want"),
        MediaStatus("in_progress", "In progress"),
        MediaStatus("done", "Done"),
        MediaStatus("dropped", "Stopped"),
    )

private val typeNames =
    mapOf(
        "note" to "Note",
        "folder" to "Folder",
        "event" to "Event",
        "task" to "Task",
        "file" to "File",
        "file_folder" to "Folder",
        "episode" to "Episode",
        "album" to "Album",
        "track" to "Song",
        "artist" to "Artist",
        "playlist" to "Playlist",
        "workout" to "Workout",
        "routine" to "Routine",
        "measurement" to "Measurement",
        "transaction" to "Transaction",
        "budget" to "Budget",
        "money_account" to "Account",
        "series" to "Series",
    )

fun typeName(type: String): String = if (mediaKinds.any { it.kind == type }) kindLabel(type) else typeNames[type] ?: type

fun doneVerb(kind: String): String =
    when (kind) {
        "book",
        "article" -> "Read"
        "game" -> "Played"
        "podcast" -> "Listened"
        else -> "Watched"
    }

fun kindInfo(kind: String): KindInfo = mediaKinds.firstOrNull { it.kind == kind } ?: mediaKinds.first()

fun mediaStatusLabel(status: String, kind: String? = null): String =
    (if (kind != null) kindInfo(kind).statuses else mediaKinds.flatMap { it.statuses }).firstOrNull { it.id == status }?.label
        ?: "No status"

data class ShelfItem(val entity: EntitySummary, val createdAt: Long, val episodesAired: Int = 0, val episodesWatched: Int = 0) {
    val id
        get() = entity.id

    val status
        get() = entity.properties.str("status")

    val year: Int
        get() = (entity.metadata["year"] as? JsonPrimitive)?.takeIf { !it.isString }?.intOrNull ?: -1
}

fun createdAtOf(id: String): Long = id.replace("-", "").take(12).toLongOrNull(16) ?: -1L

fun shelfItems(items: List<EntitySummary>, episodes: List<EntitySummary>, today: LocalDate = LocalDate.now()): List<ShelfItem> {
    val on = today.toString()
    val byShow = episodes.filter { it.parentId != null && it.properties.intVal("season") > 0 }.groupBy { it.parentId }
    return items
        .map { it ->
            val eps = byShow[it.id].orEmpty()
            ShelfItem(
                entity = it,
                createdAt = createdAtOf(it.id),
                episodesAired = eps.count { e -> e.metadata.str("aired").let { a -> a.isNotEmpty() && a <= on } },
                episodesWatched = eps.count { e -> e.properties.bool("done") },
            )
        }
        .sortedByDescending { it.createdAt }
}

private fun finished(it: ShelfItem) = it.status == "done" || it.status == "dropped"

fun underway(it: ShelfItem) = it.status == "in_progress" || (it.episodesWatched > 0 && !finished(it))

data class Member(val item: ShelfItem, val number: String)

data class ShelfSeries(val view: SeriesView, val members: List<Member>, val matching: List<Member>, val current: Member?, val done: Int)

sealed interface ShelfEntry {
    data class Title(val item: ShelfItem) : ShelfEntry

    data class Series(val series: ShelfSeries) : ShelfEntry
}

fun membersOf(view: SeriesView, byId: Map<String, ShelfItem>): List<Member> {
    val out = mutableListOf<Member>()
    for (e in view.items) {
        val label = e.label.trim().ifEmpty { (out.size + 1).toString() }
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

fun buildShelf(items: List<ShelfItem>, series: List<SeriesView>, status: String, sort: ShelfSort): List<ShelfEntry> {
    val byId = items.associateBy { it.id }
    val matches = { it: ShelfItem -> status == "all" || it.status == status }
    val grouped = mutableSetOf<String>()
    val entries = mutableListOf<ShelfEntry>()
    for (view in series) {
        if (!view.collapse) continue
        val members = membersOf(view, byId)
        if (members.size < 2) continue
        members.forEach { grouped += it.item.id }
        val matching = members.filter { matches(it.item) }
        if (matching.isEmpty()) continue
        entries += ShelfEntry.Series(ShelfSeries(view, members, matching, currentOf(members), members.count { it.item.status == "done" }))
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
    val kind = s.view.kind
    val plural = kindInfo(kind).plural.lowercase()
    if (filtered) return "${s.matching.size} of ${s.members.size} $plural"
    return "${s.members.size} $plural · ${s.done} ${mediaStatusLabel("done", kind).lowercase()}"
}

fun nextLine(s: ShelfSeries): Pair<String, String> {
    val kind = s.view.kind
    val cur = s.current
    return when {
        cur != null && underway(cur.item) -> "in_progress" to "${mediaStatusLabel("in_progress", kind)}: ${cur.item.entity.title}"
        cur != null -> cur.item.status to "Next: ${cur.item.entity.title}"
        s.done == s.members.size -> "done" to "All ${mediaStatusLabel("done", kind).lowercase()}"
        else -> "dropped" to mediaStatusLabel("dropped", kind)
    }
}
