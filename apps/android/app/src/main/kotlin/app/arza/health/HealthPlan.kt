package app.arza.health

import app.arza.data.EntitySummary
import java.time.OffsetDateTime
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull

data class Change(val id: String?, val date: String, val properties: JsonObject)

object HealthPlan {
    fun plan(existing: List<EntitySummary>, values: Map<String, JsonObject>): List<Change> {
        val byDate = linkedMapOf<String, EntitySummary>()
        for (e in existing) {
            val date = (e.properties["date"] as? JsonPrimitive)?.contentOrNull ?: continue
            byDate.putIfAbsent(date, e)
        }
        return values.mapNotNull { (date, props) ->
            val cur = byDate[date] ?: return@mapNotNull Change(null, date, JsonObject(props + ("date" to JsonPrimitive(date))))
            val diff = props.filter { (k, v) -> !same(cur.properties[k], v) }
            if (diff.isEmpty()) null else Change(cur.id, date, JsonObject(diff))
        }
    }

    private fun same(old: JsonElement?, new: JsonElement): Boolean {
        val a = old as? JsonPrimitive ?: return false
        val b = new as? JsonPrimitive ?: return false
        if (!b.isString) return a.doubleOrNull != null && a.doubleOrNull == b.doubleOrNull
        val ta = runCatching { OffsetDateTime.parse(a.content).toInstant() }.getOrNull()
        val tb = runCatching { OffsetDateTime.parse(b.content).toInstant() }.getOrNull()
        return if (ta != null && tb != null) ta == tb else a.content == b.content
    }
}
