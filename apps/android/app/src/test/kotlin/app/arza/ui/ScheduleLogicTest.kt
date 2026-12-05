package app.arza.ui

import app.arza.data.EntityDetail
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class ScheduleLogicTest {
    private val paris = ZoneId.of("Europe/Paris")

    @Test
    fun savingARepeatingEventKeepsTheSeriesStartWhicheverOccurrenceWasOpened() {
        val series =
            EntityDetail(
                id = "e1",
                type = "event",
                title = "Standup",
                version = 4,
                properties =
                    buildJsonObject {
                        put("all_day", false)
                        put("start", "2026-01-05T09:00:00+01:00")
                        put("end", "2026-01-05T09:15:00+01:00")
                        put("repeat", "weekly")
                        put("repeat_every", 1)
                    },
            )
        val sent = EventForm.from(series, paris).copy(title = "Daily standup").properties(paris)
        assertEquals(JsonPrimitive("2026-01-05T09:00:00+01:00"), sent["start"])
        assertEquals(JsonPrimitive("2026-01-05T09:15:00+01:00"), sent["end"])
        assertEquals(JsonPrimitive("weekly"), sent["repeat"])
        assertEquals(JsonNull, sent["repeat_until"])
    }

    @Test
    fun aMultiDayAllDayEventKeepsItsLastDay() {
        val trip =
            EntityDetail(
                id = "e2",
                type = "event",
                title = "Trip",
                properties =
                    buildJsonObject {
                        put("all_day", true)
                        put("start_date", "2026-02-10")
                        put("end_date", "2026-02-12")
                    },
            )
        val sent = EventForm.from(trip, paris).properties(paris)
        assertEquals(JsonPrimitive("2026-02-10"), sent["start_date"])
        assertEquals(JsonPrimitive("2026-02-12"), sent["end_date"])
    }

    @Test
    fun clearingAFieldOnAnEventSendsNullButANewEventLeavesItOut() {
        val form = EventForm.blank(LocalDate.of(2026, 3, 1)).copy(title = "Dentist", location = "  ")
        assertEquals(JsonNull, form.properties(paris)["location"])
        assertFalse("location" in form.properties(paris, forCreate = true))
    }

    @Test
    fun quickAddReadsDateTimePriorityAndRepeatLikeTheWeb() {
        val today = LocalDate.of(2026, 12, 3)
        val t = parseQuickAdd("Pay rent tomorrow at 5pm !high every month", today)
        assertEquals("Pay rent", t.title)
        assertEquals(JsonPrimitive("2026-12-04"), t.properties["due_date"])
        assertEquals(JsonPrimitive("17:00"), t.properties["due_time"])
        assertEquals(JsonPrimitive("high"), t.properties["priority"])
        assertEquals(JsonPrimitive("monthly"), t.properties["repeat"])

        val friday = parseQuickAdd("Call mum friday", today)
        assertEquals("Call mum", friday.title)
        assertEquals(JsonPrimitive("2026-12-04"), friday.properties["due_date"])
    }
}
