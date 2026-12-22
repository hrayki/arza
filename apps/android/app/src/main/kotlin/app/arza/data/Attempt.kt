package app.arza.data

import kotlin.coroutines.cancellation.CancellationException

inline fun <T> attempt(work: () -> T): Result<T> = runCatching(work).onFailure { if (it is CancellationException) throw it }
