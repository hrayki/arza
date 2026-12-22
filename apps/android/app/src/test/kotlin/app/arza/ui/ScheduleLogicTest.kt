package app.arza.ui

import app.arza.data.EntityChange
import app.arza.data.EventEntity
import app.arza.data.EventProperties
import app.arza.data.Repeat
import app.arza.data.with
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ScheduleLogicTest {
    private val paris = ZoneId.of("Europe/Paris")
    private val standup =
        EventEntity(
            id = "e1",
            title = "Standup",
            version = 4,
            properties =
                EventProperties(
                    start = "2026-01-05T09:00:00+01:00",
                    end = "2026-01-05T09:15:00+01:00",
                    location = "Room 4",
                    remindMinutesBefore = 45,
                    repeat = Repeat.Weekly,
                    repeatEvery = 1,
                ),
        )
    private val opened = EventForm.from(standup, paris)

    @Test
    fun savingAnEventSendsOnlyWhatWasChanged() {
        assertNull(opened.changesTo(opened, paris))
        assertEquals(EntityChange(title = "Daily standup"), opened.changesTo(opened.copy(title = "Daily standup "), paris))
        val cleared = opened.changesTo(opened.copy(location = " ", remind = null), paris)
        assertEquals(EntityChange(properties = JsonObject(mapOf("location" to JsonNull, "remind_minutes_before" to JsonNull))), cleared)
        val later = opened.changesTo(opened.copy(startTime = "10:00", endTime = "10:15"), paris)
        assertEquals("2026-01-05T10:00:00+01:00", standup.with(later?.properties).properties.start)
    }

    @Test
    fun anEventTheServerMadeAsAskedHasNothingLeftToSend() {
        val timed = EventForm.blank(LocalDate.of(2026, 3, 1), LocalTime.of(23, 30)).copy(title = "Dinner", notes = "Bring wine\n")
        val backwards =
            timed.copy(startDate = "2026-03-29", endDate = "2026-03-29", endTime = "01:00", repeat = Repeat.Weekly, remind = null)
        for (form in listOf(timed, backwards, timed.switched(allDay = true))) {
            val made = EventEntity(id = "e3", title = form.title, body = form.notes, properties = form.properties(paris))
            assertNull(EventForm.from(made, paris).changesTo(form, paris))
        }
    }

    @Test
    fun aMultiDayAllDayEventKeepsItsLastDay() {
        val trip = EventEntity(id = "e2", properties = EventProperties(allDay = true, startDate = "2026-02-10", endDate = "2026-02-12"))
        val form = EventForm.from(trip, paris)
        assertEquals(EventProperties(allDay = true, startDate = "2026-02-10", endDate = "2026-02-12"), form.properties(paris))
    }

    @Test
    fun aNewEventIsRemindedOfUnlessSwitchedOffAndAllDayKeepsWhatWasChosen() {
        val timed = EventForm.blank(LocalDate.of(2026, 3, 1), LocalTime.of(15, 0))
        assertEquals(30, timed.properties(paris).remindMinutesBefore)
        val switched = listOf(null, 0, 10, 30, 45, 60, 1440).associateWith { timed.copy(remind = it).switched(allDay = true).remind }
        assertEquals(mapOf(null to null, 0 to 0, 10 to 0, 30 to 0, 45 to 45, 60 to 0, 1440 to 1440), switched)
        val allDay = EventForm.blank(LocalDate.of(2026, 3, 1))
        assertEquals(
            mapOf(null to null, 0 to 30, 1440 to 1440),
            listOf(null, 0, 1440).associateWith { allDay.copy(remind = it).switched(false).remind },
        )
    }

    @Test
    fun anEventLeftUnfinishedKeepsWhatElseChangedMeanwhile() {
        val typed = opened.copy(title = "Standup, short", notes = "Bring the list")
        val movedElsewhere = opened.copy(startDate = "2026-01-06", endDate = "2026-01-06", location = "Room 5")
        assertEquals(
            movedElsewhere.copy(title = "Standup, short", notes = "Bring the list"),
            movedElsewhere.withChanges(before = opened, after = typed),
        )
    }
}
