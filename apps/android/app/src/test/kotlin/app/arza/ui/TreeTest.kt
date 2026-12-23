package app.arza.ui

import app.arza.data.FolderEntity
import app.arza.data.NoteEntity
import org.junit.Assert.assertEquals
import org.junit.Test

class TreeTest {
    private fun folder(id: String, parent: String? = null) =
        FolderEntity(id = id, title = id, parentId = parent, version = 1, createdAt = "", updatedAt = "")

    private fun note(id: String, parent: String? = null, version: Int = 1) =
        NoteEntity(id = id, title = id, parentId = parent, version = version, createdAt = "", updatedAt = "")

    private fun rows(tree: List<Branch>) = tree.map { "${" ".repeat(it.depth)}${it.item.id}" }

    @Test
    fun aNoteThatWasMovedShowsOnceWhereItIsNowWhicheverListIsAskedAgainFirst() {
        val folders = listOf(folder("House"), folder("Work"), folder("Plans", "House"))
        val all = setOf("House", "Work", "Plans")
        val intoHouse = treeOf(folders, all, listOf(note("list"), note("other")), mapOf("House" to listOf(note("list", "House", 2))))
        assertEquals(listOf("House", " Plans", " list", "Work", "other"), rows(intoHouse))
        val outOfHouse = treeOf(folders, all, listOf(note("list", null, 3)), mapOf("House" to listOf(note("list", "House", 2))))
        assertEquals(listOf("House", " Plans", "Work", "list"), rows(outOfHouse))
        val between = mapOf("Work" to listOf(note("list", "Work", 4)), "Plans" to listOf(note("list", "Plans", 3)))
        assertEquals(listOf("House", " Plans", "Work", " list"), rows(treeOf(folders, all, emptyList(), between)))
    }

    @Test
    fun whatWasInAFolderThatIsGoneOrFoldedDoesNotShowAtTheTop() {
        val left = mapOf("Gone" to listOf(note("a", "Gone")), "House" to listOf(note("b", "House")))
        assertEquals(listOf("House"), rows(treeOf(listOf(folder("House")), setOf("Gone"), emptyList(), left)))
    }
}
