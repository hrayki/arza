package app.arza.backup

import android.Manifest
import android.content.ContentUris
import android.content.Context
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.MediaStore
import androidx.core.content.ContextCompat

enum class Access {
    All,
    Some,
    None,
}

private const val CAMERA = "${MediaStore.MediaColumns.RELATIVE_PATH} LIKE 'DCIM/%'"

class CameraRoll(private val context: Context) {
    val access: Access
        get() =
            when {
                everything.all(::granted) -> Access.All
                Build.VERSION.SDK_INT >= 34 && granted(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED) -> Access.Some
                everything.any(::granted) -> Access.Some
                else -> Access.None
            }

    fun items(): List<CameraItem> =
        items(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, "image/jpeg") + items(MediaStore.Video.Media.EXTERNAL_CONTENT_URI, "video/mp4")

    private fun granted(permission: String) = ContextCompat.checkSelfPermission(context, permission) == PackageManager.PERMISSION_GRANTED

    private fun items(collection: Uri, usual: String): List<CameraItem> {
        val columns =
            arrayOf(
                MediaStore.MediaColumns._ID,
                MediaStore.MediaColumns.DISPLAY_NAME,
                MediaStore.MediaColumns.MIME_TYPE,
                MediaStore.MediaColumns.SIZE,
                MediaStore.MediaColumns.DATE_ADDED,
                MediaStore.MediaColumns.DATE_TAKEN,
                MediaStore.MediaColumns.RELATIVE_PATH,
            )
        val whole = granted(Manifest.permission.ACCESS_MEDIA_LOCATION)
        val out = mutableListOf<CameraItem>()
        context.contentResolver.query(collection, columns, if (access == Access.Some) null else CAMERA, null, null)?.use { row ->
            while (row.moveToNext()) {
                val size = row.getLong(3)
                if (size <= 0) continue
                val id = row.getLong(0)
                val uri = ContentUris.withAppendedId(collection, id)
                out +=
                    CameraItem(
                        id = id,
                        uri = (if (whole) MediaStore.setRequireOriginal(uri) else uri).toString(),
                        name = row.getString(1)?.takeIf { it.isNotBlank() } ?: "photo_$id",
                        mime = row.getString(2)?.takeIf { it.isNotBlank() } ?: usual,
                        size = size,
                        addedSeconds = row.getLong(4),
                        takenMillis = if (row.isNull(5)) null else row.getLong(5),
                        path = row.getString(6).orEmpty(),
                    )
            }
        }
        return out
    }

    companion object {
        private val everything =
            if (Build.VERSION.SDK_INT >= 33) listOf(Manifest.permission.READ_MEDIA_IMAGES, Manifest.permission.READ_MEDIA_VIDEO)
            else listOf(Manifest.permission.READ_EXTERNAL_STORAGE)

        val permissions: Array<String> = buildList {
            addAll(everything)
            if (Build.VERSION.SDK_INT >= 34) add(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
            add(Manifest.permission.ACCESS_MEDIA_LOCATION)
        }
            .toTypedArray()
    }
}
