package app.arza.ui

import app.arza.data.Priority
import app.arza.data.Repeat
import app.arza.data.TaskProperties
import java.io.File
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

@Serializable
private data class Example(
    val typed: String,
    val day: String? = null,
    val title: String,
    @SerialName("due_date") val dueDate: String? = null,
    @SerialName("due_time") val dueTime: String? = null,
    val priority: Priority? = null,
    val repeat: Repeat? = null,
    @SerialName("repeat_every") val repeatEvery: Int? = null,
)

@Serializable private data class Examples(val now: String, val examples: List<Example>)

class QuickAddTest {
    private val paris = ZoneId.of("Europe/Paris")

    @Test
    fun quickAddReadsWhatTheWebReads() {
        val (now, examples) = Json.decodeFromString<Examples>(File("../../../testdata/quick-add.json").readText())
        assertTrue(examples.isNotEmpty())
        for (example in examples) {
            val read = parseQuickAdd(example.typed, LocalDateTime.parse(now), paris, example.day?.let(LocalDate::parse))
            val expected =
                TaskProperties(
                    dueDate = example.dueDate,
                    dueTime = example.dueTime,
                    timeZone = example.dueTime?.let { "Europe/Paris" },
                    priority = example.priority,
                    repeat = example.repeat,
                    repeatEvery = example.repeatEvery,
                )
            assertEquals(example.typed, example.title to expected, read.title to read.properties)
        }
    }
}
