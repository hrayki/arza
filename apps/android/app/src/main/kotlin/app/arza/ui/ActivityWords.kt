package app.arza.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import app.arza.data.Action
import app.arza.data.Activity
import app.arza.data.ChangedPart
import app.arza.data.LinkUse
import app.arza.data.RelationType
import app.arza.data.Settings
import app.arza.data.Subject
import app.arza.data.TitleKind
import app.arza.data.asA
import app.arza.data.values
import java.io.File
import java.time.LocalDate
import java.time.ZoneId
import kotlin.math.abs

private val named =
    mapOf(
        "location" to "Place",
        "current_page" to "Page",
        "platform" to "Platform",
        "priority" to "Priority",
        "due_time" to "Time",
        "track_number" to "Track number",
        "disc_number" to "Disc",
        "theme" to "Theme",
        "time_zone" to "Time zone",
        "allow_ai_updates" to "Updates by an AI",
        "edition_id" to "Edition",
    )

private val repeats = mapOf("daily" to "every day", "weekly" to "every week", "monthly" to "every month", "yearly" to "every year")

private const val WHOLE = 100

private fun day(value: String) = dateIn(value)?.let { fullDay(it) } ?: value

private fun at(value: String) =
    momentIn(value)?.takeIf { 'T' in value }?.let { "${fullDay(it.toLocalDate())}, ${timeOf(it)}" } ?: day(value)

private fun plain(what: String) = named[what] ?: what.replace('_', ' ').replaceFirstChar(Char::uppercase)

private fun size(text: String) = text.toLongOrNull()?.takeIf { it > 0 }?.let(::formatBytes).orEmpty()

private fun sayWords(from: String, to: String): String {
    val more = (to.toIntOrNull() ?: 0) - (from.toIntOrNull() ?: 0)
    return if (more > 0) "Wrote ${plural(more, "word")}" else if (more < 0) "Took out ${plural(-more, "word")}" else "Changed the words"
}

private fun sayStatus(to: String, type: Subject?): String {
    val kind = type?.asA<TitleKind>()
    val label = kind?.let { kindInfo(it).statuses }?.firstOrNull { it.id.value == to }?.label
    return if (label != null) "Marked “$label”" else "Status cleared"
}

private fun sayChange(part: ChangedPart, type: Subject?): String? {
    val from = part.from.orEmpty()
    val to = part.to.orEmpty()
    val yes = to == "true"
    fun unlessGone(words: String) = words.takeIf { to.isNotEmpty() }
    return when (part.what) {
        "title" -> if (from.isEmpty()) null else "Renamed from “$from”"
        "words" -> sayWords(from, to)
        "folder" -> if (to.isNotEmpty()) "Moved to $to" else if (from.isNotEmpty()) "Moved out of $from" else "Moved"
        "locked" -> if (yes) "Hidden from AI" else "Shown to AI"
        "pinned" -> if (yes) "Pinned" else "Unpinned"
        "favourite" -> if (yes) "Made a favourite" else "No longer a favourite"
        "done" -> if (yes) "Marked done" else "Marked not done"
        "status" -> sayStatus(to, type)
        "due_date" -> if (to.isEmpty()) "Date taken away" else if (from.isEmpty()) "Planned for ${day(to)}" else "Moved to ${day(to)}"
        "start",
        "start_date" -> unlessGone("Moved to ${at(to)}")
        "end",
        "end_date" -> unlessGone("Ends ${at(to)}")
        "finished_on" -> unlessGone("Finished on ${day(to)}")
        "all_day" -> if (yes) "Made an all-day event" else "Given a time"
        "repeat" -> repeats[to]?.let { "Repeats $it" } ?: "Stopped repeating"
        "repeat_until" -> if (to.isEmpty()) "Repeats without an end" else "Repeats until ${day(to)}"
        "repeat_every" -> "Repeats every ${to.ifEmpty { "1" }}"
        "remind_minutes_before" -> if (to.isEmpty()) "Reminder taken away" else if (from.isEmpty()) "Reminder added" else "Reminder changed"
        "current_page" -> unlessGone(if (from.isEmpty()) "On page $to" else "Page $from → $to")
        "read_to" -> unlessGone(if ((to.toIntOrNull() ?: 0) >= WHOLE) "Read to the end" else "Read to $to%")
        "turned" -> (to.toIntOrNull() ?: 0).let { "Turned ${abs(it)}° ${if (it < 0) "left" else "right"}" }
        "content" -> "New version, ${size(from)} → ${size(to)}"
        "tracks" -> "Changed its songs"
        "titles" -> "Changed its titles or their order"
        "details" -> "Changed its details"
        "restored" -> "Taken back out of the trash"
        "edition_id" -> "Another edition"
        "time_zone" -> "${plain(part.what)}: ${from.ifEmpty { "none" }} → ${to.ifEmpty { "none" }}".takeIf { type == Subject.Settings }
        "allow_ai_updates" -> "${plain(part.what)}: ${if (yes) "on" else "off"}"
        else -> {
            val name = plain(part.what)
            if (to.isEmpty()) "$name taken away" else if (from.isEmpty()) "$name: $to" else "$name: $from → $to"
        }
    }
}

