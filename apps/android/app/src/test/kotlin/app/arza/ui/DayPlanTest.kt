package app.arza.ui

import app.arza.data.Home
import app.arza.data.wire
import java.io.File
import java.time.Instant
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.decodeFromJsonElement
import org.junit.Assert.assertEquals
import org.junit.Test

class DayPlanTest {
    @Serializable
    private data class Day(
        val name: String,
        val zone: String,
        val now: String,
        val schedule: List<JsonObject>,
        val overdue: List<JsonObject>,
        val day: String,
        val lines: List<List<String>>,
        val late: List<List<String>>,
        val coming: List<List<String>>,
    )

    @Serializable private data class Days(val days: List<Day>)

    private val times = setOf("start", "end", "date")

    private fun item(written: JsonObject) = JsonObject(written - times + ("id" to written.getValue("title")))

    private fun answer(day: Day): Home {
        val schedule = day.schedule.map { JsonObject(it.filterKeys(times::contains) + ("item" to item(it))) }
        val home =
            mapOf(
                "time_zone" to JsonPrimitive(day.zone),
                "schedule" to JsonArray(schedule),
                "overdue" to JsonArray(day.overdue.map(::item)),
            )
        return wire.decodeFromJsonElement(JsonObject(home))
    }

    private fun Line.said() = hint.ifEmpty { if (state == LineState.Over || state == LineState.Late) state.name.lowercase() else "" }

    @Test
    fun theDayReadsTheSameAsOnTheWeb() {
        for (day in wire.decodeFromString<Days>(File("../../../testdata/day.json").readText()).days) {
            val plan = dayPlan(answer(day), Instant.parse(day.now))
            assertEquals(day.name, day.day, plan.day.toString())
            assertEquals(day.name, day.lines, plan.lines.map { listOf(it.time, it.item.title, it.until, it.said()) })
            assertEquals(day.name, plan.lines.size, plan.lines.distinctBy { it.key }.size)
            assertEquals(day.name, day.late, plan.overdue.map { listOf(it.due, it.task.title) })
            assertEquals(day.name, day.coming, plan.coming.map { listOf(it.day, it.time, it.item.title) })
        }
    }
}
