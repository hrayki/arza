package app.arza.data

import java.io.IOException
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

object ApiErrors {
    private val byStatus =
        mapOf(
            400 to "The server couldn't read that request",
            403 to "That isn't allowed",
            404 to "That isn't here any more",
            409 to "That changed somewhere else",
            413 to "That's too large",
            429 to "Too many tries, wait a moment and try again",
            502 to "The server isn't answering",
            503 to "The server isn't ready yet, try again in a moment",
            504 to "The server took too long to answer",
        )

    private fun sentence(s: String) = s.replaceFirstChar { it.uppercase() }

    private val fieldFirst = Regex("""^([a-z_]+(?:\.[a-z_0-9]+)*): (.+)$""", RegexOption.DOT_MATCHES_ALL)

    private fun said(s: String): String {
        val m = fieldFirst.matchEntire(s.trim()) ?: return sentence(s.trim())
        val field = m.groupValues[1].substringAfterLast('.').replace('_', ' ')
        return sentence("$field: ${m.groupValues[2]}")
    }

    fun message(status: Int, body: String): String {
        if (status == 404 || status == 409) return byStatus.getValue(status)
        val text = body.trim()
        val problem = runCatching { Json.parseToJsonElement(text) as? JsonObject }.getOrNull()
        if (problem == null && text.isNotEmpty() && text.length < 300 && !text.startsWith("<")) return sentence(text)
        if (problem != null) {
            val fields =
                (problem["errors"] as? JsonArray).orEmpty().mapNotNull { e ->
                    val o = e as? JsonObject ?: return@mapNotNull null
                    val location = (o["location"] as? JsonPrimitive)?.contentOrNull?.substringAfterLast('.')?.replace('_', ' ')
                    val msg = (o["message"] as? JsonPrimitive)?.contentOrNull
                    listOfNotNull(location?.takeIf { it.isNotBlank() }, msg?.takeIf { it.isNotBlank() }).joinToString(": ").takeIf {
                        it.isNotBlank()
                    }
                }
            if (fields.isNotEmpty()) return sentence(fields.joinToString("; "))
            val detail =
                listOf("detail", "error").firstNotNullOfOrNull { k ->
                    (problem[k] as? JsonPrimitive)?.contentOrNull?.takeIf { it.isNotBlank() }
                }
            if (detail != null) return said(detail)
        }
        return byStatus[status] ?: if (status >= 500) "The server ran into a problem ($status)" else "Request failed ($status)"
    }
}

fun Throwable.userMessage(): String =
    when (this) {
        is ApiException -> message.orEmpty()
        is SerializationException -> "The server sent an answer this app doesn't understand"
        is IOException -> "Couldn't reach your server"
        else -> message?.takeIf { it.isNotBlank() } ?: "Something went wrong"
    }
