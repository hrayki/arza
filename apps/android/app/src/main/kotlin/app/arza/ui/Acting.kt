package app.arza.ui

import app.arza.ArzaApp
import app.arza.data.Act
import app.arza.data.BookEntity
import app.arza.data.CompleteTaskRequest
import app.arza.data.DueChange
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.EpisodeEntity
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
import app.arza.data.newId
import app.arza.data.putting
import app.arza.data.titleChange
import app.arza.data.with
import java.time.Instant
import java.time.LocalDate

fun ArzaApp.settle(act: Act, now: List<Entity>) {
    if (now.isEmpty()) return answers.changedEverything()
    val items = act.guess + now
    answers.edit(questions.home) { it.after(items, act.upNext) }
    answers.edit(questions.upNext) { it.after(items, act.upNext) }
    val tasks = items.filterIsInstance<TaskEntity>().associateBy { it.id }
    for (pages in listOf(questions.openTasks, questions.doneTasks)) {
        if (tasks.isNotEmpty()) answers.edit(pages.question) { p -> p.copy(items = p.items.map { tasks[it.id] ?: it }) }
    }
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

private fun ArzaApp.moving(moves: List<Pair<TaskEntity, String>>, back: Boolean): Act =
    Act(
        failed = if (moves.size == 1) "${named(moves[0].first.title)} wasn't moved" else "The tasks weren't moved",
        guess = moves.map { (task, to) -> task.copy(properties = task.properties.copy(dueDate = to)) },
        said =
            if (back) null
            else { now -> if (now.size == 1) "Moved ${named(now[0].title)} to today" else "Moved ${now.size} tasks to today" },
        undo =
            if (back) null
            else {
                { moving(moves.map { (task, _) -> task to task.properties.dueDate.orEmpty() }, back = true) }
            },
    ) {
        moves.forEach { (task, _) -> editing.saveFirst(task.id) }
        api.rescheduleTasks(RescheduleTasksRequest(moves.map { (task, to) -> DueChange(to, task.id) }))
    }

fun ArzaApp.moveToToday(tasks: List<TaskEntity>, today: LocalDate) = acts.run(moving(tasks.map { it to today.toString() }, back = false))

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
            listOfNotNull(back, if (begun) setStatus(up.item, TitleStatus.InProgress) else null)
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

private suspend fun ArzaApp.setStatus(title: TitleEntity, status: TitleStatus?) =
    api.updateEntity(title.id, EntityChange(properties = titleChange { this.status = status }))

fun ArzaApp.finish(title: TitleEntity, up: UpNextItem? = null) {
    val verb = doneVerb(title.kind)
    fun undo() =
        Act(
            failed = "${named(title.title)} is still marked ${verb.lowercase()}",
            guess = listOf(title),
            upNext = up?.let { u -> { list -> list.putting(u) } },
        ) {
            listOf(setStatus(title, title.properties.status))
        }
    acts.run(
        Act(
            failed = "${named(title.title)} isn't marked ${verb.lowercase()}",
            guess = listOf(title.with(titleChange { status = TitleStatus.Done })),
            said = { "$verb: ${named(title.title)}" },
            undo = ::undo,
        ) {
            editing.saveFirst(title.id)
            listOf(setStatus(title, TitleStatus.Done))
        }
    )
}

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
