package app.arza.upload

import android.app.ActivityManager
import android.app.ActivityManager.RunningAppProcessInfo
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.MainActivity
import app.arza.R
import app.arza.arza
import app.arza.data.patient
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

private const val WORK = "uploads"

class UploadWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val uploads = applicationContext.arza.uploads
        return try {
            showing(this, uploads.now.map { now -> now.items.count { !it.open } to now.items.size }, SENDING_FILES, "Uploading files") {
                if (uploads.sendAll()) Result.success() else Result.retry()
            }
        } catch (e: CancellationException) {
            if (isStopped) throw e
            Result.success()
        } catch (_: Exception) {
            Result.retry()
        }
    }

    override suspend fun getForegroundInfo(): ForegroundInfo = progressInfo(applicationContext, SENDING_FILES, "Uploading files", 0, 0)

    companion object {
        fun start(context: Context, after: Boolean) {
            val work =
                OneTimeWorkRequestBuilder<UploadWorker>()
                    .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                    .patient()
                    .build()
            val policy = if (after) ExistingWorkPolicy.APPEND_OR_REPLACE else ExistingWorkPolicy.REPLACE
            WorkManager.getInstance(context).enqueueUniqueWork(WORK, policy, work)
        }

        fun cancel(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(WORK)
        }
    }
}

const val SENDING_FILES = 7302
const val SENDING_PHOTOS = 7303
private const val CHANNEL = "uploads"

suspend fun <T> showing(
    worker: CoroutineWorker,
    counts: Flow<Pair<Int, Int>>,
    id: Int,
    title: String,
    work: suspend () -> T,
): T = coroutineScope {
    val shows: Job = launch {
        counts.distinctUntilChanged().collect { (done, all) ->
            if (mayStayInFront()) runCatching { worker.setForeground(progressInfo(worker.applicationContext, id, title, done, all)) }
        }
    }
    try {
        work()
    } finally {
        shows.cancel()
    }
}

private fun mayStayInFront(): Boolean {
    val app = RunningAppProcessInfo().also(ActivityManager::getMyMemoryState)
    return Build.VERSION.SDK_INT < Build.VERSION_CODES.S || app.importance <= RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE
}

fun progressInfo(context: Context, id: Int, title: String, done: Int, all: Int): ForegroundInfo {
    context
        .getSystemService(NotificationManager::class.java)
        .createNotificationChannel(NotificationChannel(CHANNEL, "Uploads and backup", NotificationManager.IMPORTANCE_LOW))
    val open =
        PendingIntent.getActivity(
            context,
            id,
            Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
    val shown: Notification =
        NotificationCompat.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_arza)
            .setContentTitle(title)
            .apply { if (all > 0) setContentText("$done of $all") }
            .setProgress(all, done, all == 0)
            .setOngoing(true)
            .setSilent(true)
            .setContentIntent(open)
            .build()
    return ForegroundInfo(id, shown, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
}
