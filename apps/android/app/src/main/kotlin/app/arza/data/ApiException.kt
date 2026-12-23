package app.arza.data

import android.system.ErrnoException
import android.system.OsConstants
import java.io.IOException
import java.io.InterruptedIOException
import kotlinx.serialization.SerializationException

class ApiException(val code: Int, val body: String) : IOException(ApiErrors.message(code, body)) {
    val isConflict: Boolean
        get() = code == 409

    val isPassing: Boolean
        get() = code >= 500 || code == 408 || code == 429
}

class Unreadable(message: String, cause: Throwable? = null) : IOException(message, cause)

class TooSlow : InterruptedIOException("The server took too long to answer")

val Throwable.isGone: Boolean
    get() = this is ApiException && code == 404

val Throwable.maySucceedLater: Boolean
    get() =
        when (this) {
            is Unreadable -> false
            is ApiException -> isPassing || code == 401
            else -> this is IOException
        }

val Throwable.phoneIsFull: Boolean
    get() = generateSequence(this) { it.cause }.any { it is ErrnoException && it.errno == OsConstants.ENOSPC }

fun Throwable.userMessage(): String =
    when (this) {
        is ApiException,
        is SignedOut,
        is Unreadable -> message.orEmpty()
        is SerializationException -> "The server sent an answer this app doesn't understand"
        is InterruptedIOException -> "The server took too long to answer"
        is IOException ->
            if (phoneIsFull) "This phone is full"
            else if (Connection.online.value) "The server can't be reached" else "There's no connection"
        else -> message?.takeIf { it.isNotBlank() } ?: "Something went wrong"
    }
