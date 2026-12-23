package app.arza.page

import app.arza.upload.Step
import app.arza.upload.Upload

private fun whyLeft(item: Upload) =
    when (item.step) {
        Step.Failed -> item.why.ifEmpty { "the upload failed" }
        Step.Stopped -> "you stopped it"
        else -> null
    }

class PageFiles(private val send: ((doc: Int) -> ToPage) -> Unit) {
    private data class Told(val percent: Int = 0, val why: String? = null)

    private val told = mutableMapOf<String, Told>()

    fun now(items: List<Upload>, sent: Map<String, Long> = emptyMap()) {
        val fresh = items.filter { it.id !in told }
        if (fresh.isNotEmpty()) send { doc -> ToPage.Attach(doc, fresh.map { NamedFile(it.id, it.file.name) }) }
        fresh.forEach { told[it.id] = Told() }
        for (item in items) {
            val size = item.file.size
            val percent = if (size > 0) ((sent[item.id] ?: item.file.sent) * 100 / size).toInt().coerceIn(0, 100) else 0
            val now = Told(percent, whyLeft(item))
            if (told.put(item.id, now) == now) continue
            send { if (now.why != null) ToPage.Failed(it, item.id, now.why) else ToPage.Sent(it, item.id, percent / 100f) }
        }
    }

    fun arrived(item: Upload) {
        now(listOf(item))
        send { ToPage.Attached(it, item.id, item.made.orEmpty(), item.title, item.picture) }
    }
}
