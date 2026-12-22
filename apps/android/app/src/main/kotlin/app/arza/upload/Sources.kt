package app.arza.upload

import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import androidx.core.net.toUri
import app.arza.data.Unreadable
import java.io.File
import java.io.FileInputStream
import java.io.IOException
import java.io.InputStream
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive

private const val ROOM_LEFT = 200L shl 20

data class Found(val name: String, val mime: String, val size: Long?)

class Sources(private val context: Context, private val copies: File) {
    private val resolver: ContentResolver = context.contentResolver

    fun open(source: String, from: Long): InputStream {
        try {
            if (source.startsWith("/")) return FileInputStream(source).apply { channel.position(from) }
            val opened = resolver.openAssetFileDescriptor(source.toUri(), "r") ?: throw Unreadable("This phone couldn't open it")
            val input = opened.createInputStream()
            var left = from
            while (left > 0) {
                val skipped = input.skip(left)
                if (skipped <= 0) throw Unreadable("It changed while it was being sent")
                left -= skipped
            }
            return input
        } catch (e: Unreadable) {
            throw e
        } catch (e: IOException) {
            throw Unreadable("It isn't on this phone any more", e)
        } catch (e: SecurityException) {
            throw Unreadable("Arza may no longer read it", e)
        } catch (e: RuntimeException) {
            throw Unreadable("This phone couldn't open it", e)
        }
    }

    fun look(uri: Uri): Found {
        var name = uri.lastPathSegment?.substringAfterLast('/').orEmpty()
        var size: Long? = null
        runCatching {
            resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { row ->
                if (!row.moveToFirst()) return@use
                if (!row.isNull(0)) name = row.getString(0)
                if (!row.isNull(1)) size = row.getLong(1)
            }
        }
        return Found(name.ifBlank { "file" }, resolver.getType(uri) ?: "application/octet-stream", size?.takeIf { it > 0 })
    }

    fun hold(uri: Uri): Boolean = runCatching {
        resolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
        .isSuccess

    fun hasRoomFor(size: Long): Boolean = context.filesDir.usableSpace > size + ROOM_LEFT

    suspend fun copy(uri: Uri, id: String): File {
        copies.mkdirs()
        val copy = File(copies, id)
        try {
            open(uri.toString(), 0).use { input ->
                copy.outputStream().use { output ->
                    val some = ByteArray(DEFAULT_BUFFER_SIZE * 8)
                    while (true) {
                        currentCoroutineContext().ensureActive()
                        val size = input.read(some)
                        if (size < 0) break
                        output.write(some, 0, size)
                    }
                }
            }
        } catch (e: IOException) {
            copy.delete()
            throw e as? Unreadable ?: Unreadable("This phone couldn't read it", e)
        }
        return copy
    }

    fun letGo(source: String) {
        if (source.startsWith(copies.path)) File(source).delete()
        else runCatching { resolver.releasePersistableUriPermission(source.toUri(), Intent.FLAG_GRANT_READ_URI_PERMISSION) }
    }

    fun erase() {
        copies.deleteRecursively()
        for (held in resolver.persistedUriPermissions) letGo(held.uri.toString())
    }
}
