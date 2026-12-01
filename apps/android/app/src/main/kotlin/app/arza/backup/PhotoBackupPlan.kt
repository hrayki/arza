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
