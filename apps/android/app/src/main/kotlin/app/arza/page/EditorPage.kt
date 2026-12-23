package app.arza.page

import android.annotation.SuppressLint
import android.content.Context
import android.content.MutableContextWrapper
import android.graphics.Color
import android.net.Uri
import android.view.ActionMode
import android.view.Menu
import android.view.MenuItem
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.core.net.toUri
import androidx.core.view.ViewCompat
import androidx.core.view.inputmethod.EditorInfoCompat
import androidx.core.view.inputmethod.InputConnectionCompat
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebSettingsCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import app.arza.BuildConfig
import kotlinx.serialization.encodeToString

private const val BRIDGE = "arzaApp"
private const val OLDEST = 111
private const val HIGHLIGHT = 0x4152
private val pictures = arrayOf("image/*")

fun editorWorks(context: Context): Boolean {
    val version = runCatching { WebViewCompat.getCurrentWebViewPackage(context)?.versionName }.getOrNull() ?: return false
    val recent = (version.substringBefore('.').toIntOrNull() ?: 0) >= OLDEST
    return recent && WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)
}

interface PageGuest {
    fun hear(message: FromPage)

    fun received(pictures: List<Uri>)

    fun died()
}

class EditorPage(app: Context, private val assets: PageAssets, private val onDead: (EditorPage) -> Unit) {
    private val around = MutableContextWrapper(app)
    private val home = app
    private var reply: JavaScriptReplyProxy? = null
    private val waiting = mutableListOf<ToPage>()
    private var guest: PageGuest? = null
    private val leaving = mutableMapOf<Int, PageGuest>()

    var doc = 0
        private set

    var dead = false
        private set

    val view = PageView(around)

    val free: Boolean
        get() = !dead && guest == null && leaving.isEmpty()

    init {
        view.prepare()
        view.loadUrl(PAGE_ADDRESS)
    }

    fun enter(context: Context, guest: PageGuest): Int {
        around.baseContext = context
        this.guest = guest
        return ++doc
    }

    fun leave() {
        val left = guest ?: return
        guest = null
        leaving[doc] = left
        send(ToPage.Close(doc))
        view.choosing = false
        (view.parent as? ViewGroup)?.removeView(view)
        around.baseContext = home
    }

    fun send(message: ToPage) {
        val to = reply
        if (to == null) waiting += message else to.postMessage(pageWire.encodeToString(ToPage.serializer(), message))
    }

    fun onceVisible(then: () -> Unit) =
        view.postVisualStateCallback(
            0,
            object : WebView.VisualStateCallback() {
                override fun onComplete(requestId: Long) = then()
            },
        )

    fun destroy() {
        dead = true
        view.destroy()
    }

    private fun hear(text: String) {
        val message = runCatching { pageWire.decodeFromString(FromPage.serializer(), text) }.getOrNull() ?: return
        when (message) {
            FromPage.Ready -> waiting.toList().also { waiting.clear() }.forEach(::send)
            is FromPage.Closed -> leaving.remove(message.doc)?.hear(message)
            is FromPage.Typed -> guestOf(message.doc)?.hear(message)
            is FromPage.Choosing -> view.choosing = message.words && message.doc == doc
            else -> guest?.takeIf { message.doc == null || message.doc == doc }?.hear(message)
        }
    }

    private fun guestOf(at: Int) = leaving[at] ?: guest?.takeIf { at == doc }

    private fun die() {
        if (dead) return
        dead = true
        val gone = leaving.values + listOfNotNull(guest)
        leaving.clear()
        guest = null
        (view.parent as? ViewGroup)?.removeView(view)
        view.destroy()
        gone.forEach { it.died() }
        onDead(this)
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun PageView.prepare() {
        setBackgroundColor(Color.TRANSPARENT)
        isVerticalScrollBarEnabled = true
        isHorizontalScrollBarEnabled = false
        settings.apply {
            javaScriptEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            blockNetworkLoads = true
            cacheMode = WebSettings.LOAD_NO_CACHE
            domStorageEnabled = false
            setGeolocationEnabled(false)
            setSupportMultipleWindows(false)
            setSupportZoom(false)
            textZoom = 100
        }
        if (WebViewFeature.isFeatureSupported(WebViewFeature.SAFE_BROWSING_ENABLE))
            WebSettingsCompat.setSafeBrowsingEnabled(settings, false)
        WebView.setWebContentsDebuggingEnabled(BuildConfig.DEBUG)
        webViewClient =
            object : WebViewClient() {
                override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse =
                    assets.answer(request)

                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) = true

                override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                    die()
                    return true
                }
            }
        WebViewCompat.addWebMessageListener(this, BRIDGE, setOf(PAGE_ORIGIN)) { _, message, origin, isMain, to ->
            if (!isMain || origin != PAGE_ORIGIN.toUri()) return@addWebMessageListener
            reply = to
            message.data?.let(::hear)
        }
        onHighlight = { send(ToPage.Highlight(doc)) }
        ViewCompat.setOnReceiveContentListener(this, pictures) { _, payload ->
            val parts = payload.partition { it.uri != null }
            val uris = parts.first?.clip?.let { clip -> List(clip.itemCount) { clip.getItemAt(it).uri } }.orEmpty()
            if (uris.isNotEmpty()) guest?.received(uris)
            parts.second
        }
    }
}

@SuppressLint("ViewConstructor")
class PageView(context: Context) : WebView(context) {
    var choosing = false
    var onHighlight: () -> Unit = {}

    override fun onCreateInputConnection(outAttrs: EditorInfo): InputConnection? {
        val made = super.onCreateInputConnection(outAttrs) ?: return null
        EditorInfoCompat.setContentMimeTypes(outAttrs, pictures)
        return InputConnectionCompat.createWrapper(this, made, outAttrs)
    }

    override fun startActionMode(callback: ActionMode.Callback?, type: Int): ActionMode? =
        super.startActionMode(if (callback != null && choosing) WithHighlight(callback) else callback, type)

    private inner class WithHighlight(private val given: ActionMode.Callback) : ActionMode.Callback2() {
        override fun onCreateActionMode(mode: ActionMode, menu: Menu) = given.onCreateActionMode(mode, menu).also { offer(menu) }

        override fun onPrepareActionMode(mode: ActionMode, menu: Menu) =
            given.onPrepareActionMode(mode, menu).also { offer(menu) } || choosing

        override fun onActionItemClicked(mode: ActionMode, item: MenuItem): Boolean {
            if (item.itemId != HIGHLIGHT) return given.onActionItemClicked(mode, item)
            onHighlight()
            mode.finish()
            return true
        }

        override fun onDestroyActionMode(mode: ActionMode) = given.onDestroyActionMode(mode)

        override fun onGetContentRect(mode: ActionMode, view: View, outRect: android.graphics.Rect) {
            if (given is ActionMode.Callback2) given.onGetContentRect(mode, view, outRect) else super.onGetContentRect(mode, view, outRect)
        }

        private fun offer(menu: Menu) {
            if (choosing && menu.findItem(HIGHLIGHT) == null)
                menu.add(Menu.NONE, HIGHLIGHT, Menu.NONE, "Highlight").setShowAsAction(MenuItem.SHOW_AS_ACTION_ALWAYS)
        }
    }
}
