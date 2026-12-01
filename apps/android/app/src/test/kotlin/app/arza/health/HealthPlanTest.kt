package app.arza.health

import app.arza.data.EntitySummary
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Test

class HealthPlanTest {
    private fun day(id: String, props: String) =
        EntitySummary(id = id, type = "health_day", properties = Json.parseToJsonElement(props).jsonObject)

    private fun values(props: String): JsonObject = Json.parseToJsonElement(props).jsonObject

    @Test
    fun aDayAlreadyStoredIsUpdatedNotCreatedAgain() {
        val stored =
            listOf(
                day("a", """{"date":"2026-11-30","steps":4000,"sleep_start":"2026-11-29T23:10:00Z","source":"Health Connect"}"""),
                day("b", """{"date":"2026-11-29","steps":9000,"resting_heart_rate":58}"""),
            )
        val changes =
            HealthPlan.plan(
                stored,
                mapOf(
                    "2026-11-29" to values("""{"steps":9000,"resting_heart_rate":58}"""),
                    "2026-11-30" to values("""{"steps":6500,"sleep_start":"2026-11-29T23:10Z"}"""),
                    "2026-12-01" to values("""{"steps":120}"""),
                ),
            )
        assertEquals(
            listOf(
                Change("a", "2026-11-30", values("""{"steps":6500}""")),
                Change(null, "2026-12-01", values("""{"steps":120,"date":"2026-12-01"}""")),
            ),
            changes,
        )
    }
}
