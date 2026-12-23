package app.arza.data

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.MediaStore
import androidx.core.content.FileProvider
import java.io.File
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

private const val MOST = 300L * 1024 * 1024
private const val LONGEST = 200
private const val ENDING = 12

private fun String.within(bytes: Int): String {
    var end = length
    while (substring(0, end).encodeToByteArray().size > bytes) end = offsetByCodePoints(end, -1)
    return substring(0, end)
}

fun fileName(title: String): String {
    val plain = title.replace(Regex("""[/\\:*?"<>|\p{Cntrl}]"""), "_").trim('.', ' ')
    val dot = plain.lastIndexOf('.')
    val ending = if (dot > 0 && plain.length - dot <= ENDING) plain.substring(dot) else ""
    return (plain.removeSuffix(ending).within(LONGEST - ending.encodeToByteArray().size) + ending).ifEmpty { "file" }
}

val FileEntity.content: String
    get() = metadata.key ?: "$version"

val FileEntity.picture: String
    get() = metadata.thumb ?: content

data class Wanted(val id: String, val version: String, val name: String)

class Fetched(private val context: Context, private val api: Api, private val account: Account) {
    private val dir = File(context.cacheDir, "shared")
    private val turns = mutableMapOf<String, Mutex>()

    private fun placeOf(one: Wanted) = File(dir, "${one.id}-${one.version.substringAfterLast('/')}")

    suspend fun file(id: String, version: String, name: String): File = files(listOf(Wanted(id, version, name))).single()

    suspend fun files(all: List<Wanted>): List<File> = account.run {
        val places = all.mapTo(hashSetOf(), ::placeOf)
        all.map { one(it, places) }
    }

    private suspend fun one(wanted: Wanted, sparing: Set<File>): File {
        val own = placeOf(wanted)
        val file = File(own, fileName(wanted.name))
        return turns
            .getOrPut(own.name) { Mutex() }
            .withLock {
                withContext(Dispatchers.IO) {
                    if (!file.isFile) {
                        val renamed = own.listFiles().orEmpty().firstOrNull { !it.name.endsWith(PART) }
                        makeRoom(sparing)
                        if (renamed != null) renamed.copyTo(File(own, file.name + PART), overwrite = true).renameTo(file)
                        else api.downloadTo(api.contentUrl(wanted.id, wanted.version), file)
                    }
                    own.setLastModified(System.currentTimeMillis())
                    file
                }
            }
    }

    private fun makeRoom(sparing: Set<File>) {
        val kept = dir.listFiles().orEmpty().filter { it !in sparing }.sortedByDescending { it.lastModified() }
        var size = 0L
        for (one in kept) {
            size += one.walk().sumOf { it.length() }
            if (size > MOST) one.deleteRecursively()
        }
    }

    private fun addressOf(file: File) = FileProvider.getUriForFile(context, "${context.packageName}.files", file)

    fun open(activity: Context, file: File, mime: String) =
        start(activity, Intent(Intent.ACTION_VIEW).setDataAndType(addressOf(file), mime.ifBlank { "*/*" }))

    fun share(activity: Context, files: List<File>, mime: String) {
        val all = ArrayList(files.map(::addressOf))
        val asked =
            if (all.size == 1) Intent(Intent.ACTION_SEND).putExtra(Intent.EXTRA_STREAM, all[0])
            else Intent(Intent.ACTION_SEND_MULTIPLE).putParcelableArrayListExtra(Intent.EXTRA_STREAM, all)
        asked.clipData = ClipData.newRawUri(null, all[0]).apply { all.drop(1).forEach { addItem(ClipData.Item(it)) } }
        start(activity, Intent.createChooser(asked.setType(mime.ifBlank { "*/*" }).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), null))
    }

    fun openSaved(activity: Context, uri: Uri, mime: String) =
        start(activity, Intent(Intent.ACTION_VIEW).setDataAndType(uri, mime.ifBlank { "*/*" }))

    private fun start(activity: Context, intent: Intent) {
        try {
            activity.startActivity(intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK))
        } catch (e: ActivityNotFoundException) {
            throw Unreadable("No app on this phone opens this kind of file", e)
        }
    }

    suspend fun save(file: File, name: String, mime: String): Uri =
        withContext(Dispatchers.IO) {
            val shelf = context.contentResolver
            val about =
                ContentValues().apply {
                    put(MediaStore.Downloads.DISPLAY_NAME, name)
                    if (mime.isNotBlank()) put(MediaStore.Downloads.MIME_TYPE, mime)
                    put(MediaStore.Downloads.IS_PENDING, 1)
                }
            val uri = shelf.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, about) ?: throw IOException("This phone has no place for it")
            try {
                val out = shelf.openOutputStream(uri) ?: throw IOException("This phone can't write it")
                out.use { file.inputStream().use { from -> from.copyTo(it) } }
                shelf.update(uri, ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) }, null, null)
                uri
            } catch (e: Exception) {
                shelf.delete(uri, null, null)
                throw e
            }
        }
}
