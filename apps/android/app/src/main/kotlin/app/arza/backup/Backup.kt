package app.arza.backup

import android.content.Context
import androidx.core.content.edit
import app.arza.data.Account
import app.arza.data.Api
import app.arza.data.ApiException
import app.arza.data.EntityType
import app.arza.data.FileEntity
import app.arza.data.FileKind
import app.arza.data.Kept
import app.arza.data.userMessage
import app.arza.upload.ApiUploads
import app.arza.upload.Sender
import app.arza.upload.Sending
import app.arza.upload.Sources
import app.arza.upload.maySucceedLater
import java.io.File
import java.time.OffsetDateTime
import java.util.concurrent.ConcurrentLinkedQueue
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

data class BackupNow(
    val on: Boolean = false,
    val wifiOnly: Boolean = true,
    val access: Access = Access.None,
    val running: Boolean = false,
    val comparing: Boolean = false,
    val backedUp: Int = 0,
    val waiting: Int = 0,
    val failed: List<NotBackedUp> = emptyList(),
    val sending: Map<String, Float> = emptyMap(),
    val stoppedWhy: String = "",
    val finishedAt: Long = 0,
)

private const val PREFS = "photo_backup"
private const val COMPARED = "compared"
private const val AT_ONCE = 2
private const val PAGE = 500

class Backup(private val context: Context, private val api: Api, private val account: Account) {
    private val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
    private val dir = File(context.filesDir, "backup")
    private val roll = CameraRoll(context)
    private val partly = Kept(File(dir, "partly"), Sending.serializer())
    private val refused = Kept(File(dir, "failed"), NotBackedUp.serializer())
    private val sources = Sources(context, File(dir, "copies"))
    private val sender = Sender(ApiUploads(api)) { file, from -> sources.open(file.source, from) }
    private var ledger = Ledger(File(dir, "done.txt"))
    private val running = Mutex()

    private val _now =
        MutableStateFlow(
            BackupNow(
                on = prefs.getBoolean("enabled", false),
                wifiOnly = prefs.getBoolean("wifi_only", true),
                access = roll.access,
                failed = refused.all().values.toList(),
                finishedAt = prefs.getLong("finished_at", 0),
            )
        )
    val now: StateFlow<BackupNow> = _now.asStateFlow()

    fun start() {
        if (_now.value.on) BackupWorker.schedule(context, _now.value.wifiOnly)
    }

    fun wake() {
        if (_now.value.stoppedWhy.isNotEmpty()) start()
    }

    fun turn(on: Boolean) {
        prefs.edit { putBoolean("enabled", on) }
        _now.update { it.copy(on = on, access = roll.access, stoppedWhy = "") }
        if (on) start() else BackupWorker.cancel(context)
    }

    fun onlyOnWifi(only: Boolean) {
        prefs.edit { putBoolean("wifi_only", only) }
        _now.update { it.copy(wifiOnly = only) }
        BackupWorker.cancel(context)
        start()
    }

    fun retry() {
        _now.value.failed.forEach { refused.remove(keyOf(it.mark)) }
        _now.update { it.copy(failed = emptyList(), waiting = it.waiting + it.failed.size, stoppedWhy = "") }
        start()
    }

    fun forget(keepChoice: Boolean) {
        BackupWorker.cancel(context)
        partly.erase()
        refused.erase()
        dir.deleteRecursively()
        val (on, wifiOnly) = _now.value
        prefs.edit {
            clear()
            if (keepChoice) putBoolean("enabled", on).putBoolean("wifi_only", wifiOnly)
        }
        ledger = Ledger(File(dir, "done.txt"))
        _now.value = if (keepChoice) BackupNow(on = on, wifiOnly = wifiOnly, access = roll.access) else BackupNow(access = roll.access)
    }

    suspend fun look() {
        withContext(Dispatchers.IO) { count(items()) }
    }

