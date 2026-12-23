package app.arza.upload

import android.content.Context
import android.net.Uri
import app.arza.data.Account
import app.arza.data.Api
import app.arza.data.EntityType
import app.arza.data.FileKind
import app.arza.data.Kept
import app.arza.data.NewFileFolder
import app.arza.data.Unreadable
import app.arza.data.maySucceedLater
import app.arza.data.newId
import app.arza.data.userMessage
import java.io.File
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale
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
    Reading,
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
    val note: String? = null,
    val title: String = "",
    val picture: Boolean = false,
    val aside: Boolean = false,
    val toMusic: Boolean = false,
) {
    val arrived: Boolean
        get() = step == Step.Done || step == Step.Known

    val open: Boolean
        get() = step == Step.Reading || step == Step.Waiting || step == Step.Sending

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

private const val OF_NOTES = "From notes"
private val nameless = Regex("""^(image|file)(\.\w+)?$""", RegexOption.IGNORE_CASE)
private val pastedAt = DateTimeFormatter.ofPattern("yyyy-MM-dd HH.mm.ss", Locale.ROOT)

fun attachedName(name: String, now: LocalDateTime = LocalDateTime.now()): String {
    if (!nameless.matches(name)) return name
    val ending = name.substringAfterLast('.', "png")
    return "Pasted ${now.format(pastedAt)}.$ending"
}

private suspend fun Api.folderOfNotes(): String {
    val top = listEntities(type = listOf(EntityType.FileFolder), rootOnly = true, limit = 500).firstOrNull { it.title == OF_NOTES }
    return (top ?: createEntity(NewFileFolder(title = OF_NOTES))).id
}

class Uploads(private val context: Context, private val api: Api, private val account: Account, private val scope: CoroutineScope) {
    private val dir = File(context.filesDir, "uploads")
    private val kept = Kept(File(dir, "list"), Upload.serializer())
    private val sources = Sources(context, File(dir, "copies"))
    private val sender = Sender(ApiUploads(api)) { file, from -> sources.open(file.source, from) }
    private val _now = MutableStateFlow(UploadsNow())
    val now: StateFlow<UploadsNow> = _now.asStateFlow()
    private val running = Mutex()
    private val folderOfNotes = Mutex()
    private var sending: Job? = null

    fun start() {
        val left = kept.all().values.sortedBy { it.at }.map { if (it.step == Step.Sending) it.copy(step = Step.Waiting) else it }
        _now.value = UploadsNow(left)
        wake()
    }

    fun wake() {
        if (_now.value.items.any { it.step == Step.Waiting }) UploadWorker.start(context, after = running.isLocked)
    }

    fun add(uris: List<Uri>, toPhotos: Boolean = false, toMusic: Boolean = false, folder: String? = null) {
        if (uris.isEmpty()) return
        if (!_now.value.active) clear()
        _now.update { it.copy(reading = it.reading + 1) }
        scope.launch {
            try {
                account.run { withContext(Dispatchers.IO) { uris.forEach { put(read(it, toPhotos, folder).copy(toMusic = toMusic)) } } }
            } finally {
                _now.update { it.copy(reading = it.reading - 1) }
            }
            wake()
        }
    }

    fun attach(uris: List<Uri>, note: String) {
        scope.launch {
            account.run {
                withContext(Dispatchers.IO) {
                    val from = System.currentTimeMillis()
                    val picked = uris.mapIndexed { n, uri ->
                        val name = attachedName(sources.look(uri).name)
                        uri to Upload(newId(), Sending("", name, "", 0), toPhotos = false, Step.Reading, at = from + n, note = note)
                    }
                    picked.forEach { (_, item) -> show(item) }
                    for ((uri, item) in picked) picked(item, read(uri, toPhotos = false, folder = null, item.id))
                }
            }
            wake()
        }
    }

    private fun picked(item: Upload, read: Upload) {
        val whole = read.copy(file = read.file.copy(name = item.file.name), at = item.at, note = item.note)
        val now = _now.value.items.firstOrNull { it.id == item.id } ?: return letGo(whole)
        put(if (now.step == Step.Stopped && !whole.left) whole.copy(step = Step.Stopped) else whole)
    }

    fun retry() = _now.value.items.filter { it.left && !it.aside }.forEach { retry(it.id) }

    fun retry(id: String) {
        val item = _now.value.items.firstOrNull { it.id == id && it.left } ?: return
        if (item.file.source.isEmpty()) return show(item.copy(step = Step.Reading))
        put(item.copy(step = Step.Waiting, why = "", aside = false))
        wake()
    }

    fun drop(id: String) {
        val item = _now.value.items.firstOrNull { it.id == id } ?: return
        kept.remove(id)
        letGo(item)
        _now.update { it.copy(items = it.items - item, sent = it.sent - id) }
        val unfinished = item.file.upload?.takeUnless { item.arrived } ?: return
        scope.launch { runCatching { api.abortUpload(unfinished) } }
    }

    fun stop() {
        val (reading, others) = _now.value.items.filter { it.open }.partition { it.step == Step.Reading }
        reading.forEach { show(it.copy(step = Step.Stopped)) }
        others.forEach { put(it.copy(step = Step.Stopped)) }
        sending?.cancel()
    }

    fun clear() {
        val now = _now.value
        if (now.active) return
        val (ofNotes, over) = now.items.partition { it.note != null }
        ofNotes.filterNot { it.aside }.forEach { put(it.copy(aside = true)) }
        over.forEach { kept.remove(it.id) }
        over.forEach { letGo(it) }
        val unfinished = over.mapNotNull { item -> item.file.upload?.takeIf { item.left } }
        scope.launch { unfinished.forEach { runCatching { api.abortUpload(it) } } }
        _now.update { it.copy(items = it.items - over.toSet(), sent = emptyMap()) }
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

    private suspend fun folderFor(item: Upload): String? =
        when {
            item.toPhotos -> api.listPhotos(limit = 1).rootId
            item.toMusic -> api.getMusic().folderId
            item.note != null -> folderOfNotes.withLock { api.folderOfNotes() }
            else -> null
        }

    private suspend fun send(item: Upload) {
        var now = item
        try {
            if (now.file.folder == null) now = now.copy(file = now.file.copy(folder = folderFor(now)))
            val made =
                sender.send(
                    now.file,
                    keep = {
                        now = now.copy(file = it)
                        if (_now.value.items.any { on -> on.id == now.id && on.step == Step.Sending }) put(now)
                    },
                    progress = { sent -> _now.update { it.copy(sent = it.sent + (now.id to sent)) } },
                )
            put(
                now.copy(
                    step = if (made.duplicate) Step.Known else Step.Done,
                    made = made.entity.id,
                    title = made.entity.title,
                    picture = made.entity.metadata.kind == FileKind.Image,
                )
            )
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

    private suspend fun read(uri: Uri, toPhotos: Boolean, folder: String?, id: String = newId()): Upload {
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
        show(item)
    }

    private fun show(item: Upload) {
        _now.update { now ->
            val known = now.items.any { it.id == item.id }
            now.copy(items = if (known) now.items.map { if (it.id == item.id) item else it } else now.items + item)
        }
    }
}
