package app.arza.data

import android.content.Intent
import android.net.Uri
import android.os.Build

data class SharedText(val url: String?, val title: String, val body: String)

data class SharedContent(val words: SharedText?, val files: List<Uri> = emptyList(), val mime: String = "")

private const val LONGEST_TITLE = 80
private val emptyPair = Regex("""\(\s*\)|\[\s*]|<\s*>""")

fun sharedText(subject: String?, text: String?): SharedText {
    val whole = text?.trim().orEmpty()
    val url = firstLinkIn(whole)
    val rest = if (url != null) whole.replace(url, "").replace(emptyPair, "").trim() else whole
    val said =
        rest.lineSequence().firstOrNull { line -> line.any(Char::isLetterOrDigit) }?.trim()?.trimEnd(' ', ':', '-', '–', '—', '|').orEmpty()
    val title =
        subject
            ?.trim()
            .orEmpty()
            .ifEmpty { said.take(LONGEST_TITLE) }
            .ifEmpty { url?.removePrefix("https://")?.removePrefix("http://")?.take(LONGEST_TITLE).orEmpty() }
    return SharedText(url, title, if (whole == title) "" else whole)
}

fun sharedIn(intent: Intent): SharedContent? {
    val files =
        when (intent.action) {
            Intent.ACTION_SEND -> listOfNotNull(intent.file())
            Intent.ACTION_SEND_MULTIPLE -> intent.files()
            else -> return null
        }
    val subject = intent.getStringExtra(Intent.EXTRA_SUBJECT)
    val text = intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()
    val words = sharedText(subject, text).takeIf { !text.isNullOrBlank() }
    return SharedContent(words, files, intent.type.orEmpty()).takeIf { words != null || files.isNotEmpty() }
}

@Suppress("DEPRECATION")
private fun Intent.file(): Uri? =
    if (Build.VERSION.SDK_INT >= 33) getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java) else getParcelableExtra(Intent.EXTRA_STREAM)

@Suppress("DEPRECATION")
private fun Intent.files(): List<Uri> =
    if (Build.VERSION.SDK_INT >= 33) getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java).orEmpty()
    else getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM).orEmpty()
