package app.arza.ui

import app.arza.data.EventEntity
import app.arza.data.EventProperties
import app.arza.data.Priority
import app.arza.data.Repeat
import app.arza.data.TaskProperties
import app.arza.data.with
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.serialization.json.JsonNull
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ScheduleLogicTest {
    private val paris = ZoneId.of("Europe/Paris")

    @Test
    fun savingARepeatingEventKeepsTheSeriesStartWhicheverOccurrenceWasOpened() {
        val series =
            EventEntity(
                id = "e1",
                title = "Standup",
                version = 4,
                properties =
                    EventProperties(
                        start = "2026-01-05T09:00:00+01:00",
                        end = "2026-01-05T09:15:00+01:00",
                        repeat = Repeat.Weekly,
                        repeatEvery = 1,
                    ),
            )
        val sent = EventForm.from(series, paris).copy(title = "Daily standup").change(paris)
        assertEquals(series.properties, series.with(sent).properties)
        assertEquals(JsonNull, sent["repeat_until"])
    }

    @Test
    fun aMultiDayAllDayEventKeepsItsLastDay() {
        val trip =
            EventEntity(
                id = "e2",
                title = "Trip",
                properties = EventProperties(allDay = true, startDate = "2026-02-10", endDate = "2026-02-12"),
            )
        assertEquals(trip.properties, trip.with(EventForm.from(trip, paris).change(paris)).properties)
    }

    @Test
    fun clearingAFieldOnAnEventSendsNullButANewEventLeavesItOut() {
        val form = EventForm.blank(LocalDate.of(2026, 3, 1)).copy(title = "Dentist", location = "  ")
        assertEquals(JsonNull, form.change(paris)["location"])
        assertNull(form.properties(paris).location)
    }

    @Test
    fun quickAddReadsDateTimePriorityAndRepeatLikeTheWeb() {
        val today = LocalDate.of(2026, 12, 3)
        val rent = parseQuickAdd("Pay rent tomorrow at 5pm !high every month", today, paris)
        assertEquals("Pay rent", rent.title)
        assertEquals(
            TaskProperties(
                dueDate = "2026-12-04",
                dueTime = "17:00",
                timeZone = "Europe/Paris",
                priority = Priority.High,
                repeat = Repeat.Monthly,
            ),
            rent.properties,
        )

        val friday = parseQuickAdd("Call mum friday", today, paris)
        assertEquals("Call mum", friday.title)
        assertEquals(TaskProperties(dueDate = "2026-12-04"), friday.properties)
    }

    @Test
    fun quickAddSendsADateThatDoesNotExistForTheServerToRefuse() {
        assertEquals(TaskProperties(dueDate = "2026-02-30"), parseQuickAdd("Pay rent 2026-02-30").properties)
    }
}
