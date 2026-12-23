package app.arza.data

import java.security.MessageDigest
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject

typealias Values = Map<String, JsonElement>

data class Edit(val title: String? = null, val body: String? = null, val properties: JsonObject? = null)

sealed interface SaveState {
    data object Saved : SaveState

    data object Editing : SaveState

    data object Saving : SaveState

    data class Failed(val why: String, val tries: Int, val again: Boolean) : SaveState

    data class Conflict(val theirs: Entity) : SaveState

    data object Gone : SaveState
}

@Serializable
data class Draft(
    val id: String,
    val mine: Map<String, JsonElement>,
    val base: Map<String, JsonElement> = emptyMap(),
    val sent: Map<String, List<String>> = emptyMap(),
    val type: EntityType? = null,
    val parent: String? = null,
    val name: String = "",
    val version: Int = 0,
    val at: Long = 0,
)

enum class Failure {
    Conflict,
    Gone,
    Passing,
    Refused,
}

data class Trouble(val failure: Failure, val why: String)

interface EditServer {
    suspend fun save(id: String, change: Edit, version: Int, item: Entity): Entity

    suspend fun read(id: String): Entity

    fun explain(error: Exception): Trouble
}

interface Shelf {
    fun put(draft: Draft): Boolean

    fun clear(id: String)
}

data class Edited(
    val id: String,
    val state: SaveState = SaveState.Saved,
    val item: Entity? = null,
    val kind: EntityType? = null,
    val title: String = "",
    val body: String = "",
    val properties: JsonObject = JsonObject(emptyMap()),
    val name: String = "",
    val unsaved: Boolean = false,
    val onlyInMemory: Boolean = false,
    val replaced: Int = 0,
) {
    val isNew: Boolean
        get() = item?.version == 0

    val label: String
        get() = title.trim().ifEmpty { name }

    fun words(key: String): String =
        when {
            key == BODY -> body
            item == null -> label
            else -> title
        }

    val keepsFailing: Boolean
        get() = state is SaveState.Failed && (isNew || state.tries > 1 || !state.again)
}

private const val WAIT = 600L
private const val LONGEST = 5_000L
private const val FIRST_RETRY = 2_000L
private const val LAST_RETRY = 30_000L
private const val REBASES = 5
private const val SENT_KEPT = 50

const val TITLE = "title"
const val BODY = "body"
private const val PROPERTY = "properties."
private const val PLACE = PROPERTY + "read_to"
private val placeAndStatus = listOf(PLACE, PROPERTY + "status")
private val words = listOf(TITLE, BODY)

fun Edit.values(): Values = buildMap {
    title?.let { put(TITLE, JsonPrimitive(it)) }
    body?.let { put(BODY, JsonPrimitive(it)) }
    properties?.forEach { (key, value) -> put(PROPERTY + key, value) }
}

fun Values.asEdit(): Edit {
    val properties = filterKeys { it.startsWith(PROPERTY) }.mapKeys { (key, _) -> key.removePrefix(PROPERTY) }
    return Edit(text(TITLE), text(BODY), if (properties.isEmpty()) null else JsonObject(properties))
}

private fun Values.text(key: String) = (this[key] as? JsonPrimitive)?.contentOrNull

private fun plain(key: String, value: JsonElement?): JsonElement =
    when {
        value == null || value == JsonNull -> JsonNull
        value !is JsonPrimitive -> value
        key == TITLE -> JsonPrimitive(value.content.trim())
        !value.isString && value.booleanOrNull == false -> JsonNull
        else -> value
    }

private fun same(key: String, a: JsonElement?, b: JsonElement?) = plain(key, a) == plain(key, b)

private fun fingerprint(key: String, value: JsonElement?): String =
    MessageDigest.getInstance("SHA-256").digest(plain(key, value).toString().toByteArray()).take(8).joinToString("") { "%02x".format(it) }

private fun Entity.words() = mapOf<String, JsonElement>(TITLE to JsonPrimitive(title), BODY to JsonPrimitive(body.orEmpty()))

