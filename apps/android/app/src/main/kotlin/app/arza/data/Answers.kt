package app.arza.data

import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

private const val MOST = 40
private const val MOST_KEPT = 300
private const val REMEMBERED = 200
private const val FRESH = 10_000L
private const val KEPT_FOR = 7 * 24 * 60 * 60_000L

typealias About = (LiveEvent) -> Boolean

internal val LiveEvent.anything: Boolean
    get() = type == null || type == LiveTopic.Import

fun about(vararg topics: LiveTopic, text: Boolean = false): About = { event ->
    event.anything || (event.type in topics && (text || event.fields != listOf(LivePart.Body)))
}

fun itemName(id: String) = "item $id"

fun aboutItem(id: String): About = { event -> event.anything || event.id == id || event.parentId == id }

val aboutAnyItem: About = { event ->
    event.type != LiveTopic.Settings && event.type != LiveTopic.Notification && event.type != LiveTopic.MusicListen
}

class Keep<T : Any>(val serializer: KSerializer<T>, val part: (T) -> T = { it })

typealias Holding<T> = (T, List<Entity>) -> T

class Question<T : Any>(
    val name: String,
    val about: About,
    val keep: Keep<T>? = null,
    val holding: Holding<T>? = null,
    val freshFor: Long = FRESH,
    val ask: suspend (shown: T?) -> T,
)

@Serializable data class KeptAnswer(val at: Long, val value: JsonElement)

data class Problem(val why: String, val gone: Boolean = false)

data class Answered<T : Any>(
    val value: T? = null,
    val at: Long = 0,
    val old: Boolean = false,
    val asking: Boolean = false,
    val looking: Boolean = false,
    val problem: Problem? = null,
) {
    val sure: Boolean
        get() = value != null && !old && !asking && problem == null
}

class Answer<T : Any> internal constructor(private val question: Question<T>, private val all: Answers) {
    private val _now = MutableStateFlow(Answered<T>(looking = question.keep != null))
    val now: StateFlow<Answered<T>> = _now.asStateFlow()

    private val turn = Mutex()
    private var stale = true
    private var edits = 0
    private var changing = 0
    @Volatile private var forgotten = false

    internal var watching = 0
        private set

    internal val about: About
        get() = question.about

    init {
        question.keep?.let { keep -> all.scope.launch { recall(keep) } }
    }

    private suspend fun recall(keep: Keep<T>) =
        withContext(Dispatchers.Default) {
            val kept =
                all.disk
                    .get(question.name)
                    ?.takeIf { all.clock() - it.at < KEPT_FOR }
                    ?.let { runCatching { it.at to wire.decodeFromJsonElement(keep.serializer, it.value) }.getOrNull() }
            _now.update {
                if (kept == null || it.value != null || forgotten) it.copy(looking = false)
                else it.copy(value = kept.second, at = kept.first, old = true, looking = false)
            }
        }

    internal val catchingUp: Boolean
        get() = watching > 0 && _now.value.let { it.old && it.asking }

    fun watch() {
        watching++
        if (all.clock() - _now.value.at > question.freshFor || _now.value.old) stale = true
        if (stale) refresh()
    }

    fun unwatch() {
        watching--
        all.look()
    }

    fun refresh(): Job {
        stale = true
        return all.scope.launch {
            turn.withLock { ask() }
            all.look()
        }
    }

    internal fun changed() {
        stale = true
        if (watching > 0 && all.active) refresh()
    }

    internal fun resume() {
        if (watching > 0 && stale) refresh()
    }

    internal fun forget() {
        forgotten = true
        _now.value = Answered()
    }

    fun edit(change: (T) -> T) {
        edits++
        val was = _now.value.value ?: return
        val now = change(was)
        if (now == was) return
        _now.update { it.copy(value = now) }
        keep()
    }

    suspend fun <R> changing(change: suspend () -> R): R {
        changing++
        try {
            return change()
        } finally {
            changing--
        }
    }

    internal fun saved(value: T) {
        edits++
        _now.update { it.copy(value = value, at = all.clock(), looking = false, problem = null) }
        keep()
    }

    private fun keptAs(value: T, at: Long) = question.keep?.let { KeptAnswer(at, wire.encodeToJsonElement(it.serializer, it.part(value))) }

    private fun keep() {
        val now = _now.value
        val value = now.value ?: return
        all.scope.launch {
            val kept = withContext(Dispatchers.Default) { keptAs(value, now.at) } ?: return@launch
            if (!forgotten && _now.value.value === value) all.disk.put(question.name, kept)
        }
    }

    internal fun hold(items: List<Entity>) {
        question.holding?.let { holding -> edit { holding(it, items) } }
    }

