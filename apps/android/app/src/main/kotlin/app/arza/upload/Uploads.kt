package app.arza.upload

import android.content.Context
import android.net.Uri
import app.arza.data.Account
import app.arza.data.Api
import app.arza.data.Kept
import app.arza.data.Unreadable
import app.arza.data.newId
import app.arza.data.userMessage
import java.io.File
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable

private const val AT_ONCE = 2

@Serializable
enum class Step {
    Waiting,
    Sending,
    Done,
    Known,
    Failed,
    Stopped,
}

@Serializable
data class Upload(
    val id: String,
    val file: Sending,
    val toPhotos: Boolean,
    val step: Step = Step.Waiting,
    val why: String = "",
    val made: String? = null,
    val at: Long = 0,
) {
    val open: Boolean
        get() = step == Step.Waiting || step == Step.Sending

    val left: Boolean
        get() = step == Step.Failed || step == Step.Stopped
}

data class UploadsNow(
    val items: List<Upload> = emptyList(),
    val sent: Map<String, Long> = emptyMap(),
    val reading: Int = 0,
    val arrived: Int = 0,
) {
    val active: Boolean
        get() = reading > 0 || items.any { it.open }

    fun sentOf(item: Upload): Long =
        when (item.step) {
            Step.Done,
            Step.Known -> item.file.size
            else -> sent[item.id] ?: item.file.sent
        }
}

class Uploads(private val context: Context, private val api: Api, private val account: Account, private val scope: CoroutineScope) {
    private val dir = File(context.filesDir, "uploads")
    private val kept = Kept(File(dir, "list"), Upload.serializer())
    private val sources = Sources(context, File(dir, "copies"))
    private val sender = Sender(ApiUploads(api)) { file, from -> sources.open(file.source, from) }
    private val _now = MutableStateFlow(UploadsNow())
    val now: StateFlow<UploadsNow> = _now.asStateFlow()
    private val running = Mutex()
    private var sending: Job? = null

    fun start() {
        val left = kept.all().values.sortedBy { it.at }.map { if (it.step == Step.Sending) it.copy(step = Step.Waiting) else it }
        _now.value = UploadsNow(left)
        wake()
    }

    fun wake() {
        if (_now.value.items.any { it.step == Step.Waiting }) UploadWorker.start(context, after = running.isLocked)
    }

    fun add(uris: List<Uri>, toPhotos: Boolean, folder: String? = null) {
        if (uris.isEmpty()) return
        if (!_now.value.active) clear()
        _now.update { it.copy(reading = it.reading + 1) }
        scope.launch {
            try {
                account.run { withContext(Dispatchers.IO) { uris.forEach { put(read(it, toPhotos, folder)) } } }
            } finally {
                _now.update { it.copy(reading = it.reading - 1) }
            }
            wake()
        }
    }

    fun retry() {
        _now.value.items.filter { it.left }.forEach { put(it.copy(step = Step.Waiting, why = "")) }
        wake()
    }

    fun stop() {
        _now.value.items.filter { it.open }.forEach { put(it.copy(step = Step.Stopped)) }
        sending?.cancel()
    }

    fun clear() {
        val now = _now.value
        if (now.active) return
        now.items.forEach { kept.remove(it.id) }
        now.items.forEach { letGo(it) }
        val unfinished = now.items.mapNotNull { item -> item.file.upload?.takeIf { item.left } }
        scope.launch { unfinished.forEach { runCatching { api.abortUpload(it) } } }
        _now.update { it.copy(items = emptyList(), sent = emptyMap()) }
    }

    fun forget() {
        UploadWorker.cancel(context)
        kept.erase()
        sources.erase()
        _now.value = UploadsNow()
    }

    suspend fun sendAll(): Boolean = running.withLock {
        try {
            account.run {
                coroutineScope {
                    sending = coroutineContext[Job]
                    repeat(AT_ONCE) { launch(Dispatchers.IO) { while (true) send(next() ?: break) } }
                }
            }
        } catch (e: CancellationException) {
            if (sending?.isCancelled != true) throw e
        } finally {
            sending = null
            _now.value.items.filter { it.step == Step.Sending }.forEach { put(it.copy(step = Step.Waiting)) }
        }
        _now.value.items.none { it.step == Step.Waiting }
    }

    private fun next(): Upload? =
        synchronized(this) {
            val item = _now.value.items.firstOrNull { it.step == Step.Waiting } ?: return null
            item.copy(step = Step.Sending, why = "").also(::put)
        }

    private suspend fun send(item: Upload) {
        var now = item
        try {
            if (now.toPhotos && now.file.folder == null) {
                now = now.copy(file = now.file.copy(folder = api.listPhotos(limit = 1).rootId))
            }
            val made =
                sender.send(
                    now.file,
                    keep = {
                        now = now.copy(file = it)
                        if (_now.value.items.any { on -> on.id == now.id && on.step == Step.Sending }) put(now)
                    },
                    progress = { sent -> _now.update { it.copy(sent = it.sent + (now.id to sent)) } },
                )
            put(now.copy(step = if (made.duplicate) Step.Known else Step.Done, made = made.entity.id))
            _now.update { it.copy(arrived = it.arrived + 1) }
            sources.letGo(now.file.source)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (e.maySucceedLater) {
                put(now.copy(step = Step.Waiting, why = e.userMessage()))
                throw e
            }
            put(now.copy(step = Step.Failed, why = e.userMessage()))
        }
    }

    private suspend fun read(uri: Uri, toPhotos: Boolean, folder: String?): Upload {
        val id = newId()
        val found = sources.look(uri)
        fun upload(source: String, size: Long) =
            Upload(id, Sending(source, found.name, found.mime, size, folder), toPhotos, at = System.currentTimeMillis())
        val stays = sources.hold(uri)
        val size = found.size
        if (size != null && (stays || !sources.hasRoomFor(size))) return upload(uri.toString(), size)
        return try {
            val copy = sources.copy(uri, id)
            upload(copy.path, copy.length())
        } catch (e: Unreadable) {
            upload(uri.toString(), size ?: 0).copy(step = Step.Failed, why = e.userMessage())
        }
    }

    private fun letGo(item: Upload) = sources.letGo(item.file.source)

    private fun put(item: Upload) {
        kept.put(item.id, item)
        _now.update { now ->
            val known = now.items.any { it.id == item.id }
            now.copy(items = if (known) now.items.map { if (it.id == item.id) item else it } else now.items + item)
        }
    }
}