private fun Entity.stored(): Values {
    val properties = if (type == null) null else wire.encodeToJsonElement(EntitySerializer, this).jsonObject["properties"] as? JsonObject
    return words() + properties.orEmpty().mapKeys { (key, _) -> PROPERTY + key }
}

private fun unmade(id: String, type: EntityType, parent: String?): Entity =
    wire.decodeFromJsonElement(
        EntitySerializer,
        JsonObject(
            mapOf(
                "id" to JsonPrimitive(id),
                "type" to JsonPrimitive(type.value),
                "parent_id" to JsonPrimitive(parent),
                "version" to JsonPrimitive(0),
            )
        ),
    )

class Edits(
    val id: String,
    private val scope: CoroutineScope,
    private val server: EditServer,
    private val shelf: Shelf,
    private val clock: () -> Long = { System.nanoTime() / 1_000_000 },
    private val onSaved: (item: Entity, isNew: Boolean) -> Unit = { _, _ -> },
    private val onChange: () -> Unit = {},
) {
    private var state: SaveState = SaveState.Saved
    private var known: Entity? = null
    private var theirs: Values = emptyMap()
    private var version = 0
    private var base: Values = emptyMap()
    private var pending: Values = emptyMap()
    private var sending: Values = emptyMap()
    private var sent: Map<String, List<String>> = emptyMap()
    private var typed: Values = emptyMap()
    private var name = ""
    private var type: EntityType? = null
    private var running: Job? = null
    private var newer: Entity? = null
    private var hurry = false
    private var tries = 0
    private var timer: Job? = null
    private var firstEditAt: Long? = null
    private var kept = true
    private var drops = 0
    private var replaced = 0
    private var wanted = false

    private val _now = MutableStateFlow(Edited(id))
    val now: StateFlow<Edited> = _now.asStateFlow()

    val unsaved: Boolean
        get() = pending.isNotEmpty() || sending.isNotEmpty()

    val idle: Boolean
        get() = !unsaved && running == null

    val opened: Boolean
        get() = known != null

    fun mine(): Edit = (sending + pending).asEdit()

    fun begin(type: EntityType, change: Edit, parent: String? = null) {
        know(unmade(id, type, parent))
        edit(change, hold = true)
    }

    fun create() {
        if (known?.version != 0) return
        wanted = true
        if (unsaved || running != null) return
        pending = mapOf(TITLE to JsonPrimitive(textOf(TITLE)))
        keep()
        flush()
    }

    fun restore(draft: Draft) {
        name = draft.name
        type = draft.type
        pending = draft.mine
        base = draft.base
        sent = draft.sent
        version = draft.version
        wanted = draft.version == 0
        if (draft.version == 0 && draft.type != null) know(unmade(draft.id, draft.type, draft.parent))
        replaced++
        set(SaveState.Editing)
    }

    fun edit(change: Edit, hold: Boolean = false) {
        val values = change.values()
        typed = typed + values
        if (opened) base = values.keys.filter { it !in base }.associateWith(::theirsOf) + base
        pending = pending + values
        val upToDate = known.let { it != null && it.version >= version }
        if (upToDate && !(wanted && version == 0) && running == null && sent.isEmpty() && state !is SaveState.Conflict) {
            pending = pending.filterNot { (key, value) -> same(key, value, theirs[key]) }
        }
        keep()
        val now = state
        when {
            now is SaveState.Conflict || now == SaveState.Gone || now == SaveState.Saving -> return tell()
            !unsaved -> return settle()
            now is SaveState.Failed && now.again -> return tell()
        }
        set(SaveState.Editing)
        if (hold) return
        val first = firstEditAt ?: clock().also { firstEditAt = it }
        after(minOf(WAIT, first + LONGEST - clock()).coerceAtLeast(0))
    }

    fun seen(item: Entity) {
        if (known.let { it != null && item.version <= it.version }) return
        if (running != null) {
            if (newer.let { it == null || item.version > it.version }) newer = item
            return
        }
        meet(item)
    }

    fun flush(): Job {
        stopTimer()
        running?.let {
            hurry = true
            return it
        }
        if (!unsaved || state is SaveState.Conflict || state == SaveState.Gone) return CompletableDeferred(Unit)
        val done = CompletableDeferred<Unit>()
        running = done
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            try {
                send()
            } finally {
                running = null
                newer?.let {
                    newer = null
                    seen(it)
                }
                onChange()
                done.complete(Unit)
            }
        }
        return done
    }

    fun wake() {
        val now = state
        if (now !is SaveState.Failed || !now.again) return
        tries = 0
        flush()
    }

    fun keepMine(): Job {
        val now = state as? SaveState.Conflict ?: return CompletableDeferred(Unit)
        adopt(now.theirs)
        set(SaveState.Editing)
        return flush()
    }

    fun useTheirs(): Edit {
        val now = state as? SaveState.Conflict ?: return Edit()
        val dropped = mine()
        pending = emptyMap()
        adopt(now.theirs)
        typed = emptyMap()
        replaced++
        settle()
        return dropped
    }

    fun putBack(change: Edit) {
        edit(change)
        replaced++
        tell()
    }

    fun takeBack(key: String) {
        pending = pending - key
        typed = typed - key
        keep()
        if (!unsaved && running == null && state != SaveState.Saved) return settle()
        tell()
    }

    fun drop() {
        stopTimer()
        drops++
        wanted = false
        pending = emptyMap()
        sending = emptyMap()
        sent = emptyMap()
        base = emptyMap()
        typed = emptyMap()
        keep()
        set(SaveState.Saved)
    }

    private fun theirsOf(key: String): JsonElement = theirs[key] ?: JsonNull

    private fun value(key: String): JsonElement? {
        pending[key]?.let {
            return it
        }
        sending[key]?.let {
            return it
        }
        return typed[key]?.takeIf { opened && same(key, it, theirs[key]) } ?: theirs[key]
    }

    private fun textOf(key: String) = (value(key) as? JsonPrimitive)?.contentOrNull.orEmpty()

    private fun know(item: Entity) {
        known = item
        theirs = item.stored()
    }

    private fun keep() {
        if (!unsaved) {
            base = emptyMap()
            kept = true
            shelf.clear(id)
            return
        }
        val mine = sending + pending
        kept =
            shelf.put(
                Draft(
                    id = id,
                    mine = mine,
                    base = base.filterKeys { it in mine },
                    sent = sent,
                    type = known?.type ?: type,
                    parent = known?.parentId,
                    name = textOf(TITLE).trim().ifEmpty { name },
                    version = version,
                    at = System.currentTimeMillis(),
                )
            )
    }

    private suspend fun send() {
        var turn = 0
        while (true) {
            hurry = false
            firstEditAt = null
            set(SaveState.Saving)
            val change = pending
            val dropped = drops
            pending = emptyMap()
            sending = change
            try {
                val item = known
                if (item == null) {
                    val read = server.read(id)
                    if (drops == dropped) pending = change + pending
                    sending = emptyMap()
                    if (clashesWith(read)) return
                    buildOn(read)
                    if (!unsaved) return settle()
                    continue
                }
                val isNew = item.version == 0
                sent =
                    change.entries.fold(sent) { all, (key, value) ->
                        all + (key to (all[key].orEmpty() + fingerprint(key, value)).takeLast(SENT_KEPT))
                    }
                keep()
                val saved = server.save(id, change.asEdit(), version, item)
                val made = saved.words()
                val missed =
                    if (isNew && drops == dropped) change.filter { (key, value) -> key in words && !same(key, value, made[key]) }
                    else emptyMap()
                asShown {
                    know(saved)
                    sending = emptyMap()
                    pending = missed + pending
                }
                buildOn(saved)
                tries = 0
                onSaved(saved, isNew)
                if (!unsaved) return settle()
                if (hurry || missed.isNotEmpty()) continue
                set(SaveState.Editing)
                return after(WAIT)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (drops == dropped) pending = change + pending
                sending = emptyMap()
                if (!unsaved) return settle()
                val (failure, why) = server.explain(e)
                if (failure == Failure.Conflict) {
                    when (reread()) {
                        Met.Conflict -> return
                        Met.Saved -> return settle()
                        Met.Rebased -> if (++turn < REBASES) continue
                        Met.Unread -> {}
                    }
                }
                if (failure == Failure.Gone) {
                    keep()
                    return set(SaveState.Gone)
                }
                return fail(why, again = failure != Failure.Refused)
            }
        }
    }

    private enum class Met {
        Conflict,
        Saved,
        Rebased,
        Unread,
    }

    private suspend fun reread(): Met {
        val read =
            try {
                server.read(id)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                return Met.Unread
            }
        if (clashesWith(read)) return Met.Conflict
        buildOn(read)
        return if (unsaved) Met.Rebased else Met.Saved
    }

    private fun clashesWith(item: Entity): Boolean = asShown {
        know(item)
        clashes(item)
    }

    private fun clashes(item: Entity): Boolean {
        if (item.version < version) return false
        fun mayStillLand(key: String) = key in sent && item.version == version
        pending = pending.filterNot { (key, value) -> same(key, value, theirs[key]) && !mayStillLand(key) }
        fun mine(key: String) = sent[key]?.contains(fingerprint(key, theirs[key])) == true
        fun changedThere(key: String): Boolean {
            val was = base[key] ?: return version > 0 && item.version != version
            return !same(key, was, theirs[key])
        }
        fun knownToHaveChanged(key: String) = key in pending && key in base && changedThere(key) && !mine(key)
        if (PLACE in pending && placeAndStatus.any(::knownToHaveChanged)) pending = pending - placeAndStatus
        val clash = words.any { it in pending && changedThere(it) && !mine(it) }
        keep()
        if (clash) set(SaveState.Conflict(item))
        return clash
    }

    private fun meet(item: Entity) {
        if (!opened) name = item.title
        if (!clashesWith(item)) {
            if (item.version >= version) buildOn(item)
            if (!unsaved) {
                if (state != SaveState.Saved) settle()
            } else if (state is SaveState.Conflict || state == SaveState.Gone) {
                set(SaveState.Editing)
                after(WAIT)
            }
        }
        tell()
    }

    private fun <T> asShown(change: () -> T): T {
        val before = words.map(::textOf)
        val out = change()
        if (words.map(::textOf) != before) replaced++
        return out
    }

    private fun adopt(item: Entity) {
        asShown { know(item) }
        buildOn(item)
    }

    private fun buildOn(item: Entity) {
        if (item.version != version) sent = emptyMap()
        version = item.version
        base = pending.mapValues { (key, _) -> theirsOf(key) }
        keep()
    }

    private fun settle() {
        tries = 0
        stopTimer()
        set(SaveState.Saved)
    }

    private fun fail(why: String, again: Boolean) {
        tries++
        keep()
        set(SaveState.Failed(why, tries, again))
        if (again) after(minOf(LAST_RETRY, FIRST_RETRY shl minOf(tries - 1, 10)))
    }

    private fun after(ms: Long) {
        stopTimer()
        timer = scope.launch {
            delay(ms)
            timer = null
            flush()
        }
    }

    private fun stopTimer() {
        timer?.cancel()
        timer = null
    }

    private fun set(next: SaveState) {
        state = next
        tell()
    }

    private fun tell() {
        _now.value =
            Edited(
                id = id,
                state = state,
                item = known,
                kind = known?.type ?: type,
                title = textOf(TITLE),
                body = textOf(BODY),
                properties = (sending + pending).asEdit().properties ?: JsonObject(emptyMap()),
                name = name,
                unsaved = unsaved,
                onlyInMemory = unsaved && !kept,
                replaced = replaced,
            )
        onChange()
    }
}
