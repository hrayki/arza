package app.arza.page

import app.arza.ArzaApp
import app.arza.data.ApiException
import app.arza.data.Edit
import app.arza.data.EntityChange
import app.arza.data.attempt
import app.arza.upload.Step
import app.arza.upload.Upload
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

private const val GONE = 404

private val camera = Regex("""^(img|image|dsc|pxl|mvimg|screenshot|pasted|photo|vid)[\s_\-(\d]""", RegexOption.IGNORE_CASE)
private val ending = Regex("""\.[a-z0-9]{1,5}$""", RegexOption.IGNORE_CASE)

fun linkTo(id: String, title: String, picture: Boolean): String {
    val name = title.replace(Regex("""[\[\]\n]"""), "").trim()
    val spoken = name.replace(ending, "")
    if (!picture) return "[${name.ifEmpty { "File" }}](arza:$id)"
    val unspoken = camera.containsMatchIn(name) || spoken.equals("image", ignoreCase = true) || spoken.all { it.isDigit() }
    return "![${if (unspoken) "" else spoken}](arza:$id)"
}

fun Upload.waitsFor(all: List<Upload>): Boolean = all.takeWhile { it.id != id }.any { it.note == note && !it.left }

class Attachments(private val app: ArzaApp) {
    private val pages = mutableMapOf<String, PageFiles>()
    private val told = mutableSetOf<String>()
    private val turn = Mutex()

    private val items: List<Upload>
        get() = app.uploads.now.value.items

    fun start() {
        app.scope.launch {
            app.uploads.now
                .map { now -> now.items.filter { it.note != null }.map { it.id to it.step } }
                .distinctUntilChanged()
                .collect { look() }
        }
    }

    fun opened(note: String, page: PageFiles) {
        pages[note] = page
        look(note)
    }

    fun closed(note: String, page: PageFiles) {
        pages.remove(note, page)
        look(note)
    }

    fun look(note: String? = null) {
        app.scope.launch {
            turn.withLock {
                for (item in items.filter { it.note != null && it.arrived && (note == null || it.note == note) }) if (item in items)
                    place(item)
            }
        }
    }

    private suspend fun place(item: Upload) {
        val note = item.note ?: return
        val made = item.made ?: return
        val edits = app.editing.watch(note)
        try {
            if (!edits.opened) {
                attempt { app.api.getItem(note) }
                    .onSuccess(edits::seen)
                    .onFailure { if (it is ApiException && it.code == GONE) app.uploads.drop(item.id) }
                if (!edits.opened) return
            }
            val page = pages[note]
            val isNews = page != null && told.add(item.id)
            if (!isNews && made in edits.now.value.body) return app.uploads.drop(item.id)
            if (page != null && !isNews) return
            if (page == null && item.waitsFor(items)) return
            if (edits.now.value.item?.locked == true && item.step == Step.Done)
                attempt { app.api.updateEntity(made, EntityChange(locked = true)) }
            if (page != null) return page.arrived(item)
            val body = edits.now.value.body.trimEnd()
            val link = linkTo(made, item.title, item.picture)
            edits.putBack(Edit(body = if (body.isEmpty()) "$link\n" else "$body\n\n$link\n"))
            edits.flush()
            app.uploads.drop(item.id)
        } finally {
            app.editing.unwatch(note)
        }
    }
}
