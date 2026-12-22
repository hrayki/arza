package app.arza.data

import java.io.File
import java.io.IOException
import java.util.concurrent.Executors
import kotlinx.serialization.KSerializer

private const val KEPT = ".json"

class Kept<T : Any>(private val dir: File, private val serializer: KSerializer<T>) {
    private val writer = Executors.newSingleThreadExecutor { work -> Thread(work, "kept-${dir.name}").apply { isDaemon = true } }
    private val waiting = linkedMapOf<String, T?>()

    @Volatile private var fits = true

    fun all(): Map<String, T> =
        dir.listFiles { file -> file.name.endsWith(KEPT) }
            .orEmpty()
            .mapNotNull { file ->
                runCatching { file.name.removeSuffix(KEPT) to wire.decodeFromString(serializer, file.readText()) }.getOrNull()
            }
            .toMap()

    fun get(key: String): T? = runCatching { wire.decodeFromString(serializer, File(dir, key + KEPT).readText()) }.getOrNull()

    fun put(key: String, value: T): Boolean {
        write(key, value)
        return fits
    }

    fun remove(key: String) = write(key, null)

    fun finish() {
        writer.submit {}.get()
    }

    fun erase() {
        synchronized(waiting) { waiting.clear() }
        writer.submit { dir.deleteRecursively() }.get()
    }

    private fun write(key: String, value: T?) {
        synchronized(waiting) { waiting[key] = value }
        writer.execute(::writeNext)
    }

    private fun writeNext() {
        val (key, value) =
            synchronized(waiting) {
                val next = waiting.entries.firstOrNull() ?: return
                (next.key to next.value).also { waiting.remove(next.key) }
            }
        val file = File(dir, key + KEPT)
        if (value == null) {
            file.delete()
            return
        }
        val whole = File(dir, "$key.part")
        fits =
            try {
                dir.mkdirs()
                whole.writeText(wire.encodeToString(serializer, value))
                whole.renameTo(file)
            } catch (_: IOException) {
                whole.delete()
                false
            }
    }
}
