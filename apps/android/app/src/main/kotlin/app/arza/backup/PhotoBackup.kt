package app.arza.backup

import android.Manifest
import android.content.ContentUris
import android.content.Context
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.MediaStore
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.ArzaApp
import app.arza.arza
import java.io.File
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext

data class PhotoBackupStatus(
    val enabled: Boolean = false,
    val wifiOnly: Boolean = true,
    val running: Boolean = false,
    val uploadedCount: Int = 0,
    val lastRunEpochMs: Long = 0L,
    val lastMessage: String = "",
)

object PhotoBackup {
    private const val PREFS = "photo_backup"
    private const val PERIODIC_WORK = "photo-backup-periodic"
    private const val IMMEDIATE_WORK = "photo-backup-now"

    private val _status = MutableStateFlow(PhotoBackupStatus())
    val status: StateFlow<PhotoBackupStatus> = _status.asStateFlow()

    fun init(context: Context) {
        val p = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        _status.value =
            PhotoBackupStatus(
                enabled = p.getBoolean("enabled", false),
                wifiOnly = p.getBoolean("wifi_only", true),
                uploadedCount = p.getStringSet("uploaded", emptySet())?.size ?: 0,
                lastRunEpochMs = p.getLong("last_run", 0L),
                lastMessage = p.getString("last_msg", "").orEmpty(),
            )
    }

