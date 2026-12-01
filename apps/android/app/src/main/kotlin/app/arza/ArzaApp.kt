package app.arza

import android.app.Application
import android.content.Context
import app.arza.backup.PhotoBackup
import app.arza.data.Api
import app.arza.data.SessionStore
import app.arza.health.HealthSync
import app.arza.music.Music
import app.arza.push.Push
import app.arza.push.Shade
import coil3.ImageLoader
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.svg.SvgDecoder
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

class ArzaApp : Application(), SingletonImageLoader.Factory {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    lateinit var session: SessionStore
        private set

    lateinit var api: Api
        private set

    lateinit var music: Music
        private set

    override fun onCreate() {
        super.onCreate()
        session = SessionStore(this)
        api = Api(session)
        api.onUnauthorized = { scope.launch { expire() } }
        music = Music(this, api)
        PhotoBackup.init(this)
        Push.init(this)
        Shade.channels(this)
        if (session.state.value.signedIn) scope.launch { Push.register(this@ArzaApp) }
    }

    fun signedIn(serverUrl: String, token: String, username: String) {
        val server = SessionStore.normalizeServer(serverUrl)
        val previous = music.store.server
        if (previous.isNotEmpty() && previous != server) music.store.clear()
        session.save(server, token, username)
        scope.launch {
            Push.register(this@ArzaApp)
            runCatching { Shade.sync(this@ArzaApp, post = false) }
            runCatching { music.store.refresh() }.onSuccess { music.store.downloadMissing() }
        }
    }

    fun signOut() {
        val s = session.state.value
        if (!session.clear()) return
        clearLocal(signedOut = true)
        scope.launch {
            withContext(NonCancellable) {
                withTimeoutOrNull(10_000) {
                    Push.unregister(this@ArzaApp, s.serverUrl, s.token)
                    runCatching { api.logout(s.serverUrl, s.token) }
                }
            }
        }
    }

    private fun expire() {
        if (!session.clear(expired = true)) return
        clearLocal(signedOut = false)
    }

    private fun clearLocal(signedOut: Boolean) {
        music.player.stop()
        Shade.clear(this)
        if (signedOut) {
            HealthSync.turnOff(this)
            PhotoBackup.turnOff(this)
        }
        val images = SingletonImageLoader.get(this)
        images.memoryCache?.clear()
        scope.launch(Dispatchers.IO) {
            if (signedOut) music.store.clear()
            images.diskCache?.clear()
        }
    }

    override fun newImageLoader(context: Context): ImageLoader =
        ImageLoader.Builder(context)
            .components {
                add(OkHttpNetworkFetcherFactory(callFactory = { api.httpClient }))
                add(SvgDecoder.Factory())
            }
            .build()
}

val Context.arza: ArzaApp
    get() = applicationContext as ArzaApp
