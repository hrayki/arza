package app.arza.data

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

private const val PATIENCE = 30_000L

typealias UpNextChange = (List<UpNextItem>) -> List<UpNextItem>

class Act(
    val failed: String,
    val guess: List<Entity> = emptyList(),
    val upNext: UpNextChange? = null,
    val said: ((List<Entity>) -> String)? = null,
    val undo: (() -> Act)? = null,
    val inTurn: Boolean = true,
    val ask: suspend () -> List<Entity>,
)

fun TitleEntity.finished() = properties.status == TitleStatus.Done || properties.status == TitleStatus.Dropped

fun List<UpNextItem>.putting(next: UpNextItem) =
    if (any { it.item.id == next.item.id }) map { if (it.item.id == next.item.id) next else it } else listOf(next) + this

private fun List<UpNextItem>.holding(title: TitleEntity) = map { if (it.item.id == title.id) it.copy(item = title) else it }

private fun <E : Entity> List<E>.put(item: E) = if (any { it.id == item.id }) map { if (it.id == item.id) item else it } else this + item

fun List<ScheduleItem>.holding(item: Entity): List<ScheduleItem> {
    if (item !is TaskEntity && item !is EventEntity) return this
    if (none { it.item.id == item.id }) return if (item is TaskEntity) this + ScheduleItem(item, date = item.properties.dueDate) else this
    val repeats = item is EventEntity && item.properties.repeat != null
    return map { if (it.item.id != item.id) it else if (repeats) it.copy(item = item) else ScheduleItem(item) }
}

fun Day.holding(item: Entity): Day {
    val held = copy(schedule = schedule.holding(item))
    if (item !is TaskEntity) return held
    return held.copy(done = done.mapNotNull { if (it.id != item.id) it else item.takeIf { task -> task.properties.done } })
}

@JvmName("scheduleHolding") fun List<ScheduleItem>.holding(items: List<Entity>) = items.fold(this) { list, item -> list.holding(item) }

fun Day.holding(items: List<Entity>): Day = items.fold(this) { day, item -> day.holding(item) }

fun guessed(acts: List<Act>): List<Entity> = acts.flatMap { it.guess }

fun Home.holding(item: Entity): Home =
    when (item) {
        is TaskEntity ->
            when {
                schedule.any { it.item.id == item.id } ->
                    copy(schedule = schedule.map { if (it.item.id == item.id) it.copy(item = item) else it })
                overdue.any { it.id == item.id } -> copy(overdue = overdue.put(item))
                else -> copy(schedule = schedule + ScheduleItem(item))
            }
        is ArticleEntity -> copy(toRead = toRead.put(item))
        is TitleEntity -> copy(upNext = upNext.holding(item))
        else -> this
    }

fun Home.after(items: List<Entity>, change: UpNextChange?): Home =
    items.fold(this, Home::holding).let { if (change == null) it else it.copy(upNext = change(it.upNext)) }

fun Home.after(acts: List<Act>): Home = acts.fold(this) { home, act -> home.after(act.guess, act.upNext) }

fun List<UpNextItem>.after(items: List<Entity>, change: UpNextChange?): List<UpNextItem> =
    items.filterIsInstance<TitleEntity>().fold(this, List<UpNextItem>::holding).let { if (change == null) it else change(it) }

fun List<UpNextItem>.after(acts: List<Act>): List<UpNextItem> = acts.fold(this) { list, act -> list.after(act.guess, act.upNext) }

fun TaskEntity.after(acts: List<Act>): TaskEntity = listOf(this).after(acts).first()

@JvmName("tasksAfter")
fun List<TaskEntity>.after(acts: List<Act>): List<TaskEntity> {
    val guessed = acts.flatMap { it.guess }.filterIsInstance<TaskEntity>().associateBy { it.id }
    val made = guessed.values.filter { it.version == 0 && none { task -> task.id == it.id } }
    return map { guessed[it.id] ?: it } + made
}

@JvmName("episodesAfter")
fun List<EpisodeEntity>.after(acts: List<Act>): List<EpisodeEntity> {
    val guessed = guessed(acts).filterIsInstance<EpisodeEntity>().associateBy { it.id }
    return if (guessed.isEmpty()) this else map { guessed[it.id] ?: it }
}

class Acts(
    private val scope: CoroutineScope,
    private val account: Account,
    private val settle: (Act, List<Entity>) -> Unit,
    private val tell: (text: String, undo: (() -> Unit)?) -> Unit,
) {
    private val _pending = MutableStateFlow<List<Act>>(emptyList())
    val pending: StateFlow<List<Act>> = _pending.asStateFlow()

    private val turn = Mutex()

    fun run(act: Act): Job = scope.launch {
        _pending.update { it + act }
        try {
            attempt { account.run { if (act.inTurn) turn.withLock { soon(act.ask) } else act.ask() } }
                .onSuccess { now ->
                    settle(act, now)
                    if (now.isNotEmpty() && act.said != null) tell(act.said(now), act.undo?.let { undo -> { run(undo()) } })
                }
                .onFailure { tell("${act.failed}. ${it.userMessage()}.", null) }
        } finally {
            _pending.update { it - act }
        }
    }

    private suspend fun soon(ask: suspend () -> List<Entity>) = withTimeoutOrNull(PATIENCE) { ask() } ?: throw TooSlow()
}
