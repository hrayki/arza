package app.arza.data

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequest
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.arza
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private const val WORK = "unsaved-words"
private const val PATIENCE = 60_000L
private const val LONGER_EACH_TIME = 30L

fun OneTimeWorkRequest.Builder.patient() = setBackoffCriteria(BackoffPolicy.LINEAR, LONGER_EACH_TIME, TimeUnit.SECONDS)

inline fun <reified W : CoroutineWorker> whenOnline(context: Context, name: String, policy: ExistingWorkPolicy) {
    val online = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    WorkManager.getInstance(context)
        .enqueueUniqueWork(name, policy, OneTimeWorkRequestBuilder<W>().setConstraints(online).patient().build())
}

class SaveWords(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext.arza
        if (!app.session.state.value.signedIn) return Result.success()
        val left = withContext(Dispatchers.Main) { app.editing.saveEverything(PATIENCE) }
        return if (left.any { (it.state as? SaveState.Failed)?.again == true }) Result.retry() else Result.success()
    }

    companion object {
        fun start(context: Context) = whenOnline<SaveWords>(context, WORK, ExistingWorkPolicy.REPLACE)

        fun cancel(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(WORK)
        }
    }
}
