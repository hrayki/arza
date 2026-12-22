package app.arza.upload

import app.arza.data.ApiException
import app.arza.data.Unreadable
import app.arza.data.Uploaded
import java.io.IOException
import java.io.InputStream
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.delay
import kotlinx.serialization.Serializable

@Serializable
data class Sending(
    val source: String,
    val name: String,
    val mime: String,
    val size: Long,
    val folder: String? = null,
    val upload: String? = null,
    val partSize: Long = 0,
    val partsSent: Int = 0,
) {
    val sent: Long
        get() = minOf(partsSent * partSize, size)
}

interface UploadServer {
    suspend fun start(file: Sending): Sending

    suspend fun part(file: Sending, number: Int, size: Long, open: () -> InputStream, progress: (Long) -> Unit)

    suspend fun finish(file: Sending): Uploaded
}

private const val TRIES = 6
private const val FIRST_WAIT = 1_000L

class Sender(private val server: UploadServer, private val open: (file: Sending, from: Long) -> InputStream) {
    suspend fun send(file: Sending, keep: (Sending) -> Unit, progress: (Long) -> Unit): Uploaded {
        var now = file
        var startedAgain = false
        while (true) {
            try {
                if (now.upload == null) {
                    now = again { server.start(now) }
                    keep(now)
                }
                while (now.sent < now.size) {
                    progress(now.sent)
                    val at = now
                    val from = at.sent
                    val size = minOf(at.partSize, at.size - from)
                    again { server.part(at, at.partsSent + 1, size, { open(at, from) }) { progress(from + it) } }
                    now = at.copy(partsSent = at.partsSent + 1)
                    keep(now)
                }
                progress(now.size)
                return again { server.finish(now) }
            } catch (e: ApiException) {
                if (now.upload == null || startedAgain || e.code !in forgotten) throw e
                startedAgain = true
                now = now.copy(upload = null, partsSent = 0)
                keep(now)
            }
        }
    }

    private suspend fun <T> again(ask: suspend () -> T): T {
        for (n in 0 until TRIES - 1) {
            try {
                return ask()
            } catch (e: CancellationException) {
                throw e
            } catch (e: IOException) {
                if (e is Unreadable || (e is ApiException && !e.isPassing)) throw e
            }
            delay(FIRST_WAIT shl n)
        }
        return ask()
    }

    private companion object {
        val forgotten = setOf(404, 410, 422)
    }
}

val Throwable.maySucceedLater: Boolean
    get() =
        when (this) {
            is Unreadable -> false
            is ApiException -> isPassing || code == 401
            else -> this is IOException
        }
