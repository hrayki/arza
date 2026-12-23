package app.arza.page

import app.arza.data.BODY
import app.arza.data.Edit
import app.arza.data.Edited
import app.arza.data.Edits
import app.arza.data.TITLE

class PageWords(private val edits: Edits, private val doc: Int, private val send: (ToPage) -> Unit) {
    private var revision = edits.now.value.replaced
    private var heard = 0
    private var agreed = edits.now.value.words(BODY)
    private val before = mutableMapOf<Int, String>()
    private var lateTitle: String? = null
    private var lateBody: FromPage.Typed? = null

    fun typed(message: FromPage.Typed) {
        val now = edits.now.value
        if (message.revision != now.replaced) {
            message.title?.let { lateTitle = it }
            if (message.body != null) lateBody = message
            return changed(now)
        }
        heard = message.seq
        if (message.title != null) lateTitle = null
        if (message.body != null) {
            agreed = message.body
            lateBody = null
            before.clear()
        }
        edits.edit(Edit(title = message.title, body = message.body))
        send(ToPage.Heard(doc, message.seq))
    }

    fun changed(now: Edited) {
        if (now.replaced == revision) return
        before[revision] = agreed
        revision = now.replaced
        agreed = now.words(BODY)
        send(ToPage.Words(doc, now.words(TITLE), agreed, revision, heard))
    }

    fun ended() {
        val body = lateBody?.let { late -> late.body?.let { carried(before[late.revision] ?: agreed, it, edits.now.value.words(BODY)) } }
        if (lateTitle != null || body != null) edits.edit(Edit(title = lateTitle, body = body))
        lateTitle = null
        lateBody = null
    }
}
