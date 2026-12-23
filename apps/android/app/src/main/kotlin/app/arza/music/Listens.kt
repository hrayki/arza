package app.arza.music

import android.content.Context
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.WorkerParameters
import app.arza.arza
import app.arza.data.Account
import app.arza.data.Kept
import app.arza.data.RecordListenRequest
import app.arza.data.attempt
import app.arza.data.maySucceedLater
import app.arza.data.newId
import app.arza.data.whenOnline
import app.arza.ui.finish
import app.arza.ui.play
import app.arza.ui.remove
import java.io.File
import java.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

class Listens(
    dir: File,
    private val account: Account,
    private val scope: CoroutineScope,
    private val onLeft: () -> Unit,
    private val record: suspend (RecordListenRequest) -> Unit,
) {
    private val kept = Kept(dir, RecordListenRequest.serializer())
    private val turn = Mutex()

    fun played(track: String, seconds: Double) {
        val play = RecordListenRequest(trackId = track, durationS = seconds, id = newId(), playedAt = Instant.now().toString())
        kept.put(play.id.orEmpty(), play)
        send(play)
    }

    fun wake() = send(null)

    private fun send(latest: RecordListenRequest?) {
        scope.launch { if (!sendAll(latest)) onLeft() }
    }

    suspend fun sendAll(latest: RecordListenRequest? = null): Boolean = turn.withLock {
        val left =
            withContext(Dispatchers.IO) {
                kept.finish()
                kept.all() + listOfNotNull(latest).associateBy { it.id.orEmpty() }
            }
        for ((id, play) in left.toSortedMap()) {
            val why = attempt { account.run { record(play) } }.exceptionOrNull()
            if (why?.maySucceedLater == true) return false
            kept.remove(id)
        }
        true
    }

    fun erase() = kept.erase()
}

class SendListens(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext.arza
        if (!app.session.state.value.signedIn) return Result.success()
        return try {
            if (app.music.listens.sendAll()) Result.success() else Result.retry()
        } catch (e: CancellationException) {
            if (isStopped) throw e
            Result.success()
        }
    }

    companion object {
        fun start(context: Context) = whenOnline<SendListens>(context, "listens", ExistingWorkPolicy.KEEP)
    }
}
