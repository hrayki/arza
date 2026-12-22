package app.arza.backup

import java.io.File
import java.io.IOException
import kotlin.math.abs
import kotlinx.serialization.Serializable

data class CameraItem(
    val id: Long,
    val uri: String,
    val name: String,
    val mime: String,
    val size: Long,
    val addedSeconds: Long,
    val takenMillis: Long?,
    val path: String,
) {
    val mark: String
        get() = "$path$name:$size"
}

@Serializable data class NotBackedUp(val mark: String, val uri: String, val name: String, val why: String, val refused: Boolean)

data class OnServer(val name: String, val size: Long?, val takenMillis: Long?)

private const val SAME_MOMENT = 1_000L

fun stillToSend(roll: List<CameraItem>, done: Set<String>, failed: Set<String>): List<CameraItem> =
    roll.filter { it.mark !in done && it.mark !in failed }.sortedByDescending { it.addedSeconds }

fun alreadyThere(roll: List<CameraItem>, library: List<OnServer>): List<CameraItem> {
    val byName = library.groupBy { it.name }
    return roll.filter { item ->
        byName[item.name].orEmpty().any { there ->
            val taken = item.takenMillis
            there.size == item.size || (taken != null && there.takenMillis != null && abs(there.takenMillis - taken) < SAME_MOMENT)
        }
    }
}

class Ledger(private val file: File) {
    private val marks: MutableSet<String> = runCatching {
        file.readLines().filterTo(linkedSetOf()) { it.isNotEmpty() }
    }
        .getOrDefault(linkedSetOf())

    val isNew: Boolean
        get() = !file.exists()

    val done: Set<String>
        get() = synchronized(this) { marks.toSet() }

    fun add(more: Collection<String>) =
        synchronized(this) {
            val fresh = more.filter(marks::add)
            try {
                file.parentFile?.mkdirs()
                file.appendText(fresh.joinToString("") { "$it\n" })
            } catch (e: IOException) {
                marks.removeAll(fresh.toSet())
                throw e
            }
        }
}
