package app.arza.data

import android.content.Context
import androidx.core.content.edit
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

@Serializable
data class Edit(
    val title: String? = null,
    val body: String? = null,
    val properties: JsonObject? = null,
    val moveTo: String? = null,
    val clearParent: Boolean = false,
    val locked: Boolean? = null,
) {
    fun then(next: Edit) =
        Edit(
            title = next.title ?: title,
            body = next.body ?: body,
            properties = if (properties == null) next.properties else JsonObject(properties + next.properties.orEmpty()),
            moveTo = if (next.clearParent) null else next.moveTo ?: moveTo,
            clearParent = next.clearParent || (clearParent && next.moveTo == null),
            locked = next.locked ?: locked,
        )

    fun toChange(expectedVersion: Int) =
        EntityChange(
            title = title,
            body = body,
            properties = properties,
            moveTo = moveTo,
            clearParent = clearParent.takeIf { it },
            locked = locked,
            expectedVersion = expectedVersion,
        )

    fun alreadyIn(e: Entity): Boolean =
        (title == null || title == e.title) &&
            (body == null || body == e.body.orEmpty()) &&
            e.with(properties) == e &&
            (moveTo == null || moveTo == e.parentId) &&
            (!clearParent || e.parentId == null) &&
            (locked == null || locked == e.locked)
}

@Serializable data class Draft(val edit: Edit, val baseVersion: Int)

interface DraftStore {
    fun ids(): Set<String>

    fun get(id: String): Draft?

    fun put(id: String, draft: Draft)

    fun clear(id: String)
}

class PrefsDraftStore(context: Context) : DraftStore {
    private val prefs = context.getSharedPreferences("drafts", Context.MODE_PRIVATE)

    override fun ids(): Set<String> = prefs.all.keys.toSet()

    override fun get(id: String): Draft? = prefs.getString(id, null)?.let { runCatching { wire.decodeFromString<Draft>(it) }.getOrNull() }

    override fun put(id: String, draft: Draft) = prefs.edit { putString(id, wire.encodeToString(draft)) }

    override fun clear(id: String) = prefs.edit { remove(id) }

    fun clearAll() = prefs.edit { clear() }
}

sealed interface SyncState {
    data object Saved : SyncState

    data object Pending : SyncState

    data object Saving : SyncState

    data class Failed(val message: String) : SyncState

    data class Conflict(val theirs: Entity) : SyncState
}

class EntitySync(
    val id: String,
    private val store: DraftStore,
    private val send: suspend (edit: Edit, expectedVersion: Int) -> Entity,
    private val fetch: suspend () -> Entity,
) {
    private val lock = Mutex()
    private val _state = MutableStateFlow<SyncState>(SyncState.Saved)
    val state: StateFlow<SyncState> = _state.asStateFlow()
    private val _entity = MutableStateFlow<Entity?>(null)
    val entity: StateFlow<Entity?> = _entity.asStateFlow()

    var version: Int = 0
        private set

    var pending: Edit? = null
        private set

    val unsaved: Boolean
        get() = pending != null

    fun latest(): Edit? = pending ?: store.get(id)?.edit

    fun open(server: Entity) {
        if (_state.value == SyncState.Saving) return
        val found = pending?.let { Draft(it, version) } ?: store.get(id)
        val draft = found?.takeUnless { it.edit.alreadyIn(server) }
        if (found != null && draft == null) {
            pending = null
            store.clear(id)
        }
        when {
            draft == null -> {
                version = server.version
                _entity.value = server
                _state.value = SyncState.Saved
            }
            draft.baseVersion == server.version -> {
                version = server.version
                pending = draft.edit
                _entity.value = server
                if (_state.value !is SyncState.Saving) _state.value = SyncState.Pending
            }
            else -> {
                version = draft.baseVersion
                pending = draft.edit
                _entity.value = server
                _state.value = SyncState.Conflict(server)
            }
        }
    }

    fun edit(change: Edit) {
        pending = pending?.then(change) ?: change
        store.put(id, Draft(pending!!, version))
        if (_state.value !is SyncState.Conflict && _state.value != SyncState.Saving) _state.value = SyncState.Pending
    }

    suspend fun flush(): Boolean = lock.withLock {
        val changes = pending ?: return@withLock true
        if (_state.value is SyncState.Conflict) return@withLock false
        pending = null
        _state.value = SyncState.Saving
        try {
            val saved = send(changes, version)
            version = saved.version
            _entity.value = saved
            val next = pending
            if (next == null) {
                store.clear(id)
                _state.value = SyncState.Saved
            } else {
                store.put(id, Draft(next, version))
                _state.value = SyncState.Pending
            }
            true
        } catch (t: Throwable) {
            pending = pending?.let { changes.then(it) } ?: changes
            if (t is CancellationException) {
                _state.value = SyncState.Pending
                throw t
            }
            _state.value =
                if (t is ApiException && t.isConflict) {
                    runCatching { SyncState.Conflict(fetch()) }.getOrElse { SyncState.Failed(t.userMessage()) }
                } else {
                    SyncState.Failed(t.userMessage())
                }
            false
        }
    }

    fun adopt(server: Entity) {
        version = server.version
        _entity.value = server
        pending?.let { store.put(id, Draft(it, version)) }
    }

    fun useTheirs(theirs: Entity) {
        pending = null
        version = theirs.version
        _entity.value = theirs
        store.clear(id)
        _state.value = SyncState.Saved
    }

    suspend fun keepMine(theirs: Entity): Boolean {
        version = theirs.version
        _entity.value = theirs
        pending?.let { store.put(id, Draft(it, version)) }
        _state.value = SyncState.Pending
        return flush()
    }
}
