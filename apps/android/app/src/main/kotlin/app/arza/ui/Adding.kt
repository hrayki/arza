package app.arza.ui

import androidx.compose.material.icons.filled.Edit
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import app.arza.ArzaApp
import app.arza.data.AddTitleRequest
import app.arza.data.Edit
import app.arza.data.Entity
import app.arza.data.EntityType
import app.arza.data.NewEntity
import app.arza.data.NewFolder
import app.arza.data.NewNote
import app.arza.data.TitleKind
import app.arza.data.attempt
import app.arza.data.newId
import app.arza.data.userMessage
import kotlinx.coroutines.launch

class Adding(
    private val app: ArzaApp,
    private val onOpen: (Entity) -> Unit,
    private val onOpenNote: (id: String) -> Unit,
) {
    fun confirm(made: Entity, about: String = "") {
        app.touched()
        val name = "Added “${made.title.ifBlank { "Untitled" }}”"
        app.notify(if (about.isEmpty()) name else "$name · $about", "Open") { onOpen(made) }
    }

    fun add(item: NewEntity, about: String = "") {
        app.scope.launch { app.editing.create(item)?.let { confirm(it, about) } }
    }

    fun task(typed: String) {
        val task = parseQuickAdd(typed)
        val p = task.properties
        val about = listOf(p?.dueDate?.let { dueLabel(it, p.dueTime) }.orEmpty(), repeatLabel(p?.repeat, p?.repeatEvery))
        add(task, about.filter { it.isNotEmpty() }.joinToString(" · "))
    }

    fun folder(title: String) = add(NewFolder(title = title))

    fun note(title: String = "", body: String = "", parent: String? = null) {
        val id = newId()
        val edits = app.editing.watch(id)
        edits.begin(EntityType.Note, Edit(title = title, body = body), parent)
        onOpenNote(id)
        app.scope.launch {
            attempt { app.api.createEntity(NewNote(id = id, title = title, body = body, parentId = parent)) }
                .onSuccess {
                    edits.seen(it)
                    app.touched()
                }
                .onFailure {
                    if (edits.unsaved || !edits.now.value.isNew) return@onFailure
                    app.failed("The note couldn't be made: ${it.userMessage()}") { note(title, body, parent) }
                }
            app.editing.unwatch(id)
        }
    }

    fun article(link: String) {
        app.notify("Saving the article…")
        app.scope.launch {
            attempt { app.api.addTitle(AddTitleRequest(kind = TitleKind.Article, providerId = link)) }
                .onSuccess { saved ->
                    app.touched()
                    if (saved.existed) {
                        app.notify("You already saved this one")
                        onOpen(saved.entity)
                    } else {
                        app.notify("Saved “${saved.entity.title}”", "Open") { onOpen(saved.entity) }
                    }
                }
                .onFailure { app.failed("The article wasn't saved: ${it.userMessage()}") { article(link) } }
        }
    }
}