    private suspend fun ask() {
        while (stale && changing == 0 && !forgotten) {
            stale = false
            _now.update { it.copy(asking = true) }
            all.look()
            val edited = edits
            val shown = _now.value.value
            val answer = attempt {
                all.account.run {
                    withContext(Dispatchers.Default) {
                        val fresh = question.ask(shown).let { if (it == shown) shown else it }
                        fresh to keptAs(fresh, all.clock())
                    }
                }
            }
            if (forgotten) return
            answer
                .onSuccess { (value, kept) ->
                    if (edited != edits || changing > 0) {
                        stale = true
                        _now.update { it.copy(asking = false) }
                        return@onSuccess
                    }
                    _now.update { Answered(value, at = all.clock(), asking = stale) }
                    if (kept != null) all.disk.put(question.name, kept)
                }
                .onFailure { why ->
                    val gone = why is ApiException && why.code == 404
                    _now.update { it.copy(asking = false, problem = Problem(why.userMessage(), gone)) }
                    stale = true
                    return
                }
        }
    }

    suspend fun more(add: suspend (T) -> T) {
        if (!turn.tryLock()) return
        try {
            val shown = _now.value.value ?: return
            val edited = edits
            attempt { all.account.run { withContext(Dispatchers.Default) { add(shown) } } }
                .onSuccess { if (edited == edits && !forgotten) _now.update { now -> now.copy(value = it, problem = null) } }
                .onFailure { why ->
                    stale = true
                    _now.update { it.copy(problem = Problem(why.userMessage())) }
                }
        } finally {
            turn.unlock()
        }
    }
}

class Answers(
    val scope: CoroutineScope,
    internal val account: Account,
    internal val disk: Kept<KeptAnswer>,
    internal val clock: () -> Long = { Instant.now().toEpochMilli() },
) {
    private val all = LinkedHashMap<String, Answer<*>>(MOST, 0.75f, true)
    private val made = LinkedHashSet<String>()

    var active = false
        private set

    private val _catchingUp = MutableStateFlow(false)
    val catchingUp: StateFlow<Boolean> = _catchingUp.asStateFlow()

    @Suppress("UNCHECKED_CAST")
    fun <T : Any> of(question: Question<T>): Answer<T> {
        val answer = all.getOrPut(question.name) { Answer(question, this) } as Answer<T>
        if (all.size > MOST) all.entries.firstOrNull { it.value.watching == 0 && it.value !== answer }?.let { all.remove(it.key) }
        return answer
    }

    @Suppress("UNCHECKED_CAST") fun <T : Any> known(question: Question<T>): T? = (all[question.name] as Answer<T>?)?.now?.value?.value

    fun <T : Any> edit(question: Question<T>, change: (T) -> T) {
        if (question.name in all) of(question).edit(change)
    }

    fun hold(items: List<Entity>) = all.values.toList().forEach { it.hold(items) }

    fun changed(vararg events: LiveEvent) {
        val others = events.filterNot { "${it.id} ${it.version}" in made }
        for (answer in all.values.toList()) if (others.any(answer.about)) answer.changed()
    }

    @Suppress("UNCHECKED_CAST") private fun known(item: Entity) = all[itemName(item.id)] as Answer<Entity>?

    fun changed(topic: LiveTopic) = changed(LiveEvent(type = topic))

    fun changed(item: Entity, parts: List<LivePart> = emptyList()) {
        val event = LiveEvent(fields = parts, id = item.id, parentId = item.parentId, type = item.type?.asA<LiveTopic>())
        val known = known(item)
        val shown = known?.now?.value?.value
        if (shown == null || shown.version <= item.version) {
            if (known != null) known.saved(item)
            else disk.replace(itemName(item.id)) { KeptAnswer(clock(), wire.encodeToJsonElement(EntitySerializer, item)) }
            hold(listOf(item))
        }
        for (answer in all.values.toList()) if (answer !== known && answer.about(event)) answer.changed()
        made += "${item.id} ${item.version}"
        if (made.size > REMEMBERED) made.remove(made.first())
    }

    fun changedEverything() = changed(LiveEvent())

    fun shown() {
        active = true
        changedEverything()
    }

    fun hidden() {
        active = false
    }

    internal fun look() {
        _catchingUp.value = all.values.any { it.catchingUp }
    }

    internal fun resume() = all.values.toList().forEach { it.resume() }

    fun refreshShown() = all.values.toList().forEach { if (it.watching > 0) it.refresh() }

    fun forget() {
        all.values.forEach { it.forget() }
        all.clear()
        made.clear()
    }

    fun tidy() = disk.trim(KEPT_FOR, MOST_KEPT)

    fun erase() = disk.erase()
}
