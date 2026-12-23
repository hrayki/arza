package app.arza.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class FollowingTest {
    private val following = Following("c", 2)

    private fun settled(photos: String, on: Int): String {
        val moved =
            following.settled(on, photos.getOrNull(on)?.takeIf { it != '.' }?.toString()) { id -> photos.indexOf(id).takeIf { it >= 0 } }
        return "${following.photo}${moved ?: ""}"
    }

    @Test
    fun aPhotoThatArrivesAfterItsPageIsTheOneShown() {
        assertEquals("c", settled("abc...", 4))
        assertEquals("c", settled("ab....", 4))
        assertEquals("e", settled("abcdef", 4))
        assertEquals("e3", settled("bcdef", 4))
        assertEquals("e", settled("bcdef", 3))
    }

    @Test
    fun theShownPhotoIsFollowedWhenOthersComeAndGo() {
        assertEquals("c1", settled("bcdef", 2))
        assertEquals("c3", settled("xbycdef", 1))
        assertEquals("e", settled("xbycdef", 5))
    }

    @Test
    fun theNextOneIsShownWhenItIsDeleted() {
        assertEquals("d", settled("abdef", 2))
        assertEquals("d3", settled("xabdef", 2))
    }

    @Test
    fun theOneBeforeIsShownWhenTheLastIsDeleted() {
        assertEquals("c", settled("ab", 2))
        assertEquals("b", settled("ab", 1))
    }
}
