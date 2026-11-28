package app.arza

import android.app.Application
import android.content.Context
import app.arza.data.Api
import app.arza.data.SessionStore
import app.arza.music.OfflineMusic
import coil3.ImageLoader
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.svg.SvgDecoder

class ArzaApp : Application(), SingletonImageLoader.Factory {
    lateinit var session: SessionStore
        private set

    lateinit var api: Api
        private set

    lateinit var music: OfflineMusic
        private set

    override fun onCreate() {
        super.onCreate()
        session = SessionStore(this)
        api = Api(session)
        music = OfflineMusic(this, api)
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
