package app.arza.ui

import app.arza.ArzaApp
import app.arza.data.Act
import app.arza.data.BookEntity
import app.arza.data.CompleteTaskRequest
import app.arza.data.DueChange
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.EpisodeEntity
import app.arza.data.EventEntity
import app.arza.data.NewTask
import app.arza.data.PodcastEntity
import app.arza.data.RescheduleTasksRequest
import app.arza.data.SetEpisodeDoneRequest
import app.arza.data.ShowEntity
import app.arza.data.TaskEntity
import app.arza.data.TaskProperties
import app.arza.data.TitleEntity
import app.arza.data.TitleStatus
import app.arza.data.UpNextItem
import app.arza.data.after
import app.arza.data.bookChange
import app.arza.data.eventChange
import app.arza.data.newId
import app.arza.data.putting
import app.arza.data.titleChange
import app.arza.data.with
import java.time.Instant
import java.time.LocalDate
import kotlinx.serialization.json.JsonObject

fun ArzaApp.settle(act: Act, now: List<Entity>) {
    if (now.isEmpty()) return answers.changedEverything()
    val items = act.guess + now
    answers.edit(questions.home) { it.after(items, act.upNext) }
    answers.edit(questions.upNext) { it.after(items, act.upNext) }
    answers.hold(items)
    for (item in now) {
        editing.seen(item)
        answers.changed(item)
    }
}

private fun named(title: String) = "“${title.ifBlank { "Untitled" }}”"

private fun ArzaApp.completing(task: TaskEntity, done: Boolean): Act =
    Act(
        failed = if (done) "${named(task.title)} isn't done yet" else "${named(task.title)} is still done",
        guess = listOf(task.copy(properties = task.properties.copy(done = done))),
        said =
            if (done)
                { now ->
                    val p = (now.first() as? TaskEntity)?.properties
                    if (p != null && !p.done && p.dueDate != null) "Done. Next: ${dueLabel(p.dueDate)}" else "Done: ${named(task.title)}"
                }
            else null,
        undo =
            if (done) {
                { completing(task, false) }
            } else null,
    ) {
        editing.saveFirst(task.id)
        listOf(api.completeTask(task.id, CompleteTaskRequest(done = done, dueDate = task.properties.dueDate)))
    }

fun ArzaApp.complete(task: TaskEntity) = acts.run(completing(task, !task.properties.done))

private fun toThatDay(day: LocalDate): String = dayName(day).let { if (it.startsWith("To")) it.lowercase() else it }

private fun ArzaApp.moving(moves: List<Pair<TaskEntity, String>>, back: Boolean = false): Act =
    Act(
        failed = if (moves.size == 1) "${named(moves[0].first.title)} wasn't moved" else "The tasks weren't moved",
        guess = moves.map { (task, to) -> task.copy(properties = task.properties.copy(dueDate = to)) },
        said =
            if (back) null
            else
                { now ->
                    val what = if (now.size == 1) named(now[0].title) else plural(now.size, "task")
                    "Moved $what to ${dateIn((now[0] as? TaskEntity)?.properties?.dueDate)?.let(::toThatDay) ?: "another day"}"
                },
        undo =
            if (back) null
            else {
                { moving(moves.map { (task, _) -> task to task.properties.dueDate.orEmpty() }, back = true) }
            },
    ) {
        moves.forEach { (task, _) -> editing.saveFirst(task.id) }
        api.rescheduleTasks(RescheduleTasksRequest(moves.map { (task, to) -> DueChange(to, task.id) }))
    }

fun ArzaApp.move(tasks: List<TaskEntity>, to: LocalDate) = acts.run(moving(tasks.map { it to "$to" }))

private fun timesOf(event: EventEntity): JsonObject {
    val p = event.properties
    return eventChange {
        allDay = p.allDay
        if (p.allDay) {
            startDate = p.startDate
            endDate = p.endDate
        } else {
            start = p.start
            end = p.end
        }
    }
}