    suspend fun run() = running.withLock {
        try {
            if (!_now.value.on) return@withLock
            _now.update { it.copy(running = true, stoppedWhy = "") }
            account.run { withContext(Dispatchers.IO) { sendEverything() } }
            val at = System.currentTimeMillis()
            prefs.edit { putLong("finished_at", at) }
            _now.update { it.copy(finishedAt = at) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _now.update { it.copy(stoppedWhy = e.userMessage()) }
            throw e
        } finally {
            _now.update { it.copy(running = false, comparing = false, sending = emptyMap()) }
        }
    }

    private fun items() = if (roll.access == Access.None) emptyList() else roll.items()

    private fun count(items: List<CameraItem>) {
        val done = ledger.done
        val failed = _now.value.failed.filter { no -> items.any { it.mark == no.mark } }
        val backedUp = items.count { it.mark in done }
        _now.update { it.copy(access = roll.access, backedUp = backedUp, waiting = items.size - backedUp - failed.size, failed = failed) }
    }

    private suspend fun sendEverything() {
        takeOverOldList()
        tryUnreadableAgain()
        val access = roll.access
        if (prefs.getString(COMPARED, null) != access.name) {
            compare()
            prefs.edit { putString(COMPARED, access.name) }
        }
        val folder = api.listPhotos(limit = 1).rootId
        while (true) {
            val items = items()
            count(items)
            val left = ConcurrentLinkedQueue(stillToSend(items, ledger.done, _now.value.failed.mapTo(hashSetOf()) { it.mark }))
            if (left.isEmpty()) return
            coroutineScope { repeat(AT_ONCE) { launch { while (true) send(left.poll() ?: break, folder) } } }
        }
    }

    private suspend fun send(item: CameraItem, folder: String) {
        val key = keyOf(item.mark)
        val fresh = Sending(item.uri, item.name, item.mime, item.size, folder)
        val started = partly.all()[key]?.takeIf { it.copy(upload = null, partSize = 0, partsSent = 0) == fresh }
        try {
            sender.send(
                started ?: fresh,
                keep = { partly.put(key, it) },
                progress = { sent -> _now.update { it.copy(sending = it.sending + (item.name to sent.toFloat() / item.size)) } },
            )
            ledger.add(listOf(item.mark))
            _now.update { it.copy(backedUp = it.backedUp + 1, waiting = (it.waiting - 1).coerceAtLeast(0)) }
            partly.remove(key)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (e.maySucceedLater) throw e
            val no = NotBackedUp(item.mark, item.uri, item.name, e.userMessage(), refused = e is ApiException)
            refused.put(key, no)
            _now.update { it.copy(failed = it.failed + no, waiting = (it.waiting - 1).coerceAtLeast(0)) }
        } finally {
            _now.update { it.copy(sending = it.sending - item.name) }
        }
    }

    private fun takeOverOldList() {
        val old = prefs.getStringSet("uploaded", null) ?: return
        ledger.add(items().filter { it.id.toString() in old }.map { it.mark })
        prefs.edit { listOf("uploaded", "skipped", "last_run", "last_msg").forEach(::remove) }
    }

    private fun tryUnreadableAgain() {
        val (keep, again) = _now.value.failed.partition { it.refused }
        again.forEach { refused.remove(keyOf(it.mark)) }
        _now.update { it.copy(failed = keep) }
    }

    private suspend fun compare() {
        _now.update { it.copy(comparing = true) }
        val library = mutableListOf<OnServer>()
        for (kind in listOf(FileKind.Image, FileKind.Video)) {
            var from = 0
            do {
                val page = api.listFiles(kind = kind, limit = PAGE, offset = from)
                page.files.mapTo(library, ::onServer)
                from += page.files.size
            } while (page.files.isNotEmpty() && from < page.total)
        }
        var from = 0
        do {
            val page = api.listTrash(type = listOf(EntityType.File), limit = PAGE, offset = from)
            page.filterIsInstance<FileEntity>().mapTo(library, ::onServer)
            from += page.size
        } while (page.isNotEmpty())
        ledger.add(alreadyThere(items(), library).map { it.mark })
        _now.update { it.copy(comparing = false) }
    }

    private fun onServer(file: FileEntity): OnServer {
        val taken = file.metadata.takenAt?.let { runCatching { OffsetDateTime.parse(it).toInstant().toEpochMilli() }.getOrNull() }
        return OnServer(file.metadata.originalName ?: file.title, file.metadata.size, taken)
    }

    private fun keyOf(mark: String) = "%016x".format(mark.fold(1125899906842597L) { sum, letter -> 31 * sum + letter.code })
}
