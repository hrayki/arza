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
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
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

class ApiException(val code: Int, val body: String) : IOException(ApiErrors.message(code, body)) {
    val isConflict: Boolean
        get() = code == 409
}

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

    private val jsonType = "application/json; charset=utf-8".toMediaType()

    fun url(path: String): String = session.state.value.serverUrl.trimEnd('/') + path

    fun mediaUrl(keyOrUrl: String): String {
        if (keyOrUrl.startsWith("http://") || keyOrUrl.startsWith("https://")) return keyOrUrl
        return if (keyOrUrl.startsWith("/")) url(keyOrUrl) else url("/media/$keyOrUrl")
    }

    fun fileUrl(fileId: String, variant: String = "content", version: String = ""): String {
        val base = url("/api/v1/files/$fileId/$variant")
        return if (version.isNotBlank()) "$base?v=$version" else base
    }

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

    suspend fun markNotificationsRead(ids: List<String> = emptyList()) {
        val payload = buildJsonObject { if (ids.isNotEmpty()) put("ids", JsonArray(ids.map { JsonPrimitive(it) })) }
        send(Request.Builder().url(url("/api/v1/notifications/read")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun search(q: String, type: String? = null, limit: Int = 30): List<EntitySummary> {
        val b =
            url("/api/v1/search").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("q", q).addQueryParameter("limit", limit.toString())
        if (!type.isNullOrBlank()) b.addQueryParameter("type", type)
        return call(Request.Builder().url(b.build()).get().build())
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

    suspend fun listAll(type: String, parentId: String? = null): List<EntitySummary> {
        val page = 500
        val out = mutableListOf<EntitySummary>()
        while (true) {
            val got = listEntities(type, parentId = parentId, limit = page, offset = out.size)
            out += got
            if (got.size < page) return out.distinctBy { it.id }
        }
    }

    suspend fun getEntityEnvelope(id: String): EntityEnvelope = call(Request.Builder().url(url("/api/v1/entities/$id")).get().build())

    suspend fun getEntity(id: String): EntityDetail = getEntityEnvelope(id).entity

    suspend fun entityLinks(id: String): EntityLinks = call(Request.Builder().url(url("/api/v1/entities/$id/links")).get().build())

    suspend fun createEntity(
        type: String,
        title: String,
        body: String? = null,
        properties: JsonObject? = null,
        parentId: String? = null,
    ): EntityDetail {
        val payload = buildJsonObject {
            put("type", type)
            put("title", title)
            if (body != null) put("body", body)
            if (properties != null) put("properties", properties)
            if (parentId != null) put("parent_id", parentId)
        }
        val req = Request.Builder().url(url("/api/v1/entities")).post(payload.toString().toRequestBody(jsonType)).build()
        return call(req)
    }

    suspend fun updateEntity(
        id: String,
        title: String? = null,
        body: String? = null,
        properties: JsonObject? = null,
        moveTo: String? = null,
        clearParent: Boolean = false,
        locked: Boolean? = null,
        expectedVersion: Int? = null,
    ): EntityDetail {
        val payload = entityPatch(title, body, properties, moveTo, clearParent, locked, expectedVersion)
        val req = Request.Builder().url(url("/api/v1/entities/$id")).patch(payload.toString().toRequestBody(jsonType)).build()
        return call(req)
    }

    suspend fun deleteEntity(id: String) = send(Request.Builder().url(url("/api/v1/entities/$id")).delete().build())

    suspend fun schedule(from: String, to: String, tz: String? = null): List<ScheduleItem> {
        val b = url("/api/v1/schedule").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("from", from).addQueryParameter("to", to)
        if (!tz.isNullOrBlank()) b.addQueryParameter("tz", tz)
        return call(Request.Builder().url(b.build()).get().build())
    }

    suspend fun completeTask(id: String, done: Boolean, due: String): EntityDetail {
        val payload = buildJsonObject {
            put("done", done)
            if (due.isNotBlank()) put("due_date", due)
        }
        return call(Request.Builder().url(url("/api/v1/tasks/$id/complete")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun toggleEpisode(id: String, done: Boolean) {
        val payload = buildJsonObject { put("done", done) }
        send(Request.Builder().url(url("/api/v1/episodes/$id/done")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun upNext(): List<UpNextItem> = call(Request.Builder().url(url("/api/v1/media/up-next")).get().build())

    suspend fun listSeries(kind: String? = null): List<SeriesView> {
        val b = url("/api/v1/series").toHttpUrlOrNull()!!.newBuilder()
        if (!kind.isNullOrBlank()) b.addQueryParameter("kind", kind)
        return call(Request.Builder().url(b.build()).get().build())
    }

    suspend fun getSeries(id: String): SeriesView = call(Request.Builder().url(url("/api/v1/series/$id")).get().build())

    suspend fun entitySeries(id: String): List<ItemSeriesContext> =
        call(Request.Builder().url(url("/api/v1/entities/$id/series")).get().build())

    suspend fun refreshMedia(id: String): RefreshResult =
        call(Request.Builder().url(url("/api/v1/media/$id/refresh")).post("{}".toRequestBody(jsonType)).build())

    suspend fun articleCopy(id: String): String =
        call<ArticleCopyResponse>(Request.Builder().url(url("/api/v1/articles/$id/copy")).get().build()).html

    suspend fun searchCatalog(kind: String, q: String): List<CatalogResult> {
        val u =
            url("/api/v1/catalog/search").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("kind", kind).addQueryParameter("q", q).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun addTitle(kind: String, providerId: String, status: String = "want"): AddTitleResponse {
        val payload = buildJsonObject {
            put("kind", kind)
            put("provider_id", providerId)
            put("status", status)
        }
        return call(Request.Builder().url(url("/api/v1/catalog/add")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun photos(
        albumId: String? = null,
        loose: Boolean = false,
        favourite: Boolean = false,
        year: Int? = null,
        cursor: String? = null,
        limit: Int = 90,
    ): PhotosPage {
        val b = url("/api/v1/photos").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("limit", limit.toString())
        if (!albumId.isNullOrBlank()) b.addQueryParameter("album_id", albumId)
        if (loose) b.addQueryParameter("loose", "true")
        if (favourite) b.addQueryParameter("favourite", "true")
        if (year != null && year > 0) b.addQueryParameter("year", year.toString())
        if (!cursor.isNullOrBlank()) b.addQueryParameter("cursor", cursor)
        return call(Request.Builder().url(b.build()).get().build())
    }

    suspend fun photosOnThisDay(tz: String): List<PhotoItem> {
        val u = url("/api/v1/photos/on-this-day").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("tz", tz).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun rotatePhoto(id: String, degrees: Int = 90): PhotoItem {
        val payload = buildJsonObject { put("degrees", degrees) }
        return call(Request.Builder().url(url("/api/v1/photos/$id/rotate")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun togglePhotoFavourite(id: String, favourite: Boolean) {
        updateEntity(id, properties = buildJsonObject { put("favourite", favourite) })
    }

    suspend fun recordMusicListen(trackId: String, durationSeconds: Double) {
        val payload = buildJsonObject {
            put("track_id", trackId)
            put("duration_s", durationSeconds)
        }
        send(Request.Builder().url(url("/api/v1/music/listens")).post(payload.toString().toRequestBody(jsonType)).build())
    }

    suspend fun musicStats(days: Int = 30): MusicStatsSummary {
        val u = url("/api/v1/music/stats").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("days", days.toString()).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun playlistTrackIds(playlistId: String): List<String> =
        getEntityEnvelope(playlistId)
            .relations
            .filter { it.type == "in_playlist" && it.sourceId == playlistId }
            .sortedBy { it.position ?: 0.0 }
            .map { it.targetId }

    suspend fun listSessions(): List<SessionInfo> = call(Request.Builder().url(url("/api/v1/account/sessions")).get().build())

    suspend fun revokeSession(id: String) = send(Request.Builder().url(url("/api/v1/account/sessions/$id")).delete().build())

    suspend fun activity(entityId: String? = null, limit: Int? = null): List<ActivityEntry> {
        val b = url("/api/v1/activity").toHttpUrlOrNull()!!.newBuilder()
        if (entityId != null) b.addQueryParameter("entity_id", entityId)
        if (limit != null) b.addQueryParameter("limit", limit.toString())
        return call(Request.Builder().url(b.build()).get().build())
    }

    suspend fun restoreDeleted(id: String) {
        val deleted = activity(entityId = id, limit = 10).firstOrNull { it.action == "deleted" && it.undoneAt == null }
        undoActivity(deleted?.id ?: throw IOException("Could not undo"))
    }

    suspend fun undoActivity(id: String) =
        send(Request.Builder().url(url("/api/v1/activity/$id/undo")).post("{}".toRequestBody(jsonType)).build())

    suspend fun uploadFile(file: File, fileName: String, mime: String, folderId: String? = null): UploadResult {
        val safeMime = mime.ifBlank { "application/octet-stream" }
        val mp =
            MultipartBody.Builder()
                .setType(MultipartBody.FORM)
                .addFormDataPart("file", fileName, file.asRequestBody(safeMime.toMediaType()))
                .apply { if (folderId != null) addFormDataPart("folder_id", folderId) }
                .build()
        return call(Request.Builder().url(url("/api/v1/files/upload")).post(mp).build())
    }

    suspend fun uploadUri(context: Context, uri: Uri, folderId: String? = null): UploadResult =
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
        fun entityPatch(
            title: String? = null,
            body: String? = null,
            properties: JsonObject? = null,
            moveTo: String? = null,
            clearParent: Boolean = false,
            locked: Boolean? = null,
            expectedVersion: Int? = null,
        ): JsonObject = buildJsonObject {
            if (title != null) put("title", title)
            if (body != null) put("body", body)
            if (properties != null) put("properties", properties)
            if (moveTo != null) put("move_to", moveTo)
            if (clearParent) put("clear_parent", true)
            if (locked != null) put("locked", locked)
            if (expectedVersion != null) put("expected_version", expectedVersion)
        }

        fun sameOrigin(url: HttpUrl, server: String): Boolean {
            val base = server.toHttpUrlOrNull() ?: return false
            return url.scheme == base.scheme && url.host == base.host && url.port == base.port
        }
    }
}
