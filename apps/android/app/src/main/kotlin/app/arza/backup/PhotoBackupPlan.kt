package app.arza.backup

data class BackupCandidate(
    val mediaStoreId: Long,
    val name: String,
    val mime: String,
    val addedSeconds: Long,
    val relativePath: String,
)

object PhotoBackupPlan {
    fun pickPending(
        candidates: List<BackupCandidate>,
        uploadedIds: Set<String>,
        maxBatch: Int = 40,
    ): List<BackupCandidate> =
        candidates
            .filter { it.relativePath.isBlank() || it.relativePath.startsWith("DCIM", ignoreCase = true) }
            .filter { it.mediaStoreId.toString() !in uploadedIds }
            .sortedByDescending { it.addedSeconds }
            .take(maxBatch.coerceAtLeast(0))
}

enum class Sent {
    Added,
    Duplicate,
    Rejected,
}

data class Drained(val added: Int, val duplicates: Int, val rejected: Int, val finished: Boolean)

suspend fun drain(
    candidates: List<BackupCandidate>,
    done: MutableSet<String>,
    keepGoing: () -> Boolean,
    batch: Int = 40,
    send: suspend (BackupCandidate) -> Sent,
    remember: () -> Unit,
): Drained {
    var added = 0
    var duplicates = 0
    var rejected = 0
    try {
        while (true) {
            val next = PhotoBackupPlan.pickPending(candidates, done, batch)
            if (next.isEmpty()) return Drained(added, duplicates, rejected, true)
            for (item in next) {
                if (!keepGoing()) return Drained(added, duplicates, rejected, false)
                when (send(item)) {
                    Sent.Added -> added++
                    Sent.Duplicate -> duplicates++
                    Sent.Rejected -> rejected++
                }
                done += item.mediaStoreId.toString()
            }
            remember()
        }
    } finally {
        remember()
    }
}
