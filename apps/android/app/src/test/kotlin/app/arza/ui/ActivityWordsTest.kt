package app.arza.ui

import app.arza.data.Activity
import app.arza.data.wire
import java.io.File
import java.time.ZoneOffset
import kotlinx.serialization.Serializable
import org.junit.Assert.assertEquals
import org.junit.Test

class ActivityWordsTest {
    @Serializable private data class Example(val says: String, val of: Activity)

    @Test
    fun whatChangedIsSaidAsOnTheWeb() {
        val examples = wire.decodeFromString<List<Example>>(File("../../../testdata/activity.json").readText())
        for (example in examples) assertEquals(example.says, sayActivity(example.of))
    }

    private fun act(id: Int, thing: String, action: String, type: String = "file", at: String = "2026-05-02T1$id:00:00Z") =
        wire.decodeFromString<Activity>(
            """{"id":"$id","entity_id":"$thing","action":"$action","created_at":"$at","actor_kind":"user","changes":{"type":"$type"}}"""
        )

    @Test
    fun oneThingHasOneRowADayAndManyAlikeAreGathered() {
        val list =
            listOf(act(9, "book", "updated", "book"), act(8, "a", "created"), act(7, "b", "created"), act(6, "c", "created")) +
                listOf(act(5, "d", "created"), act(4, "book", "updated", "book"), act(3, "e", "deleted", at = "2026-05-01T09:00:00Z"))
        val said =
            arrangeActivity(list, ZoneOffset.UTC).map { (day, rows) ->
                "$day " +
                    rows.joinToString { row ->
                        when (row) {
                            is ActivityRow.Thing -> row.acts.joinToString("+") { it.id }
                            is ActivityRow.Many -> row.alike.joinToString("", "[", "]") { it.id }
                        }
                    }
            }
        assertEquals(listOf("2026-05-02 9+4, [8765]", "2026-05-01 3"), said)
    }
}
