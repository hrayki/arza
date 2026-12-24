package app.arza.music

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.content.pm.ServiceInfo
import androidx.core.app.NotificationCompat
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.R
import app.arza.arza
import app.arza.data.Connection
import app.arza.data.attempt
import app.arza.data.maySucceedLater
import app.arza.data.phoneIsFull
import app.arza.data.whenOnline
import kotlin.coroutines.cancellation.CancellationException

object MusicDownloads {
    private const val WORK = "music-downloads"
    const val CHANNEL = "music-downloads"
    const val NOTIFICATION = 7301

    fun start(context: Context) = whenOnline<MusicDownloadWorker>(context, WORK, ExistingWorkPolicy.REPLACE)

    fun cancel(context: Context) {
        WorkManager.getInstance(context).cancelUniqueWork(WORK)
    }
}

class MusicDownloadWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val account = applicationContext.arza.account
        return try {
            account.run { if (download() == null || runAttemptCount >= 5) Result.success() else Result.retry() }
        } catch (e: CancellationException) {
            if (isStopped) throw e
            Result.success()
        }
    }

    private suspend fun download(): Throwable? {
        val app = applicationContext.arza
        val store = app.music.store
        var stopped: Throwable? = null
        val tried = hashSetOf<String>()
        store.loaded()
        store.downloading()
        try {
            attempt { store.refresh() }.onFailure { stopped = it }
            store.dropUnwanted()
            while (stopped?.phoneIsFull != true && Connection.reached.value) {
                val left = store.state.value.missing.filter { it.fileId !in tried }
                val next = left.firstOrNull() ?: break
                attempt { setForeground(info(tried.size, tried.size + left.size)) }
                tried += next.fileId
                attempt { app.api.downloadTo(app.api.contentUrl(next.fileId), store.localFile(next.fileId)) }
                    .onFailure { if (store.wants(next)) stopped = stopped?.takeUnless(Throwable::maySucceedLater) ?: it }
                if (!store.wants(next)) store.localFile(next.fileId).delete()
                store.rescan()
            }
        } finally {
            store.downloaded(stopped)
        }
        return stopped.takeIf { store.state.value.missing.isNotEmpty() }
    }

    override suspend fun getForegroundInfo(): ForegroundInfo = info(0, 0)

    private fun info(done: Int, total: Int): ForegroundInfo {
        val nm = applicationContext.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(
                MusicDownloads.CHANNEL,
                applicationContext.getString(R.string.music_downloads),
                NotificationManager.IMPORTANCE_LOW,
            )
        )
        val n =
            NotificationCompat.Builder(applicationContext, MusicDownloads.CHANNEL)
                .setSmallIcon(R.drawable.ic_stat_arza)
                .setContentTitle(if (total == 1) "Keeping a song on this phone" else "Keeping $total songs on this phone")
                .setProgress(total, done, total == 0)
                .setOngoing(true)
                .setSilent(true)
                .build()
        return ForegroundInfo(MusicDownloads.NOTIFICATION, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
    }
}