    fun requiredPermissions(): Array<String> =
        if (Build.VERSION.SDK_INT >= 33) {
            arrayOf(Manifest.permission.READ_MEDIA_IMAGES, Manifest.permission.READ_MEDIA_VIDEO)
        } else {
            arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE)
        }

    fun hasPermission(context: Context): Boolean =
        requiredPermissions().any { ContextCompat.checkSelfPermission(context, it) == PackageManager.PERMISSION_GRANTED }

    fun setEnabled(context: Context, on: Boolean, wifiOnly: Boolean = _status.value.wifiOnly) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit {
            putBoolean("enabled", on)
            putBoolean("wifi_only", wifiOnly)
        }
        _status.value = _status.value.copy(enabled = on, wifiOnly = wifiOnly)
        if (on) schedule(context, wifiOnly) else cancel(context)
    }

    fun setWifiOnly(context: Context, wifiOnly: Boolean) {
        val enabled = _status.value.enabled
        setEnabled(context, enabled, wifiOnly)
    }

    fun backupNow(context: Context) {
        val constraints =
            Constraints.Builder()
                .setRequiredNetworkType(if (_status.value.wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED)
                .build()
        val req = OneTimeWorkRequestBuilder<PhotoBackupWorker>().setConstraints(constraints).build()
        WorkManager.getInstance(context).enqueueUniqueWork(IMMEDIATE_WORK, ExistingWorkPolicy.KEEP, req)
    }

    fun turnOff(context: Context) {
        cancel(context)
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit { clear() }
        _status.value = PhotoBackupStatus()
    }

    private fun schedule(context: Context, wifiOnly: Boolean) {
        val constraints =
            Constraints.Builder().setRequiredNetworkType(if (wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED).build()
        val req = PeriodicWorkRequestBuilder<PhotoBackupWorker>(6, TimeUnit.HOURS).setConstraints(constraints).build()
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(PERIODIC_WORK, ExistingPeriodicWorkPolicy.UPDATE, req)
    }

    private fun cancel(context: Context) {
        val wm = WorkManager.getInstance(context)
        wm.cancelUniqueWork(PERIODIC_WORK)
        wm.cancelUniqueWork(IMMEDIATE_WORK)
    }

    suspend fun runOnce(app: ArzaApp): String =
        withContext(Dispatchers.IO) {
            if (!app.session.state.value.signedIn) return@withContext "Signed out"
            if (!hasPermission(app)) return@withContext "Photo library permission needed"
            _status.value = _status.value.copy(running = true)
            try {
                val prefs = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
                val uploaded = prefs.getStringSet("uploaded", emptySet())!!.toMutableSet()
                val photosFolderId =
                    app.api.listEntities("file_folder").firstOrNull { it.builtin == "photos" }?.id
                        ?: app.api.photos(limit = 1).rootId.takeIf { it.isNotBlank() }
                if (photosFolderId.isNullOrBlank()) {
                    val msg = "Photos folder not found"
                    recordResult(app, uploaded.size, msg)
                    return@withContext msg
                }

                val candidates = queryCameraRoll(app)
                val pending = PhotoBackupPlan.pickPending(candidates, uploaded, maxBatch = 40)
                var added = 0
                var skipped = 0
                for (item in pending) {
                    if (!app.session.state.value.signedIn) break
                    val uri = mediaUri(item)
                    val tmp = File.createTempFile("arza-cam-", ".bin", app.cacheDir)
                    try {
                        val copied =
                            app.contentResolver.openInputStream(uri)?.use { input ->
                                tmp.outputStream().use { output -> input.copyTo(output) }
                                true
                            } ?: false
                        if (!copied || tmp.length() == 0L) continue
                        val res = app.api.uploadFile(tmp, item.name, item.mime, folderId = photosFolderId)
                        uploaded += item.mediaStoreId.toString()
                        if (res.duplicate) skipped++ else added++
                    } finally {
                        tmp.delete()
                    }
                }
                prefs.edit { putStringSet("uploaded", uploaded) }
                val msg =
                    when {
                        added == 0 && skipped == 0 -> "Camera roll is up to date"
                        added > 0 && skipped > 0 -> "Backed up $added new, $skipped already in library"
                        added > 0 -> "Backed up $added ${if (added == 1) "item" else "items"}"
                        else -> "Checked $skipped already in library"
                    }
                recordResult(app, uploaded.size, msg)
                msg
            } catch (e: Exception) {
                val msg = "Backup paused: ${e.message ?: "network error"}"
                recordResult(app, _status.value.uploadedCount, msg)
                throw e
            } finally {
                _status.value = _status.value.copy(running = false)
            }
        }

    private fun recordResult(context: Context, uploadedCount: Int, msg: String) {
        val now = Instant.now().toEpochMilli()
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit {
            putLong("last_run", now)
            putString("last_msg", msg)
        }
        _status.value = _status.value.copy(uploadedCount = uploadedCount, lastRunEpochMs = now, lastMessage = msg)
    }

    private fun mediaUri(item: BackupCandidate): Uri {
        val collection =
            if (item.mime.startsWith("video/")) MediaStore.Video.Media.EXTERNAL_CONTENT_URI
            else MediaStore.Images.Media.EXTERNAL_CONTENT_URI
        return ContentUris.withAppendedId(collection, item.mediaStoreId)
    }

    private fun queryCameraRoll(context: Context): List<BackupCandidate> {
        val out = mutableListOf<BackupCandidate>()
        queryCollection(context, MediaStore.Images.Media.EXTERNAL_CONTENT_URI, "image/jpeg", out)
        queryCollection(context, MediaStore.Video.Media.EXTERNAL_CONTENT_URI, "video/mp4", out)
        return out
    }

    private fun queryCollection(context: Context, uri: Uri, defaultMime: String, out: MutableList<BackupCandidate>) {
        val cols =
            arrayOf(
                MediaStore.MediaColumns._ID,
                MediaStore.MediaColumns.DISPLAY_NAME,
                MediaStore.MediaColumns.MIME_TYPE,
                MediaStore.MediaColumns.DATE_ADDED,
                MediaStore.MediaColumns.RELATIVE_PATH,
            )
        val sort = "${MediaStore.MediaColumns.DATE_ADDED} DESC"
        runCatching {
            context.contentResolver.query(uri, cols, null, null, sort)?.use { c ->
                val idIdx = c.getColumnIndexOrThrow(MediaStore.MediaColumns._ID)
                val nameIdx = c.getColumnIndexOrThrow(MediaStore.MediaColumns.DISPLAY_NAME)
                val mimeIdx = c.getColumnIndexOrThrow(MediaStore.MediaColumns.MIME_TYPE)
                val addedIdx = c.getColumnIndexOrThrow(MediaStore.MediaColumns.DATE_ADDED)
                val relIdx = c.getColumnIndexOrThrow(MediaStore.MediaColumns.RELATIVE_PATH)
                var count = 0
                while (c.moveToNext() && count < 400) {
                    val rel = c.getString(relIdx).orEmpty()
                    if (rel.isNotBlank() && !rel.startsWith("DCIM", ignoreCase = true)) continue
                    out +=
                        BackupCandidate(
                            mediaStoreId = c.getLong(idIdx),
                            name = c.getString(nameIdx)?.takeIf { it.isNotBlank() } ?: "photo_${c.getLong(idIdx)}",
                            mime = c.getString(mimeIdx)?.takeIf { it.isNotBlank() } ?: defaultMime,
                            addedSeconds = c.getLong(addedIdx),
                            relativePath = rel,
                        )
                    count++
                }
            }
        }
    }
}

class PhotoBackupWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext.arza
        if (!app.session.state.value.signedIn || !PhotoBackup.hasPermission(app)) return Result.success()
        return runCatching { PhotoBackup.runOnce(app) }
            .fold({ Result.success() }, { if (runAttemptCount >= 3) Result.success() else Result.retry() })
    }
}