private fun whenOf(event: EventEntity): String {
    val p = event.properties
    val at = momentIn(p.start).takeUnless { p.allDay }
    val day = at?.toLocalDate() ?: dateIn(p.startDate) ?: return "another day"
    val words = dayInWords(day).let { if (it.startsWith("To")) it.lowercase() else it }
    return if (at == null) words else "$words, ${timeOf(at)}"
}

private fun ArzaApp.shifting(event: EventEntity, to: JsonObject, back: Boolean = false): Act {
    val moved = event.with(to)
    return Act(
        failed = "${named(event.title)} wasn't moved",
        guess = listOf(moved),
        said = if (back) null else { _ -> "Moved ${named(event.title)} to ${whenOf(moved)}" },
        undo =
            if (back) null
            else {
                { shifting(moved, timesOf(event), back = true) }
            },
    ) {
        editing.saveFirst(event.id)
        listOf(api.updateEntity(event.id, EntityChange(properties = to)))
    }
}

fun ArzaApp.move(event: EventEntity, to: LocalDate) = acts.run(shifting(event, timesOf(event.on(to))))

fun ArzaApp.sayMoved(was: EventEntity, now: EventEntity) {
    if (timesOf(was) == timesOf(now)) return
    notify("Moved ${named(now.title)} to ${whenOf(now)}", "Undo") { acts.run(shifting(now, plannedAs(was.properties), back = true)) }
}

fun aboutTask(task: NewTask): String {
    val p = task.properties
    val about = listOf(p?.dueDate?.let { dueLabel(it, p.dueTime) }.orEmpty(), repeatLabel(p?.repeat, p?.repeatEvery))
    return about.filter { it.isNotEmpty() }.joinToString(" · ")
}

fun ArzaApp.add(task: NewTask, onMade: (TaskEntity) -> Unit = {}) {
    val id = newId()
    val at = Instant.now().toString()
    val guess = TaskEntity(id = id, title = task.title, createdAt = at, updatedAt = at, properties = task.properties ?: TaskProperties())
    acts.run(
        Act(failed = "${named(task.title)} wasn't added", guess = listOf(guess), inTurn = false) {
            val made = editing.create(task.copy(id = id)) as? TaskEntity
            made?.let(onMade)
            listOfNotNull(made)
        }
    )
}

fun episodeCode(up: UpNextItem, episode: EpisodeEntity): String {
    val season = episode.properties.season ?: 0
    return if (up.item is ShowEntity && season > 0) "S${season}E${episode.properties.number ?: 0}" else ""
}

private fun afterwards(up: UpNextItem, episode: EpisodeEntity): UpNextItem? {
    val following = up.followingEpisode
    val counted = up.copy(watched = up.watched + 1, remaining = up.remaining - 1, followingEpisode = null)
    return when {
        following != null -> counted.copy(nextEpisode = following, aired = following.metadata.aired)
        up.remaining > 1 -> counted.copy(nextEpisode = episode.copy(properties = episode.properties.copy(done = true)))
        else -> null
    }
}

fun ArzaApp.watched(up: UpNextItem, episode: EpisodeEntity) {
    val heard = up.item is PodcastEntity
    val did = if (heard) "listened" else "watched"
    val name = episodeCode(up, episode).ifEmpty { episode.title }
    val next = afterwards(up, episode)
    fun undo() =
        Act(failed = "$name is still marked $did", upNext = { it.putting(up) }) {
            val back = api.setEpisodeDone(episode.id, SetEpisodeDoneRequest(false))
            val begun = up.watched == 0 && up.item.properties.status == TitleStatus.InProgress
            listOfNotNull(back, if (begun) putBack(up.item)() else null)
        }
    acts.run(
        Act(
            failed = "$name isn't marked $did",
            upNext = { list -> if (next != null) list.putting(next) else list.filterNot { it.item.id == up.item.id } },
            said = { if (heard) "Listened: $name" else "Watched $name" },
            undo = ::undo,
        ) {
            listOf(api.setEpisodeDone(episode.id, SetEpisodeDoneRequest(true)))
        }
    )
}

