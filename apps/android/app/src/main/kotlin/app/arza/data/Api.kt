package app.arza.data

import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody

class Api(private val session: SessionStore) {
    val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    val httpClient: OkHttpClient =
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(60, TimeUnit.SECONDS)
            .addInterceptor { chain ->
                val tok = session.state.value.token
                val req =
                    if (tok.isNotBlank()) {
                        chain.request().newBuilder().header("Authorization", "Bearer $tok").build()
                    } else {
                        chain.request()
                    }
                chain.proceed(req)
            }
            .build()

    private val jsonType = "application/json; charset=utf-8".toMediaType()

    fun url(path: String): String = session.state.value.serverUrl.trimEnd('/') + path

    private suspend inline fun <reified T> call(req: Request): T =
        withContext(Dispatchers.IO) {
            httpClient.newCall(req).execute().use { res ->
                val body = res.body.string()
                if (!res.isSuccessful) throw IOException("HTTP ${res.code}: $body")
                json.decodeFromString(body)
            }
        }

    suspend fun login(serverUrl: String, username: String, password: String): LoginResponse {
        val base = serverUrl.trim().trimEnd('/')
        val body = json.encodeToString(LoginRequest(username.trim(), password)).toRequestBody(jsonType)
        val req = Request.Builder().url("$base/api/v1/auth/login").post(body).build()
        return call(req)
    }

    suspend fun verifyTotp(serverUrl: String, challenge: String, code: String): LoginResponse {
        val base = serverUrl.trim().trimEnd('/')
        val body = json.encodeToString(TotpRequest(challenge, code.trim())).toRequestBody(jsonType)
        val req = Request.Builder().url("$base/api/v1/auth/login/totp").post(body).build()
        return call(req)
    }

    suspend fun search(q: String): List<EntitySummary> {
        val u = url("/api/v1/search").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("q", q).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun listEntities(type: String, parentId: String? = null, rootOnly: Boolean = false): List<EntitySummary> {
        val b = url("/api/v1/entities").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("type", type)
        if (parentId != null) b.addQueryParameter("parent_id", parentId)
        if (rootOnly) b.addQueryParameter("root_only", "true")
        return call(Request.Builder().url(b.build()).get().build())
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
        val req = Request.Builder().url(url("/api/v1/tasks/$id/complete")).post(payload.toString().toRequestBody(jsonType)).build()
        withContext(Dispatchers.IO) { httpClient.newCall(req).execute().use { if (!it.isSuccessful) throw IOException("HTTP ${it.code}") } }
    }

    suspend fun toggleEpisode(id: String, done: Boolean) {
        val payload = buildJsonObject { put("done", done) }
        val req = Request.Builder().url(url("/api/v1/episodes/$id/done")).post(payload.toString().toRequestBody(jsonType)).build()
        withContext(Dispatchers.IO) { httpClient.newCall(req).execute().use { if (!it.isSuccessful) throw IOException("HTTP ${it.code}") } }
    }

    suspend fun activity(): List<ActivityEntry> = call(Request.Builder().url(url("/api/v1/activity")).get().build())

    suspend fun undoActivity(id: String) {
        val req = Request.Builder().url(url("/api/v1/activity/$id/undo")).post("{}".toRequestBody(jsonType)).build()
        withContext(Dispatchers.IO) { httpClient.newCall(req).execute().use { if (!it.isSuccessful) throw IOException("HTTP ${it.code}") } }
    }

    suspend fun foodDay(date: String): FoodDaySummary {
        val u = url("/api/v1/food/day").toHttpUrlOrNull()!!.newBuilder().addQueryParameter("date", date).build()
        return call(Request.Builder().url(u).get().build())
    }

    suspend fun foodLookup(q: String = "", barcode: String = ""): List<FoodSearchResult> {
        val b = url("/api/v1/food/lookup").toHttpUrlOrNull()!!.newBuilder()
        if (q.isNotBlank()) b.addQueryParameter("q", q)
        if (barcode.isNotBlank()) b.addQueryParameter("barcode", barcode)
        return call(Request.Builder().url(b.build()).get().build())
    }

    suspend fun uploadFile(file: File, fileName: String, mime: String, folderId: String? = null) {
        withContext(Dispatchers.IO) {
            val mp =
                MultipartBody.Builder()
                    .setType(MultipartBody.FORM)
                    .addFormDataPart("file", fileName, file.asRequestBody(mime.toMediaType()))
                    .apply { if (folderId != null) addFormDataPart("folder_id", folderId) }
                    .build()
            val req = Request.Builder().url(url("/api/v1/files/upload")).post(mp).build()
            httpClient.newCall(req).execute().use { if (!it.isSuccessful) throw IOException("HTTP ${it.code}") }
        }
    }

    suspend fun downloadTo(path: String, target: File) {
        withContext(Dispatchers.IO) {
            target.parentFile?.mkdirs()
            val tmp = File(target.parentFile, target.name + ".part")
            val req = Request.Builder().url(url(path)).get().build()
            httpClient.newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw IOException("HTTP ${res.code}")
                res.body.byteStream().use { input -> tmp.outputStream().use { output -> input.copyTo(output) } }
            }
            if (!tmp.renameTo(target)) {
                tmp.copyTo(target, overwrite = true)
                tmp.delete()
            }
        }
    }
}
