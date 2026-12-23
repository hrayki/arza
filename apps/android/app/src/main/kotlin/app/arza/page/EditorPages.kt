package app.arza.page

import android.app.ActivityManager
import android.content.Context
import android.os.Looper
import androidx.core.content.getSystemService
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewOutcomeReceiver
import androidx.webkit.WebViewStartUpConfig
import androidx.webkit.WebViewStartUpResult
import androidx.webkit.WebViewStartupException
import app.arza.data.Api
import java.util.concurrent.Executor

class EditorPages(private val app: Context, api: Api) {
    private val assets = PageAssets(app, api)
    private val all = mutableListOf<EditorPage>()
    private val roomy = app.getSystemService<ActivityManager>()?.isLowRamDevice == false
    private var visible = false
    private var started = false

    val works: Boolean by lazy { editorWorks(app) }

    fun shown() {
        visible = true
        if (started) warm()
    }

    fun warm() {
        if (!works || !roomy) return
        if (started) return whenIdle()
        val beside = Executor { Thread(it, "webview").start() }
        WebViewCompat.startUpWebView(
            app,
            WebViewStartUpConfig.Builder(beside).build(),
            object : WebViewOutcomeReceiver<WebViewStartUpResult, WebViewStartupException> {
                override fun onResult(result: WebViewStartUpResult) = go()

                override fun onError(error: WebViewStartupException) = go()

                private fun go() {
                    started = true
                    whenIdle()
                }
            },
        )
    }

    fun take(): EditorPage = all.firstOrNull { it.free } ?: make()

    fun rest() {
        visible = false
        tidy()
    }

    fun tidy() {
        all.filter { it.free }.forEach { it.destroy() }
        all.removeAll { it.dead }
    }

    private fun whenIdle() {
        Looper.getMainLooper().queue.addIdleHandler {
            if (visible && all.none { it.free }) make()
            false
        }
    }

    private fun make() = EditorPage(app, assets) { all -= it }.also { all += it }
}
