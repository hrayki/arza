package app.arza.ui

import app.arza.data.TitleStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReadingPlaceTest {
    private val saved = mutableListOf<Pair<Int, Boolean>>()
    private val place = ReadingPlace { readTo, begins -> saved += readTo to begins }

    @Test
    fun aPlaceIsOnlySavedAfterAScrollMadeByHand() {
        place.known(40, TitleStatus.InProgress)
        place.seen(12, byHand = false)
        place.keep()
        assertEquals(emptyList<Any>(), saved)
        place.seen(44, byHand = true)
        place.keep()
        place.keep()
        assertEquals(listOf(44 to false), saved)
    }

    @Test
    fun readingFurtherOnAnotherDeviceIsNotUndoneByAScrollFromBefore() {
        assertEquals(20, place.known(20, TitleStatus.InProgress))
        place.seen(25, byHand = true)
        assertEquals(80, place.known(80, TitleStatus.InProgress))
        place.keep()
        assertEquals(emptyList<Any>(), saved)
        place.seen(82, byHand = true)
        place.keep()
        assertEquals(listOf(82 to false), saved)
    }

    @Test
    fun theAnswerToItsOwnSaveDoesNotStopTheNextOne() {
        place.known(0, TitleStatus.Want)
        place.seen(10, byHand = true)
        place.keep()
        place.seen(15, byHand = true)
        assertNull(place.known(10, TitleStatus.InProgress))
        place.keep()
        assertEquals(listOf(10 to true, 15 to false), saved)
    }

    @Test
    fun aGlanceDoesNotBeginAnArticleAndAFinishedOneIsLeftAlone() {
        place.known(0, TitleStatus.Want)
        place.seen(2, byHand = true)
        place.keep()
        assertNull(place.known(100, TitleStatus.Done))
        place.seen(30, byHand = true)
        place.keep()
        assertEquals(emptyList<Any>(), saved)
    }
}
