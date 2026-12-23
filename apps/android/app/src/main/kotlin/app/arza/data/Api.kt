package app.arza.data

import android.system.ErrnoException
import android.system.Os
import app.arza.BuildConfig
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.Callback
import okhttp3.Dispatcher
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response

private suspend fun <T> Call.answer(read: (Response) -> T): T = suspendCancellableCoroutine { waiting ->
    waiting.invokeOnCancellation { cancel() }
    enqueue(
        object : Callback {
            override fun onFailure(call: Call, e: IOException) = waiting.resumeWithException(e)

            override fun onResponse(call: Call, response: Response) = waiting.resumeWith(runCatching { response.use(read) })
        }
    )
}

private const val LIST = 500

fun AnyTitleMetadata.coverAddress(large: Boolean = false): String? = poster?.let { Paths.getCover(if (large) it.l else it.s) } ?: posterUrl

const val PART = ".part"

private const val OWN = 448

private fun makeFolder(dir: File) {
    if (dir.isDirectory) return
    dir.parentFile?.let(::makeFolder)
    try {
        Os.mkdir(dir.path, OWN)
    } catch (e: ErrnoException) {
        if (!dir.isDirectory) throw IOException("${dir.name} can't be made", e)
    }
}

class Api(private val session: SessionStore) : Endpoints() {
    @Volatile var onUnauthorized: () -> Unit = {}

    val userAgent = "Arza Android ${BuildConfig.VERSION_NAME}"

    val httpClient: OkHttpClient =
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(60, TimeUnit.SECONDS)
            .writeTimeout(120, TimeUnit.SECONDS)
            .dispatcher(Dispatcher().apply { maxRequestsPerHost = 24 })
            .addInterceptor { chain ->
                val req = chain.request()
                val s = session.state.value
                val ours = s.signedIn && req.header("Authorization") == null && sameOrigin(req.url, s.serverUrl)
                val out = req.newBuilder().header("User-Agent", userAgent)
                if (ours) out.header("Authorization", "Bearer ${s.token}")
                val res =
                    try {
                        chain.proceed(out.build())
                    } catch (e: IOException) {
                        if (ours && !chain.call().isCanceled()) Connection.reached(false)
                        throw e
                    }
                if (ours) Connection.reached(true)
                if (ours && res.code == 401 && session.state.value.token == s.token) onUnauthorized()
                res
            }
            .build()

    val server: String
        get() = session.state.value.serverUrl.trimEnd('/')

    fun url(address: String): String = if (address.startsWith("/")) server + address else address

    fun contentUrl(fileId: String, version: String? = null): String = url(Paths.getFileContent(fileId, version))

    fun previewUrl(fileId: String, version: String? = null): String = url(Paths.getFilePreview(fileId, version))

    fun thumbUrl(fileId: String, version: String? = null): String = url(Paths.getFileThumb(fileId, version))

    fun coverUrl(title: AnyTitleMetadata, large: Boolean = false): String? = title.coverAddress(large)?.let(::url)

    private fun coverUrl(poster: Cover?, address: String?, picture: FilePicture?): String? =
        (poster?.let { Paths.getCover(it.s) } ?: address ?: picture?.let { Paths.getFileThumb(it.fileId, it.version.toString()) })?.let(
            ::url
        )

    fun coverUrl(album: MusicAlbum): String? = coverUrl(album.poster, album.posterUrl, album.picture)

    fun coverUrl(artist: MusicArtist): String? = coverUrl(artist.poster, artist.posterUrl, artist.picture)

    fun coverUrl(one: MusicCover): String? = coverUrl(one.poster, one.posterUrl, one.picture)

    private suspend fun answerTo(request: Request): String =
        httpClient.newCall(request).answer { res ->
            val text = res.body.string()
            if (!res.isSuccessful) throw ApiException(res.code, text)
            text
        }

    private fun request(url: String, method: String, body: String?): Request.Builder {
        val json = "application/json; charset=utf-8".toMediaType()
        return Request.Builder().url(url).method(method, if (method == "GET") null else body.orEmpty().toRequestBody(json))
    }

    override suspend fun send(method: String, address: String, body: String?): String =
        answerTo(request(url(address), method, body).build())

    suspend fun follow(onOpen: () -> Unit, onEvent: (LiveEvent) -> Unit) {
        val request = Request.Builder().url(url(Paths.followEvents())).header("Accept", "text/event-stream").build()
        httpClient.newCall(request).answer { res ->
            if (!res.isSuccessful) throw ApiException(res.code, "")
            onOpen()
            val stream = EventStream(onEvent)
            val lines = res.body.source()
            while (true) stream.line(lines.readUtf8Line() ?: break)
        }
    }

    fun at(server: String, token: String? = null): Endpoints =
        object : Endpoints() {
            override suspend fun send(method: String, address: String, body: String?): String =
                answerTo(
                    request(SessionStore.normalizeServer(server) + address, method, body)
                        .apply { if (token != null) header("Authorization", "Bearer $token") }
                        .build()
                )
        }

    suspend inline fun <reified E : Entity> listAll(
        types: List<EntityType> = entityTypes.getValue(E::class),
        parentId: String? = null,
    ): List<E> {
        val page = 500
        val out = mutableListOf<Entity>()
        while (true) {
            val got = listEntities(type = types, parentId = parentId, limit = page, offset = out.size)
            out += got
            if (got.size < page) return out.distinctBy { it.id }.filterIsInstance<E>()
        }
    }

    suspend fun listTopNotes(): List<NoteEntity> {
        val out = mutableListOf<Entity>()
        while (true) {
            val got = listEntities(type = listOf(EntityType.Note), rootOnly = true, limit = LIST, offset = out.size)
            out += got
            if (got.size < LIST) return out.distinctBy { it.id }.filterIsInstance<NoteEntity>()
        }
    }

    suspend fun getItem(id: String): Entity = getEntity(id).entity

    suspend fun restoreDeleted(id: String) {
        val deleted = listActivity(entityId = id, action = Action.Deleted, limit = 1).firstOrNull()
        undoActivity(checkNotNull(deleted) { "Could not undo" }.id)
    }

    suspend fun putPart(uploadId: String, part: Int, bytes: RequestBody) {
        answerTo(Request.Builder().url(url(Paths.putUploadPart(uploadId, part.toString()))).put(bytes).build())
    }

    suspend fun downloadTo(url: String, target: File) {
        val part = File(target.parentFile, target.name + PART)
        withContext(Dispatchers.IO) { target.parentFile?.let(::makeFolder) }
        httpClient.newCall(Request.Builder().url(url).get().build()).answer { res ->
            if (!res.isSuccessful) throw ApiException(res.code, "")
            res.body.byteStream().use { input -> part.outputStream().use { output -> input.copyTo(output) } }
        }
        withContext(Dispatchers.IO) {
            if (!part.renameTo(target)) {
                part.copyTo(target, overwrite = true)
                part.delete()
            }
        }
    }

    companion object {
        fun sameOrigin(url: HttpUrl, server: String): Boolean {
            val base = server.toHttpUrlOrNull() ?: return false
            return url.scheme == base.scheme && url.host == base.host && url.port == base.port
        }
    }
}
