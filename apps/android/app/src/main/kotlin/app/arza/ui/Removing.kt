package app.arza.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import app.arza.ArzaApp
import app.arza.data.attempt
import app.arza.data.isGone
import app.arza.data.userMessage

private fun andInside(inside: Int) =
    when (inside) {
        0 -> ""
        1 -> " and the item in it"
        else -> " and the ${counted(inside)} items in it"
    }

suspend fun remove(app: ArzaApp, id: String, title: String, onBack: () -> Unit = {}): Boolean {
    app.editing.saveFirst(id)
    val asked = attempt { app.api.deleteEntity(id) }
    val why = asked.exceptionOrNull()
    if (why != null && !why.isGone) return false.also { app.notify(why.userMessage()) }
    app.editing.letGoOf(id)
    app.answers.changedEverything()
    val name = title.ifBlank { "Untitled" }
    val deleted = asked.getOrNull() ?: return true.also { app.notify("“$name” isn't here any more") }
    suspend fun restore() {
        attempt { app.api.restoreDeleted(id) }
            .onSuccess {
                app.answers.changedEverything()
                onBack()
            }
            .onFailure { app.failed("“$name” wasn't restored: ${it.userMessage()}", ::restore) }
    }
    app.notify("Deleted “$name”${andInside(deleted.inside)}", "Undo", ::restore)
    return true
}
