package app.arza.data

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import app.arza.BuildConfig
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody

class ApiException(val code: Int, val body: String) : IOException(ApiErrors.message(code, body)) {
    val isConflict: Boolean
        get() = code == 409
}

fun AnyTitleMetadata.coverAddress(large: Boolean = false): String? = poster?.let { Paths.getCover(if (large) it.l else it.s) } ?: posterUrl

class Api(private val session: SessionStore) : Endpoints() {
    @Volatile var onUnauthorized: () -> Unit = {}

    val userAgent = "Arza Android ${BuildConfig.VERSION_NAME}"

    val httpClient: OkHttpClient =
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(60, TimeUnit.SECONDS)
            .writeTimeout(120, TimeUnit.SECONDS)
            .addInterceptor { chain ->
                val req = chain.request()
                val s = session.state.value
                val ours = s.signedIn && req.header("Authorization") == null && sameOrigin(req.url, s.serverUrl)
                val out = req.newBuilder().header("User-Agent", userAgent)
                if (ours) out.header("Authorization", "Bearer ${s.token}")
                val res = chain.proceed(out.build())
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

    private suspend fun answerTo(request: Request): String =
        withContext(Dispatchers.IO) {
            httpClient.newCall(request).execute().use { res ->
                val text = res.body.string()
                if (!res.isSuccessful) throw ApiException(res.code, text)
                text
            }
        }

    private fun request(url: String, method: String, body: String?): Request.Builder {
        val json = "application/json; charset=utf-8".toMediaType()
        return Request.Builder().url(url).method(method, if (method == "GET") null else body.orEmpty().toRequestBody(json))
    }

    override suspend fun send(method: String, address: String, body: String?): String =
        answerTo(request(url(address), method, body).build())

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

    suspend fun getItem(id: String): Entity = getEntity(id).entity

    suspend fun restoreDeleted(id: String) {
        val deleted = listActivity(entityId = id, action = Action.Deleted, limit = 1).firstOrNull()
        undoActivity(deleted?.id ?: throw IOException("Could not undo"))
    }

    suspend fun playlistTrackIds(playlistId: String): List<String> =
        getEntity(playlistId)
            .relations
            .filter { it.type == RelationType.InPlaylist && it.sourceId == playlistId }
            .sortedBy { it.position ?: 0.0 }
            .map { it.targetId }

    suspend fun uploadFile(file: File, fileName: String, mime: String, folderId: String? = null): Uploaded {
        val content = file.asRequestBody(mime.ifBlank { "application/octet-stream" }.toMediaType())
        val form =
            MultipartBody.Builder()
                .setType(MultipartBody.FORM)
                .addFormDataPart(Forms.UploadFile.File, fileName, content)
                .apply { if (folderId != null) addFormDataPart(Forms.UploadFile.FolderId, folderId) }
                .build()
        return wire.decodeFromString(answerTo(Request.Builder().url(url(Paths.uploadFile())).post(form).build()))
    }

    suspend fun uploadUri(context: Context, uri: Uri, folderId: String? = null): Uploaded =
        withContext(Dispatchers.IO) {
            val cr = context.contentResolver
            val mime = cr.getType(uri) ?: "application/octet-stream"
            var name = "upload"
            cr.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
                if (c.moveToFirst()) {
                    val idx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                    if (idx >= 0) c.getString(idx)?.takeIf { it.isNotBlank() }?.let { name = it }
                }
            }
            val tmp = File.createTempFile("arza-up-", ".bin", context.cacheDir)
            try {
                cr.openInputStream(uri)?.use { input -> tmp.outputStream().use { output -> input.copyTo(output) } }
                    ?: throw IOException("Could not open shared file")
                uploadFile(tmp, name, mime, folderId)
            } finally {
                tmp.delete()
            }
        }

    suspend fun downloadTo(url: String, target: File) {
        withContext(Dispatchers.IO) {
            target.parentFile?.mkdirs()
            val tmp = File(target.parentFile, target.name + ".part")
            val req = Request.Builder().url(url).get().build()
            httpClient.newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw ApiException(res.code, "")
                res.body.byteStream().use { input -> tmp.outputStream().use { output -> input.copyTo(output) } }
            }
            if (!tmp.renameTo(target)) {
                tmp.copyTo(target, overwrite = true)
                tmp.delete()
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
