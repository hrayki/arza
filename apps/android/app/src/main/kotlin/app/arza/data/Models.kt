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
    val version: Int = 1,
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class EntityDetail(
    val id: String,
    val type: String,
    val title: String = "",
    val body: String? = null,
    @SerialName("parent_id") val parentId: String? = null,
    val properties: JsonObject = JsonObject(emptyMap()),
    val metadata: JsonObject = JsonObject(emptyMap()),
    val locked: Boolean = false,
    val version: Int = 1,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class RelationItem(
    val id: String = "",
    @SerialName("source_id") val sourceId: String = "",
    @SerialName("target_id") val targetId: String = "",
    val type: String = "",
    val position: Double? = null,
    val label: String = "",
)

@Serializable data class EntityEnvelope(val entity: EntityDetail, val relations: List<RelationItem> = emptyList())

@Serializable
data class LinkedItem(
    @SerialName("relation_type") val relationType: String = "",
    val direction: String = "",
    val label: String = "",
    val item: EntitySummary,
)

@Serializable
data class EntityLinks(
    val relations: List<LinkedItem> = emptyList(),
    val backlinks: List<EntitySummary> = emptyList(),
)

@Serializable
data class ScheduleItem(
    val id: String,
    val kind: String,
    val title: String,
    val date: String = "",
    val start: String = "",
    val end: String = "",
    @SerialName("all_day") val allDay: Boolean = false,
    @SerialName("due_time") val dueTime: String = "",
    val done: Boolean = false,
    val priority: String = "",
    val location: String = "",
    val repeat: String = "",
    val properties: JsonObject = JsonObject(emptyMap()),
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
    @SerialName("entity_id") val entityId: String? = null,
    @SerialName("actor_kind") val actorKind: String = "",
    @SerialName("actor_label") val actorLabel: String = "",
    val action: String = "",
    val changes: JsonObject = JsonObject(emptyMap()),
    @SerialName("undone_at") val undoneAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class PhotoItem(
    val id: String,
    val title: String = "",
    val kind: String = "image",
    @SerialName("taken_at") val takenAt: String = "",
    val width: Int = 0,
    val height: Int = 0,
    val duration: Double = 0.0,
    @SerialName("album_id") val albumId: String? = null,
    val favourite: Boolean = false,
    val thumb: Boolean = false,
    val version: String = "",
    val locked: Boolean = false,
)

@Serializable
data class PhotoAlbum(
    val id: String,
    val title: String = "",
    @SerialName("parent_id") val parentId: String? = null,
    val count: Int = 0,
    @SerialName("cover_id") val coverId: String? = null,
    @SerialName("cover_version") val coverVersion: String = "",
)

@Serializable
data class PhotosPage(
    @SerialName("root_id") val rootId: String = "",
    val photos: List<PhotoItem> = emptyList(),
    val albums: List<PhotoAlbum> = emptyList(),
    val years: List<Int> = emptyList(),
    val total: Int = 0,
    @SerialName("next_cursor") val nextCursor: String = "",
)

@Serializable
data class UpNextItem(
    val item: EntitySummary,
    @SerialName("next_episode") val nextEpisode: EntitySummary? = null,
    val watched: Int = 0,
    val total: Int = 0,
    val remaining: Int = 0,
    val aired: String = "",
    val series: UpNextSeries? = null,
)

@Serializable
data class UpNextSeries(
    val id: String,
    val title: String = "",
    val position: Double = 0.0,
    val label: String = "",
    val done: Int = 0,
    val total: Int = 0,
) {
    val number: String
        get() =
            when {
                label.isBlank() -> "#" + if (position % 1.0 == 0.0) position.toLong().toString() else position.toString()
                label.all { it.isDigit() } -> "#$label"
                else -> label
            }
}

@Serializable
data class CatalogResult(
    val provider: String = "",
    val id: String = "",
    val kind: String = "",
    val title: String = "",
    val year: String = "",
    val image: String = "",
    val byline: String = "",
    val overview: String = "",
)

@Serializable data class AddTitleResponse(val entity: EntityDetail, val existed: Boolean = false)

@Serializable data class RefreshResult(val added: Int = 0, @SerialName("air_status") val airStatus: String = "")

@Serializable data class ArticleCopyResponse(val html: String = "")

@Serializable
data class TrackListenStat(
    @SerialName("track_id") val trackId: String = "",
    val title: String = "",
    val artist: String = "",
    val plays: Int = 0,
)

@Serializable
data class ArtistListenStat(
    @SerialName("artist_id") val artistId: String = "",
    val name: String = "",
    val plays: Int = 0,
)

@Serializable
data class MusicStatsSummary(
    @SerialName("total_plays") val totalPlays: Int = 0,
    @SerialName("total_seconds") val totalSeconds: Double = 0.0,
    @SerialName("unique_tracks") val uniqueTracks: Int = 0,
    @SerialName("top_tracks") val topTracks: List<TrackListenStat> = emptyList(),
    @SerialName("top_artists") val topArtists: List<ArtistListenStat> = emptyList(),
)

@Serializable
data class SessionInfo(
    val id: String,
    @SerialName("user_agent") val userAgent: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("last_seen_at") val lastSeenAt: String = "",
    val current: Boolean = false,
)

@Serializable data class UploadResult(val entity: EntityDetail, val duplicate: Boolean = false)

@Serializable
data class SeriesItemEntry(
    val item: EntitySummary,
    val position: Double = 0.0,
    val label: String = "",
)

@Serializable
data class SeriesView(
    val series: EntitySummary,
    val kind: String = "",
    val collapse: Boolean = false,
    val items: List<SeriesItemEntry> = emptyList(),
    val done: Int = 0,
    val total: Int = 0,
)

@Serializable
data class ItemSeriesContext(
    val series: EntitySummary,
    val kind: String = "",
    val index: Int = 0,
    val total: Int = 0,
    val done: Int = 0,
    val label: String = "",
    val prev: SeriesItemEntry? = null,
    val next: SeriesItemEntry? = null,
    val items: List<SeriesItemEntry> = emptyList(),
)