private val starts = setOf("start", "start_date")
private val ends = setOf("end", "end_date")

private fun sayEdit(changed: List<ChangedPart>, type: Subject?): String {
    val moved = changed.any { it.what in starts }
    return changed.filterNot { moved && it.what in ends }.mapNotNull { sayChange(it, type) }.distinct().joinToString(" · ")
}

fun sayActivity(a: Activity): String {
    val about = a.changes
    val other = about.targetTitle?.ifEmpty { null } ?: "something"
    return when (a.action) {
        Action.Created -> if (about.type == Subject.File) "Uploaded" else "Added"
        Action.Deleted -> "Deleted"
        Action.Linked ->
            when (about.relation) {
                RelationType.InPlaylist -> "Put on $other"
                RelationType.InSeries -> "Added to $other"
                else -> "Linked to $other${about.label?.ifEmpty { null }?.let { ", $it" }.orEmpty()}"
            }
        Action.Unlinked ->
            when (about.relation) {
                RelationType.InPlaylist -> "Taken off $other"
                RelationType.InSeries -> "Taken out of $other"
                else -> "No longer linked to $other"
            }
        Action.Fetched -> "Read this page"
        Action.Shared -> if (about.link == LinkUse.Upload) "Made a link to upload a file" else "Made a link to download this"
        Action.Requested -> "Asked for a file"
        Action.Downloaded -> "Downloaded"
        Action.Started ->
            "Started updating" + if (about.from.isNullOrEmpty() || about.to.isNullOrEmpty()) "" else " ${about.from} → ${about.to}"
        Action.Updated,
        null -> {
            val said = sayEdit(a.changed, about.type).ifEmpty { if (a.changed.any { it.what == "title" }) "Named" else "Changed" }
            if (about.undo) "$said (an undo)" else said
        }
    }
}

private const val ENOUGH_ALIKE = 4

sealed interface ActivityRow {
    val key: String

    class Thing(val acts: List<Activity>) : ActivityRow {
        override val key = "thing ${acts[0].id}"
    }

    class Many(val alike: List<Activity>) : ActivityRow {
        override val key = "many ${alike[0].id}"
    }
}

private fun who(a: Activity) = "${a.actorKind} ${a.actorId}"

private fun together(things: List<ActivityRow.Thing>): List<ActivityRow> {
    val out = mutableListOf<ActivityRow>()
    var run = mutableListOf<ActivityRow.Thing>()

    fun kind(thing: ActivityRow.Thing): String? {
        val a = thing.acts.singleOrNull() ?: return null
        return if (a.undoneAt != null || a.action == Action.Updated) null else "${a.action} ${a.changes.type} ${who(a)}"
    }

    fun end() {
        if (run.size < ENOUGH_ALIKE) out += run else out += ActivityRow.Many(run.map { it.acts[0] })
        run = mutableListOf()
    }
    for (thing in things) {
        val own = kind(thing)
        if (run.isNotEmpty() && (own == null || own != kind(run[0]))) end()
        run += thing
        if (own == null) end()
    }
    end()
    return out
}

fun arrangeActivity(list: List<Activity>, zone: ZoneId = ZoneId.systemDefault()): List<Pair<LocalDate, List<ActivityRow>>> {
    val days = linkedMapOf<LocalDate, LinkedHashMap<String, MutableList<Activity>>>()
    for (a in list) {
        val day = momentIn(a.createdAt, zone)?.toLocalDate() ?: continue
        days.getOrPut(day) { linkedMapOf() }.getOrPut("${a.entityId ?: a.id} ${who(a)}") { mutableListOf() } += a
    }
    return days.map { (day, things) -> day to together(things.values.map(ActivityRow::Thing)) }
}
