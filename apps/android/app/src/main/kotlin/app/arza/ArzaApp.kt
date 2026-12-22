package app.arza

import android.app.Application
import android.content.Context
import androidx.core.content.edit
import app.arza.backup.Backup
import app.arza.data.Account
import app.arza.data.Api
import app.arza.data.Connection
import app.arza.data.Draft
import app.arza.data.Editing
import app.arza.data.Entity
import app.arza.data.EntityChange
import app.arza.data.Kept
import app.arza.data.Leaving
import app.arza.data.SaveWords
import app.arza.data.SessionStore
import app.arza.data.UnfinishedEvents
import app.arza.data.attempt
import app.arza.data.takeOldDrafts
import app.arza.data.userMessage
import app.arza.music.Music
import app.arza.push.Push
import app.arza.push.Shade
import app.arza.ui.Shown
import app.arza.upload.Uploads
import coil3.ImageLoader
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.svg.SvgDecoder
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.Dispatcher

data class Notice(val text: String, val action: String? = null, val stays: Boolean = false, val onAction: (suspend () -> Unit)? = null)

private val accountSettings = listOf("library", "notes", "push")

class ArzaApp : Application(), SingletonImageLoader.Factory {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    private val _notices = MutableSharedFlow<Notice>(extraBufferCapacity = 8)
    val notices: SharedFlow<Notice> = _notices.asSharedFlow()

    fun notify(text: String, action: String? = null, onAction: (suspend () -> Unit)? = null) {
        _notices.tryEmit(Notice(text, action, onAction = onAction))
    }

    fun failed(text: String, again: suspend () -> Unit) {
        _notices.tryEmit(Notice(text, "Try again", stays = true, onAction = again))
    }

    private val _changes = MutableStateFlow(0)
    val changes: StateFlow<Int> = _changes.asStateFlow()

    fun touched() = _changes.update { it + 1 }

    val account = Account()
    val shown = Shown()
    private val turning = Mutex()

    lateinit var session: SessionStore
        private set

    lateinit var api: Api
        private set

    lateinit var editing: Editing
        private set

    lateinit var events: UnfinishedEvents
        private set

    lateinit var uploads: Uploads
        private set

    lateinit var backup: Backup
        private set

    lateinit var music: Music
        private set

    private lateinit var drafts: Kept<Draft>

    override fun onCreate() {
        super.onCreate()
        Connection.watch(this)
        session = SessionStore(this)
        val signedIn = session.state.value.signedIn
        if (signedIn) account.begin()
        api = Api(session)
        api.onUnauthorized = { scope.launch { expire() } }
        drafts = Kept(File(filesDir, "unsaved/words"), Draft.serializer())
        takeOldDrafts(this, drafts)
        editing = Editing(scope, api, drafts) { session.state.value.signedIn }
        events = UnfinishedEvents(File(filesDir, "unsaved/events"))
        uploads = Uploads(this, api, account, scope)
        backup = Backup(this, api, account)
        music = Music(this, api, account)
        Push.init(this)
        Shade.channels(this)
        val leaving = session.leaving
        if (leaving == Leaving.SignedOut) forgetWords()
        editing.start()
        if (leaving != null) scope.launch { turning.withLock { forgetAccount(leaving) } }
        if (signedIn) {
            uploads.start()
            backup.start()
            scope.launch { Push.register(this@ArzaApp) }
        }
        scope.launch { merge(Connection.online.drop(1), Connection.reached.drop(1)).filter { it }.collect { goOn() } }
    }

    private fun goOn() {
        editing.wake()
        if (!session.state.value.signedIn) return
        uploads.wake()
        backup.wake()
    }

    fun onShown() {
        SaveWords.cancel(this)
        goOn()
    }

    fun onHidden() {
        editing.sendAll()
        drafts.finish()
        if (session.state.value.signedIn && editing.unsaved.value.isNotEmpty()) SaveWords.whenOnline(this)
    }

    suspend fun change(item: Entity, change: EntityChange): Entity? = change(item.id, change)

    suspend fun change(id: String, change: EntityChange): Entity? = attempt {
        editing.saveFirst(id)
        api.updateEntity(id, change)
    }
        .onSuccess(editing::seen)
        .onFailure { notify(it.userMessage()) }
        .getOrNull()

    fun wordsBelongTo(serverUrl: String) =
        SessionStore.normalizeServer(serverUrl) == session.state.value.serverUrl ||
            (editing.unsaved.value.isEmpty() && events.all.value.isEmpty())

    suspend fun signedIn(serverUrl: String, token: String, username: String) = turning.withLock {
        val server = SessionStore.normalizeServer(serverUrl)
        val sameServer = server == session.state.value.serverUrl
        if (!sameServer) forgetWords()
        if (!sameServer) backup.turn(on = false)
        account.begin()
        session.save(server, token, username)
        editing.sendAll()
        backup.start()
        scope.launch {
            Push.register(this@ArzaApp)
            runCatching { Shade.sync(this@ArzaApp, post = false) }
        }
    }

    suspend fun signOut() = turning.withLock {
        val was = session.state.value
        if (!session.clear(Leaving.SignedOut)) return@withLock
        forgetWords()
        forgetAccount(Leaving.SignedOut)
        scope.launch {
            withTimeoutOrNull(10_000) {
                Push.unregister(this@ArzaApp, was.serverUrl, was.token)
                runCatching { api.at(was.serverUrl, was.token).signOut() }
            }
        }
    }

    private suspend fun expire() = turning.withLock { if (session.clear(Leaving.Expired)) forgetAccount(Leaving.Expired) }

    fun forgetWords() {
        editing.dropEverything()
        drafts.erase()
        events.erase()
    }

    private suspend fun forgetAccount(leaving: Leaving) {
        SaveWords.cancel(this)
        music.player.stop()
        account.end()
        Shade.clear(this)
        val images = SingletonImageLoader.get(this)
        images.memoryCache?.clear()
        withContext(Dispatchers.IO) {
            uploads.forget()
            backup.forget(keepChoice = leaving == Leaving.Expired)
            music.store.forget()
            accountSettings.forEach { getSharedPreferences(it, Context.MODE_PRIVATE).edit(commit = true) { clear() } }
            images.diskCache?.clear()
            cacheDir.listFiles()?.filter { it.name == "shared" || it.name.startsWith("arza-") }?.forEach { it.deleteRecursively() }
        }
        shown.clear()
        session.left()
    }

    override fun newImageLoader(context: Context): ImageLoader {
        val pictures = api.httpClient.newBuilder().dispatcher(Dispatcher()).build()
        return ImageLoader.Builder(context)
            .components {
                add(OkHttpNetworkFetcherFactory(callFactory = { pictures }))
                add(SvgDecoder.Factory())
            }
            .build()
    }
}

val Context.arza: ArzaApp
    get() = applicationContext as ArzaApp
