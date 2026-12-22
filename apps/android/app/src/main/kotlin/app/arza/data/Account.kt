package app.arza.data

import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.currentCoroutineContext

class Account {
    private var session: Job = SupervisorJob().apply { cancel() }

    fun begin() {
        if (!session.isActive) session = SupervisorJob()
    }

    suspend fun end() = session.cancelAndJoin()

    suspend fun <T> run(work: suspend () -> T): T {
        val running = CoroutineScope(currentCoroutineContext().minusKey(Job) + session).async { work() }
        try {
            return running.await()
        } catch (e: CancellationException) {
            running.cancel()
            throw e
        }
    }
}
