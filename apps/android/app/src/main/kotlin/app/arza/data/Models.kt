package app.arza.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

@Serializable data class LoginRequest(val username: String, val password: String)

@Serializable
data class LoginResponse(
    val username: String = "",
    val token: String = "",
    @SerialName("two_factor") val twoFactor: Boolean = false,
    @SerialName("challenge_token") val challengeToken: String = "",
)

@Serializable data class TotpRequest(@SerialName("challenge_token") val challengeToken: String, val code: String)

@Serializable
data class EntitySummary(
    val id: String,
    val type: String,
    val title: String = "",
    @SerialName("parent_id") val parentId: String? = null,
    val properties: JsonObject = JsonObject(emptyMap()),
    val metadata: JsonObject = JsonObject(emptyMap()),
    val locked: Boolean = false,
    val builtin: String = "",
    val snippet: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class EntityDetail(
    val id: String,
    val type: String,
    val title: String = "",
    val body: String? = null,
    val properties: JsonObject = JsonObject(emptyMap()),
    val metadata: JsonObject = JsonObject(emptyMap()),
    val locked: Boolean = false,
)

@Serializable data class EntityEnvelope(val entity: EntityDetail)

@Serializable
data class ScheduleItem(
    val id: String,
    val kind: String,
    val title: String,
    val date: String = "",
    val start: String = "",
    @SerialName("due_time") val dueTime: String = "",
    val done: Boolean = false,
    val repeat: String = "",
)

@Serializable data class PushDevice(val token: String, val name: String = "")

@Serializable
data class AppNotification(
    val id: String,
    val kind: String = "",
    val title: String = "",
    val body: String = "",
    @SerialName("entity_id") val entityId: String? = null,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("read_at") val readAt: String? = null,
)

@Serializable
data class ActivityEntry(
    val id: String,
    @SerialName("actor_kind") val actorKind: String = "",
    @SerialName("actor_label") val actorLabel: String = "",
    val action: String = "",
    val changes: JsonObject = JsonObject(emptyMap()),
    @SerialName("undone_at") val undoneAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
)
