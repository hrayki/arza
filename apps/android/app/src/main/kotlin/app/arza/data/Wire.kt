package app.arza.data

import java.net.URLEncoder
import kotlin.properties.ReadWriteProperty
import kotlin.reflect.KProperty
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.InternalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.descriptors.PolymorphicKind
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.descriptors.buildSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject

val wire = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
}

interface Coded {
    val value: String
}

inline fun <reified T> Coded.asA(): T? where T : Enum<T>, T : Coded = enumValues<T>().find { it.value == value }

interface Typed {
    val type: EntityType?
}

abstract class UnionSerializer<T : Typed>(
    name: String,
    private val members: Map<EntityType, KSerializer<out T>>,
    private val newer: KSerializer<out T>? = null,
) : KSerializer<T> {
    @OptIn(ExperimentalSerializationApi::class, InternalSerializationApi::class)
    override val descriptor: SerialDescriptor = buildSerialDescriptor(name, PolymorphicKind.SEALED)

    private fun memberFor(type: EntityType?): KSerializer<out T> =
        members[type] ?: newer ?: throw SerializationException("${descriptor.serialName} can't be of type ${type?.value}")

    override fun deserialize(decoder: Decoder): T {
        val item = (decoder as JsonDecoder).decodeJsonElement().jsonObject
        val type = (item["type"] as? JsonPrimitive)?.contentOrNull
        return readItem(memberFor(EntityType.entries.find { it.value == type }), item)
    }

    @Suppress("UNCHECKED_CAST")
    override fun serialize(encoder: Encoder, value: T) = encoder.encodeSerializableValue(memberFor(value.type) as KSerializer<T>, value)
}

private val details = listOf("properties", "metadata")

private fun <T> readItem(reader: DeserializationStrategy<T>, item: JsonObject): T {
    fun fits(part: String, key: String, value: JsonElement) = runCatching {
        wire.decodeFromJsonElement(reader, JsonObject(item - details + (part to JsonObject(mapOf(key to value)))))
    }
        .isSuccess
    return try {
        wire.decodeFromJsonElement(reader, item)
    } catch (_: SerializationException) {
        val sound = details.associateWith { part ->
            JsonObject((item[part] as? JsonObject).orEmpty().filter { (key, value) -> fits(part, key, value) })
        }
        wire.decodeFromJsonElement(reader, JsonObject(item + sound))
    }
}

@Suppress("UNCHECKED_CAST")
fun <E : Entity> E.with(change: JsonObject?): E {
    if (change.isNullOrEmpty() || type == null) return this
    val item = wire.encodeToJsonElement(EntitySerializer, this).jsonObject
    val properties = (item["properties"] as? JsonObject).orEmpty() + change
    return wire.decodeFromJsonElement(EntitySerializer, JsonObject(item + ("properties" to JsonObject(properties)))) as E
}

abstract class Change {
    private val set = linkedMapOf<String, JsonElement>()

    protected fun <T : Any> field(key: String, serializer: KSerializer<T>) =
        object : ReadWriteProperty<Change, T?> {
            override fun getValue(thisRef: Change, property: KProperty<*>): T? =
                set[key]?.takeIf { it != JsonNull }?.let { wire.decodeFromJsonElement(serializer, it) }

            override fun setValue(thisRef: Change, property: KProperty<*>, value: T?) {
                set[key] = if (value == null) JsonNull else wire.encodeToJsonElement(serializer, value)
            }
        }

    fun toJson() = JsonObject(set)
}

internal fun segment(value: String): String = URLEncoder.encode(value, "UTF-8").replace("+", "%20")

internal fun address(path: String, vararg query: Pair<String, Any?>): String {
    fun text(value: Any?): String =
        when (value) {
            is Coded -> value.value
            is List<*> -> value.joinToString(",", transform = ::text)
            else -> value.toString()
        }
    val asked = query.filter { (_, value) -> value != null }.map { (name, value) -> "$name=${segment(text(value))}" }
    return if (asked.isEmpty()) path else path + asked.joinToString("&", prefix = "?")
}
