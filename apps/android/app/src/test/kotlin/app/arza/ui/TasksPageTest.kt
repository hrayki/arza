package app.arza.ui

import app.arza.data.Act
import app.arza.data.TaskEntity
import app.arza.data.TaskProperties
import org.junit.Assert.assertEquals
import org.junit.Test

class TasksPageTest {
    private fun task(id: String, done: Boolean = false) =
        TaskEntity(id = id, title = id, version = 1, createdAt = "", updatedAt = "", properties = TaskProperties(done = done))

    private fun acting(task: TaskEntity) = listOf(Act(failed = "", guess = listOf(task)) { emptyList() })

    private fun rows(tasks: List<TaskEntity>, pending: List<Act> = emptyList()) = rowsOf(tasks, pending).map { it.id to it.properties.done }

    @Test
    fun aTickedTaskIsStruckThroughUntilItLeavesAndNotWhenItIsMovedAfterUndo() {
        val (rent, cake) = listOf(task("rent"), task("cake"))
        assertEquals(listOf("rent" to true, "cake" to false), rows(listOf(rent, cake), acting(task("rent", done = true))))
        assertEquals(listOf("cake" to false), rows(listOf(cake)))
        assertEquals(listOf("rent" to false, "cake" to false), rows(listOf(rent, cake)))
        assertEquals(listOf("cake" to false), rows(listOf(cake)))
    }
}
