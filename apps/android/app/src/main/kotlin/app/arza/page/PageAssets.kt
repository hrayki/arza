package app.arza.page

import android.content.Context
import android.net.Uri
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import app.arza.R
import app.arza.data.Api
import java.io.ByteArrayInputStream
import java.io.FileNotFoundException
import java.io.IOException
import java.io.InputStream
import java.util.UUID
import java.util.concurrent.TimeUnit
import okhttp3.OkHttpClient
import okhttp3.Request

const val PAGE_ORIGIN = "https://appassets.androidplatform.net"
private const val PAGE = "android.html"
private const val STYLES = "STYLES"

const val PAGE_ADDRESS = "$PAGE_ORIGIN/editor/$PAGE"

private fun policy(styles: String) =
    "default-src 'none'; script-src 'self'; style-src 'self' 'nonce-$styles'; style-src-attr 'unsafe-inline'; img-src 'self' data:; " +
        "font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

private val uuid = Regex("""^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$""")

private val fonts =
    mapOf(
        "eb_garamond.ttf" to R.font.eb_garamond,
        "eb_garamond_italic.ttf" to R.font.eb_garamond_italic,
        "source_sans_3.ttf" to R.font.source_sans_3,
        "source_sans_3_italic.ttf" to R.font.source_sans_3_italic,
    )

private fun typeOf(name: String) =
    when (name.substringAfterLast('.')) {
        "html" -> "text/html"
        "js" -> "text/javascript"
        "css" -> "text/css"
        "woff2" -> "font/woff2"
        "ttf" -> "font/ttf"
        else -> "application/octet-stream"
    }

class PageAssets(private val context: Context, private val api: Api) {
    private val outside =
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .followSslRedirects(false)
            .addInterceptor { it.proceed(it.request().newBuilder().header("User-Agent", "Mozilla/5.0 (Android)").build()) }
            .build()

    fun answer(request: WebResourceRequest): WebResourceResponse {
        val at = request.url
        if (request.method != "GET" || "${at.scheme}://${at.authority}" != PAGE_ORIGIN) return refused()
        val name = at.lastPathSegment.orEmpty()
        return try {
            when (at.pathSegments.firstOrNull()) {
                "editor" if name == PAGE -> page()
                "editor" -> own(name) { context.assets.open(at.path.orEmpty().removePrefix("/")) }
                "font" -> own(name) { context.resources.openRawResource(fonts[name] ?: throw FileNotFoundException(name)) }
                "picture" -> if (uuid.matches(name)) picture(api.httpClient, api.previewUrl(name)) else refused()
                "outside" -> outside(at)
                else -> refused()
            }
        } catch (_: IOException) {
            missing()
        }
    }

    private fun outside(at: Uri): WebResourceResponse {
        val address = at.getQueryParameter("address").orEmpty()
        return if (address.startsWith("https://", ignoreCase = true)) picture(outside, address) else refused()
    }

    private fun page(): WebResourceResponse {
        val styles = UUID.randomUUID().toString()
        val page = context.assets.open("editor/$PAGE").bufferedReader().use { it.readText() }.replace(STYLES, styles)
        return own(PAGE, styles) { page.byteInputStream() }
    }

    private fun own(name: String, styles: String = "", open: () -> InputStream) =
        WebResourceResponse(typeOf(name), "utf-8", 200, "OK", mapOf("Content-Security-Policy" to policy(styles)), open())

    private fun picture(client: OkHttpClient, address: String): WebResourceResponse {
        val request = runCatching { Request.Builder().url(address).header("Accept", "image/*").build() }.getOrNull() ?: return refused()
        val answer = client.newCall(request).execute()
        val type = answer.body.contentType()
        if (!answer.isSuccessful || type?.type != "image") {
            answer.close()
            return missing()
        }
        return WebResourceResponse("${type.type}/${type.subtype}", null, answer.body.byteStream())
    }

    private fun refused() = nothing(403, "Refused")

    private fun missing() = nothing(404, "Not found")

    private fun nothing(code: Int, why: String) =
        WebResourceResponse("text/plain", "utf-8", code, why, emptyMap(), ByteArrayInputStream(ByteArray(0)))
}
