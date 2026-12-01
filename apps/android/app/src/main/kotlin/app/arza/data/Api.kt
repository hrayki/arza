package app.arza.data

import app.arza.BuildConfig
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody

class ApiException(val code: Int, body: String) : IOException("HTTP $code: ${body.take(300)}")

class Api(private val session: SessionStore) {
    val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    @Volatile var onUnauthorized: () -> Unit = {}

    val userAgent = "Arza Android ${BuildConfig.VERSION_NAME}"

    val httpClient: OkHttpClient =
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(60, TimeUnit.SECONDS)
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

    private val jsonType = "application/json; charset=utf-8".toMediaType()

    fun url(path: String): String = session.state.value.serverUrl.trimEnd('/') + path

    private suspend inline fun <reified T> call(req: Request): T =
        withContext(Dispatchers.IO) {
            httpClient.newCall(req).execute().use { res ->
                val body = res.body.string()
                if (!res.isSuccessful) throw ApiException(res.code, body)
                json.decodeFromString(body)
            }
        }

    private suspend fun send(req: Request) {
        withContext(Dispatchers.IO) {
            httpClient.newCall(req).execute().use { if (!it.isSuccessful) throw ApiException(it.code, it.body.string()) }
        }
    }

    private fun withSession(base: String, token: String, path: String) =
        Request.Builder().url(SessionStore.normalizeServer(base) + path).header("Authorization", "Bearer $token")

    suspend fun login(serverUrl: String, username: String, password: String): LoginResponse {
        val base = SessionStore.normalizeServer(serverUrl)
        val body = json.encodeToString(LoginRequest(username.trim(), password)).toRequestBody(jsonType)
        val req = Request.Builder().url("$base/api/v1/auth/login").post(body).build()
        return call(req)
    }

    suspend fun verifyTotp(serverUrl: String, challenge: String, code: String): LoginResponse {
        val base = SessionStore.normalizeServer(serverUrl)
        val body = json.encodeToString(TotpRequest(challenge, code.trim())).toRequestBody(jsonType)
        val req = Request.Builder().url("$base/api/v1/auth/login/totp").post(body).build()
        return call(req)
    }

    suspend fun logout(serverUrl: String, token: String) =
        send(withSession(serverUrl, token, "/api/v1/auth/logout").post("{}".toRequestBody(jsonType)).build())

    suspend fun registerPush(token: String, name: String) {
        val payload = json.encodeToString(PushDevice(token, name)).toRequestBody(jsonType)
        send(Request.Builder().url(url("/api/v1/push/devices")).post(payload).build())
    }

    suspend fun unregisterPush(serverUrl: String, sessionToken: String, token: String) {
        val payload = json.encodeToString(PushDevice(token)).toRequestBody(jsonType)
        send(withSession(serverUrl, sessionToken, "/api/v1/push/devices").delete(payload).build())
    }

    suspend fun notifications(): List<AppNotification> = call(Request.Builder().url(url("/api/v1/notifications")).get().build())

    suspend fun search(q: String): List<EntitySummary> {
        val u = url("/api/v1/search").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("q", q).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun listEntities(
        type: String,
        parentId: String? = null,
        rootOnly: Boolean = false,
        limit: Int? = null,
        offset: Int? = null,
    ): List<EntitySummary> {
        val b = url("/api/v1/entities").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("type", type)
        if (parentId != null) b.addQueryParameter("parent_id", parentId)
        if (rootOnly) b.addQueryParameter("root_only", "true")
        if (limit != null) b.addQueryParameter("limit", limit.toString())
        if (offset != null) b.addQueryParameter("offset", offset.toString())
        return call(Request.Builder().url(b.build()).get().build())
    }

    suspend fun listAll(type: String): List<EntitySummary> {
        val page = 500
        val out = mutableListOf<EntitySummary>()
        while (true) {
            val got = listEntities(type, limit = page, offset = out.size)
            out += got
            if (got.size < page) return out.distinctBy { it.id }
        }
    }

    suspend fun getEntity(id: String): EntityDetail =
        call<EntityEnvelope>(Request.Builder().url(url("/api/v1/entities/$id")).get().build()).entity

    suspend fun createEntity(type: String, title: String, body: String? = null, properties: JsonObject? = null): EntityDetail {
        val payload = buildJsonObject {
            put("type", type)
            put("title", title)
            if (body != null) put("body", body)
            if (properties != null) put("properties", properties)
        }
        val req = Request.Builder().url(url("/api/v1/entities")).post(payload.toString().toRequestBody(jsonType)).build()
        return call(req)
    }

    suspend fun updateEntity(
        id: String,
        title: String? = null,
        body: String? = null,
        properties: JsonObject? = null,
        locked: Boolean? = null,
    ): EntityDetail {
        val payload = buildJsonObject {
            if (title != null) put("title", title)
            if (body != null) put("body", body)
            if (properties != null) put("properties", properties)
            if (locked != null) put("locked", locked)
        }
        val req = Request.Builder().url(url("/api/v1/entities/$id")).patch(payload.toString().toRequestBody(jsonType)).build()
        return call(req)
    }

    suspend fun schedule(from: String, to: String): List<ScheduleItem> {
        val u = url("/api/v1/schedule").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("from", from).addQueryParameter("to", to).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun completeTask(id: String, done: Boolean) {
        val payload = buildJsonObject { put("done", done) }
        send(Request.Builder().url(url("/api/v1/tasks/$id/complete")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun toggleEpisode(id: String, done: Boolean) {
        val payload = buildJsonObject { put("done", done) }
        send(Request.Builder().url(url("/api/v1/episodes/$id/done")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun activity(): List<ActivityEntry> = call(Request.Builder().url(url("/api/v1/activity")).get().build())

    suspend fun undoActivity(id: String) =
        send(Request.Builder().url(url("/api/v1/activity/$id/undo")).post("{}".toRequestBody(jsonType)).build())

    suspend fun uploadFile(file: File, fileName: String, mime: String, folderId: String? = null) {
        val mp =
            MultipartBody.Builder()
                .setType(MultipartBody.FORM)
                .addFormDataPart("file", fileName, file.asRequestBody(mime.toMediaType()))
                .apply { if (folderId != null) addFormDataPart("folder_id", folderId) }
                .build()
        send(Request.Builder().url(url("/api/v1/files/upload")).post(mp).build())
    }

    fun fileUrl(fileId: String): String = url("/api/v1/files/$fileId/content")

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
