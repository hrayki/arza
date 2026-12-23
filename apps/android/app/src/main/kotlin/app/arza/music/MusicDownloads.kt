package app.arza.music

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.content.pm.ServiceInfo
import androidx.core.app.NotificationCompat
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.R
import app.arza.arza
import app.arza.data.attempt
import app.arza.data.patient
import kotlin.coroutines.cancellation.CancellationException

object MusicDownloads {
    private const val WORK = "music-downloads"
    const val CHANNEL = "music-downloads"
    const val NOTIFICATION = 7301

    fun start(context: Context) {
        val work =
            OneTimeWorkRequestBuilder<MusicDownloadWorker>()
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .patient()
                .build()
        WorkManager.getInstance(context).enqueueUniqueWork(WORK, ExistingWorkPolicy.APPEND_OR_REPLACE, work)
    }

    fun cancel(context: Context) {
        WorkManager.getInstance(context).cancelUniqueWork(WORK)
    }
}

class MusicDownloadWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val account = applicationContext.arza.account
        return try {
            account.run { if (download() == 0 || runAttemptCount >= 5) Result.success() else Result.retry() }
        } catch (e: CancellationException) {
            if (isStopped) throw e
            Result.success()
        }
    }

    private suspend fun download(): Int {
        val app = applicationContext.arza
        val store = app.music.store
        store.loaded()
        attempt { store.refresh() }
        store.dropUnwanted()
        val todo = store.wanted().filter { !store.localFile(it.fileId).exists() }.distinctBy { it.fileId }
        if (todo.isEmpty()) return 0
        attempt { setForeground(info(0, todo.size)) }
        store.setDownloading(true)
        var failed = 0
        try {
            for ((i, t) in todo.withIndex()) {
                if (!store.wants(t)) continue
                attempt { app.api.downloadTo(app.api.contentUrl(t.fileId), store.localFile(t.fileId)) }.onFailure { failed++ }
                store.rescan()
                attempt { setForeground(info(i + 1, todo.size)) }
            }
        } finally {
            store.setDownloading(false)
        }
        return failed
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