private fun ArzaApp.marking(episode: EpisodeEntity, done: Boolean): Act {
    val did = if (episode.properties.season == null) "listened" else "watched"
    return Act(
        failed = if (done) "${named(episode.title)} isn't marked $did" else "${named(episode.title)} is still marked $did",
        guess = listOf(episode.copy(properties = episode.properties.copy(done = done))),
    ) {
        listOf(api.setEpisodeDone(episode.id, SetEpisodeDoneRequest(done)))
    }
}

fun ArzaApp.markEpisode(episode: EpisodeEntity, done: Boolean) = acts.run(marking(episode, done))

private fun ArzaApp.markingAll(title: TitleEntity, episodes: List<EpisodeEntity>, done: Boolean): Act =
    Act(
        failed = if (done) "Not every episode is marked watched" else "Some episodes are still marked watched",
        guess = episodes.map { it.copy(properties = it.properties.copy(done = done)) },
        said = if (done) { _ -> "Marked ${plural(episodes.size, "episode")} watched" } else null,
        undo =
            if (done) {
                { markingAll(title, episodes, false) }
            } else null,
    ) {
        episodes.map { api.setEpisodeDone(it.id, SetEpisodeDoneRequest(done)) } + if (done) emptyList() else listOf(putBack(title)())
    }

fun ArzaApp.watchedAll(title: TitleEntity, episodes: List<EpisodeEntity>) = acts.run(markingAll(title, episodes, true))

private fun standing(status: TitleStatus?, finishedOn: String?) = titleChange {
    this.status = status
    this.finishedOn = finishedOn
}

private suspend fun ArzaApp.setStanding(title: TitleEntity, change: JsonObject) =
    api.updateEntity(title.id, EntityChange(properties = change))

private fun ArzaApp.putBack(title: TitleEntity) = suspend {
    setStanding(title, standing(title.properties.status, title.properties.finishedOn))
}

fun ArzaApp.mark(title: TitleEntity, status: TitleStatus, up: UpNextItem? = null) {
    val verb = if (status == TitleStatus.Done) doneVerb(title.kind) else mediaStatusLabel(status, title.kind)
    val change = titleChange { this.status = status }
    fun undo() =
        Act(
            failed = "${named(title.title)} is still marked ${verb.lowercase()}",
            guess = listOf(title),
            upNext = up?.let { u -> { list -> list.putting(u) } },
        ) {
            listOf(putBack(title)())
        }
    acts.run(
        Act(
            failed = "${named(title.title)} isn't marked ${verb.lowercase()}",
            guess = listOf(title.with(change)),
            said = { "$verb: ${named(title.title)}" },
            undo = ::undo,
        ) {
            editing.saveFirst(title.id)
            listOf(setStanding(title, change))
        }
    )
}

fun ArzaApp.finish(title: TitleEntity, up: UpNextItem? = null) = mark(title, TitleStatus.Done, up)

private fun ArzaApp.turning(book: BookEntity, page: Int, back: Boolean = false): Act {
    val change = bookChange { currentPage = page }
    val was = book.properties.currentPage ?: 0
    return Act(
        failed = "The page of ${named(book.title)} wasn't saved",
        guess = listOf(book.with(change)),
        said = if (back) null else { _ -> "${named(book.title)}: page $page" },
        undo =
            if (back) null
            else {
                { turning(book, was, back = true) }
            },
    ) {
        editing.saveFirst(book.id)
        listOf(api.updateEntity(book.id, EntityChange(properties = change)))
    }
}

fun ArzaApp.turnTo(book: BookEntity, page: Int) = acts.run(turning(book, page))
