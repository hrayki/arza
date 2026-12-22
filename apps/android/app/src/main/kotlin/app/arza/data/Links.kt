package app.arza.data

import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

private val address =
    Regex(
        """^(?:https?://[^\s/]+\.\S+|www\.[^\s/]+\.\S+|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}/\S*)$""",
        RegexOption.IGNORE_CASE,
    )
private val inText = Regex("""https?://[^\s<>"]+""", RegexOption.IGNORE_CASE)
private val pairs = mapOf(')' to '(', ']' to '[', '}' to '{')

fun linkIn(typed: String): String? {
    val text = typed.trim()
    if (!address.matches(text)) return null
    val link = if (text.startsWith("http", ignoreCase = true) && "://" in text) text else "https://$text"
    return link.takeIf { it.toHttpUrlOrNull() != null }
}

fun firstLinkIn(text: String): String? {
    var link = inText.find(text)?.value ?: return null
    while (true) {
        val last = link.last()
        val opens = pairs[last]
        val closesNothing = opens != null && link.count { it == last } > link.count { it == opens }
        if (last !in ".,;:!?'’”»" && !closesNothing) return link
        link = link.dropLast(1)
    }
}

fun withoutHash(link: String): String = link.toHttpUrlOrNull()?.newBuilder()?.fragment(null)?.build()?.toString() ?: link
