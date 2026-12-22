package app.arza.data

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

private const val PATIENCE = 30_000L
private const val SLOWEST = 20

class SignedOut : IOException("You're signed out")

class Editing(
    private val scope: CoroutineScope,
    private val api: Api,
    private val drafts: Kept<Draft>,
    private val onSaved: (Entity, List<LivePart>) -> Unit,
    private val signedIn: () -> Boolean,
) : EditServer, Shelf {
    private val open = linkedMapOf<String, Edits>()
    private val watched = mutableMapOf<String, Int>()
    private val _waiting = MutableStateFlow<List<Edited>>(emptyList())
    val waiting: StateFlow<List<Edited>> = _waiting.asStateFlow()
    private val _unsaved = MutableStateFlow<List<Edited>>(emptyList())
    val unsaved: StateFlow<List<Edited>> = _unsaved.asStateFlow()

    fun start() {
        for (draft in drafts.all().values.sortedBy { it.at }) of(draft.id).restore(draft)
        sendAll()
    }

    fun of(id: String): Edits = open.getOrPut(id) { Edits(id, scope, this, this, onChange = ::tell) }

    fun watch(id: String): Edits {
        watched[id] = (watched[id] ?: 0) + 1
        return of(id).also { tell() }
    }

    fun unwatch(id: String) {
        val left = (watched[id] ?: 1) - 1
        if (left > 0) watched[id] = left else watched.remove(id)
        open[id]?.flush()
        tell()
    }

    suspend fun create(item: NewEntity): Entity? {
        val id = item.id ?: newId()
        val type = item.type ?: return null
        val properties = (wire.encodeToJsonElement(NewEntitySerializer, item) as JsonObject)["properties"] as? JsonObject
        val edits = of(id)
        edits.begin(type, Edit(item.title, item.body, properties), item.parentId)
        edits.flush()
        val done = edits.now.first { !it.unsaved }
        return done.item?.takeIf { it.version > 0 }
    }

    suspend fun saveFirst(id: String) {
        open[id]?.flush()?.join()
    }

    fun seen(item: Entity) {
        open[item.id]?.seen(item)
    }

    fun letGoOf(id: String) {
        open[id]?.drop()
    }

    fun wake() = open.values.toList().forEach { it.wake() }

    fun sendAll() {
        if (signedIn()) open.values.filter { it.unsaved }.forEach { it.flush() }
    }

    suspend fun saveEverything(within: Long): List<Edited> {
        withTimeoutOrNull(within) { open.values.filter { it.unsaved }.map { it.flush() }.joinAll() }
        return unsaved.value
    }

    fun dropEverything() {
        open.values.toList().forEach { it.drop() }
        open.keys.retainAll(watched.keys)
        tell()
    }

    private fun tell() {
        open.values.removeAll { it.idle && it.id !in watched }
        val all = open.values.map { it.now.value }
        _unsaved.value = all.filter { it.unsaved }
        _waiting.value = all.filter {
            it.unsaved && it.id !in watched && (it.state is SaveState.Conflict || it.state == SaveState.Gone || it.keepsFailing)
        }
    }

    override fun put(draft: Draft): Boolean = drafts.put(draft.id, draft)

    override fun clear(id: String) = drafts.remove(id)

    override suspend fun read(id: String): Entity {
        if (!signedIn()) throw SignedOut()
        return within(PATIENCE) { api.getItem(id) }
    }

    override suspend fun save(id: String, change: Edit, version: Int, item: Entity): Entity {
        if (!signedIn()) throw SignedOut()
        val size = change.body.orEmpty().length + change.title.orEmpty().length
        val saved =
            within(PATIENCE + size / SLOWEST) {
                if (version == 0) api.createEntity(made(id, change, item))
                else
                    api.updateEntity(
                        id,
                        EntityChange(change.body, title = change.title, properties = change.properties, expectedVersion = version),
                    )
            }
        val parts =
            listOfNotNull(
                LivePart.Title.takeIf { change.title != null },
                LivePart.Body.takeIf { change.body != null },
                LivePart.Properties.takeIf { change.properties != null },
            )
        onSaved(saved, parts.takeIf { version != 0 }.orEmpty())
        return saved
    }

    override fun explain(error: Exception): Trouble =
        Trouble(
            when {
                error is SignedOut -> Failure.Refused
                error !is ApiException -> Failure.Passing
                error.isConflict -> Failure.Conflict
                error.code == 404 || error.code == 410 -> Failure.Gone
                error.isPassing -> Failure.Passing
                else -> Failure.Refused
            },
            error.userMessage(),
        )

    private suspend fun <T : Any> within(ms: Long, ask: suspend () -> T): T = withTimeoutOrNull(ms) { ask() } ?: throw TooSlow()

    private fun made(id: String, change: Edit, item: Entity): NewEntity {
        val fields = buildMap {
            put("type", JsonPrimitive(item.type?.value))
            put("id", JsonPrimitive(id))
            put("title", JsonPrimitive(change.title.orEmpty()))
            change.body?.let { put("body", JsonPrimitive(it)) }
            change.properties?.let { put("properties", it) }
            item.parentId?.let { put("parent_id", JsonPrimitive(it)) }
        }
        return wire.decodeFromJsonElement(NewEntitySerializer, JsonObject(fields))
    }
}
