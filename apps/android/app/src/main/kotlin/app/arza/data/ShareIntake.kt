package app.arza.data

import android.content.Intent
import android.net.Uri
import android.os.Build

data class SharedContent(
    val subject: String = "",
    val text: String = "",
    val url: String? = null,
    val uris: List<Uri> = emptyList(),
    val mimeType: String = "",
)

data class ParsedShareText(
    val url: String?,
    val title: String,
    val body: String,
)

object ShareParser {
    private val urlRegex = Regex("""https?://[^\s<>"]+""", RegexOption.IGNORE_CASE)

    fun parseText(subject: String?, text: String?): ParsedShareText {
        val cleanSubject = subject?.trim().orEmpty()
        val cleanText = text?.trim().orEmpty()
        val matchedUrl = urlRegex.find(cleanText)?.value?.trimEnd('.', ',', ';', ')', ']')
        val remaining = if (matchedUrl != null) cleanText.replace(matchedUrl, "").trim() else cleanText
        val title =
            when {
                cleanSubject.isNotBlank() -> cleanSubject
                remaining.isNotBlank() -> remaining.lineSequence().firstOrNull()?.trim().orEmpty().take(80)
                matchedUrl != null -> matchedUrl.removePrefix("https://").removePrefix("http://").take(60)
                else -> ""
            }
        return ParsedShareText(url = matchedUrl, title = title, body = remaining)
    }

    @Suppress("DEPRECATION")
    fun fromIntent(intent: Intent?): SharedContent? {
        if (intent == null) return null
        val action = intent.action ?: return null
        if (action != Intent.ACTION_SEND && action != Intent.ACTION_SEND_MULTIPLE) return null
        val mime = intent.type.orEmpty()
        val subject = intent.getStringExtra(Intent.EXTRA_SUBJECT).orEmpty()
        val text = intent.getStringExtra(Intent.EXTRA_TEXT).orEmpty()
        val uris =
            when (action) {
                Intent.ACTION_SEND -> {
                    val u =
                        if (Build.VERSION.SDK_INT >= 33) intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
                        else intent.getParcelableExtra(Intent.EXTRA_STREAM)
                    listOfNotNull(u)
                }
                Intent.ACTION_SEND_MULTIPLE -> {
                    val list =
                        if (Build.VERSION.SDK_INT >= 33) intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java)
                        else intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM)
                    list?.filterNotNull().orEmpty()
                }
                else -> emptyList()
            }
        if (text.isBlank() && uris.isEmpty()) return null
        val parsed = parseText(subject, text)
        return SharedContent(
            subject = parsed.title,
            text = parsed.body,
            url = parsed.url,
            uris = uris,
            mimeType = mime,
        )
    }
}
