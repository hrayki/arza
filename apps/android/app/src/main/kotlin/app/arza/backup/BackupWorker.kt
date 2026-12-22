package app.arza.backup

import android.content.Context
import android.provider.MediaStore
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.arza
import app.arza.data.patient
import app.arza.upload.SENDING_PHOTOS
import app.arza.upload.progressInfo
import app.arza.upload.showing
import java.util.concurrent.TimeUnit
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map

private const val PERIODIC = "photo-backup-periodic"
private const val NOW = "photo-backup-now"
private const val NEW_PHOTO = "photo-backup-new"
private const val TITLE = "Backing up your camera roll"

class BackupWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val backup = applicationContext.arza.backup
        val counts = backup.now.filter { it.running && it.waiting > 0 }.map { it.backedUp to it.backedUp + it.waiting }
        return try {
            showing(this, counts, SENDING_PHOTOS, TITLE) { backup.run() }
            Result.success()
        } catch (e: CancellationException) {
            if (isStopped) throw e
            Result.success()
        } catch (_: Exception) {
            Result.retry()
        }
    }

    override suspend fun getForegroundInfo(): ForegroundInfo = progressInfo(applicationContext, SENDING_PHOTOS, TITLE, 0, 0)

    companion object {
        fun schedule(context: Context, wifiOnly: Boolean) {
            val online =
                Constraints.Builder().setRequiredNetworkType(if (wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED).build()
            val work = WorkManager.getInstance(context)
            work.enqueueUniquePeriodicWork(
                PERIODIC,
                ExistingPeriodicWorkPolicy.UPDATE,
                PeriodicWorkRequestBuilder<BackupWorker>(6, TimeUnit.HOURS)
                    .setInitialDelay(6, TimeUnit.HOURS)
                    .setConstraints(online)
                    .build(),
            )
            val running = context.arza.backup.now.value.running
            work.enqueueUniqueWork(
                NOW,
                if (running) ExistingWorkPolicy.KEEP else ExistingWorkPolicy.REPLACE,
                OneTimeWorkRequestBuilder<BackupWorker>().setConstraints(online).patient().build(),
            )
            NewPhotoWorker.wait(context, ExistingWorkPolicy.KEEP)
        }

        fun cancel(context: Context) {
            val work = WorkManager.getInstance(context)
            listOf(PERIODIC, NOW, NEW_PHOTO).forEach(work::cancelUniqueWork)
        }
    }
}

class NewPhotoWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext.arza
        if (app.session.state.value.signedIn && app.backup.now.value.on) {
            app.backup.start()
            wait(applicationContext, ExistingWorkPolicy.APPEND_OR_REPLACE)
        }
        return Result.success()
    }

    companion object {
        fun wait(context: Context, policy: ExistingWorkPolicy) {
            val changed =
                Constraints.Builder()
                    .addContentUriTrigger(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, true)
                    .addContentUriTrigger(MediaStore.Video.Media.EXTERNAL_CONTENT_URI, true)
                    .setTriggerContentUpdateDelay(5, TimeUnit.SECONDS)
                    .setTriggerContentMaxDelay(60, TimeUnit.SECONDS)
                    .build()
            WorkManager.getInstance(context)
                .enqueueUniqueWork(NEW_PHOTO, policy, OneTimeWorkRequestBuilder<NewPhotoWorker>().setConstraints(changed).build())
        }
    }
}
