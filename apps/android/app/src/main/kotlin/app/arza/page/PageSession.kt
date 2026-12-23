package app.arza.page

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.net.toUri
import app.arza.ArzaApp
import app.arza.data.ApiException
import app.arza.data.BODY
import app.arza.data.Edits
import app.arza.data.EntityType
import app.arza.data.TITLE
import app.arza.data.attempt
import app.arza.ui.typeName
import app.arza.upload.UploadsNow
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val ENOUGH = 2
private const val MOST_OFFERED = 12
private const val GONE = 404
private const val SETTLED = 1_500L
private val opensOutside = setOf("http", "https", "mailto", "tel")

fun openOutside(context: Context, app: ArzaApp, address: String) {
    val at = address.toUri()
    if (at.scheme?.lowercase() !in opensOutside) return
    try {
        context.startActivity(Intent(Intent.ACTION_VIEW, at).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    } catch (_: ActivityNotFoundException) {
        app.notify("No app on this phone opens this link")
    }
}

@Stable
class PageSession(
    private val app: ArzaApp,
    private val edits: Edits,
    private val scope: CoroutineScope,
    private val article: Boolean,
    private val heard: (FromPage) -> Unit,
) : PageGuest {
    var page by mutableStateOf<EditorPage?>(null)
        private set

    var drawn by mutableStateOf(false)
        private set

    var broken by mutableStateOf(false)
        private set

    var writing by mutableStateOf(FromPage.Writing(0, Part.Nothing, undo = false, redo = false))
        private set

    var tries by mutableStateOf(0)
        private set

    var onPlace: (Spot) -> Unit = {}

    private var words: PageWords? = null
    private var files = PageFiles(::send)
    private var follows: Job? = null
    private var doc = 0

    fun open(activity: Context, look: ToPage.Look, place: Spot?, focus: Part?, shown: ArticleShown?) {
        val page = app.pages.take()
        this.page = page
        doc = page.enter(activity, this)
        drawn = false
        broken = false
        val now = edits.now.value
        words = PageWords(edits, doc, page::send)
        files = PageFiles(::send)
        page.send(look)
        page.send(ToPage.Open(doc, now.words(TITLE), now.words(BODY), now.replaced, place, focus, shown))
        tellFiles(app.uploads.now.value)
        follows = scope.launch {
            launch { edits.now.collect { words?.changed(it) } }
            launch { app.uploads.now.collect(::tellFiles) }
        }
        app.attachments.opened(edits.id, files)
    }

    fun close() {
        follows?.cancel()
        page?.leave()
        page = null
    }

    fun send(message: (doc: Int) -> ToPage) {
        page?.send(message(doc))
    }

    fun attach(uris: List<Uri>) {
        if (uris.isEmpty()) return
        edits.create()
        app.uploads.attach(uris, edits.id)
    }

    private fun tellFiles(now: UploadsNow) = files.now(now.items.filter { it.note == edits.id }, now.sent)

    override fun received(pictures: List<Uri>) = attach(pictures)

    override fun hear(message: FromPage) {
        when (message) {
            is FromPage.Typed -> type(message)
            is FromPage.Closed -> ended()
            is FromPage.Drawn -> draw(message)
            is FromPage.Broken -> broken = true
            is FromPage.Writing -> writing = message
            is FromPage.Place -> onPlace(Spot(message.top, message.from, message.to))
            is FromPage.Find -> scope.launch { answer(message) }
            is FromPage.LookUp -> scope.launch { answer(message) }
            is FromPage.Copy -> copy(message.words)
            is FromPage.Say -> app.notify(message.problem)
            is FromPage.Again -> app.uploads.retry(message.key)
            is FromPage.LeaveOut -> app.uploads.drop(message.key)
            is FromPage.Paste -> attach(picturesCopied())
            else -> heard(message)
        }
    }

    private fun draw(message: FromPage.Drawn) {
        page?.onceVisible { drawn = message.doc == doc }
        scope.launch {
            delay(SETTLED)
            app.pages.warm()
        }
    }

    private fun type(message: FromPage.Typed) {
        if (article && message.title?.isBlank() == true) return
        words?.typed(message)
        if (message.body != null) app.attachments.look(edits.id)
    }

    private fun ended() {
        words?.ended()
        words = null
        app.attachments.closed(edits.id, files)
    }

    override fun died() {
        ended()
        page = null
        drawn = false
        tries++
    }

    private suspend fun answer(asked: FromPage.Find) {
        val words = asked.words
        val found = attempt {
            if (words.length >= ENOUGH) app.api.searchEntities(q = words, limit = MOST_OFFERED)
            else app.api.listEntities(limit = MOST_OFFERED)
        }
            .getOrDefault(emptyList())
            .filter { it.type != EntityType.Folder && it.type != EntityType.FileFolder && it.title.isNotEmpty() }
        send { ToPage.Found(asked.ask, found.map { Linkable(it.id, it.title, typeName(it.type)) }) }
    }

    private suspend fun answer(asked: FromPage.LookUp) {
        attempt { app.api.getItem(asked.id) }
            .onSuccess { item ->
                send { ToPage.Looked(asked.ask, known = true, LookedUp(item.title.ifEmpty { "Untitled" }, typeName(item.type))) }
            }
            .onFailure { why -> send { ToPage.Looked(asked.ask, known = why is ApiException && why.code == GONE) } }
    }

    private val clipboard
        get() = app.getSystemService(ClipboardManager::class.java)

    private fun copy(words: String) {
        clipboard.setPrimaryClip(ClipData.newPlainText("", words))
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) app.notify("Copied")
    }

    private fun picturesCopied(): List<Uri> {
        val clip = clipboard.primaryClip ?: return emptyList()
        return List(clip.itemCount) { clip.getItemAt(it).uri }.filterNotNull()
    }
}
