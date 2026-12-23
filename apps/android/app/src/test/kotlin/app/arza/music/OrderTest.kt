package app.arza.music

import org.junit.Assert.assertEquals
import org.junit.Test

class OrderTest {
    private class Queue(val songs: String, val at: Int, val mixed: Mixed? = null) {
        val picked = songs.map { it.isUpperCase() }
        val order =
            mixed?.let { m -> generateSequence(m.firstIndex) { m.getNextIndex(it).takeIf { next -> next >= 0 } }.toList() }
                ?: songs.indices.toList()
        val says = order.joinToString("") { songs[it].toString() }
        val now = songs[at]

        fun playNext(song: Char) = Queue(songs.take(at + 1) + song + songs.drop(at + 1), at, mixed?.cloneAndInsert(at + 1, 1) as Mixed?)

        fun jumpTo(song: Char) = Queue(songs, songs.indexOf(song), mixed)

        private fun withoutPlayed(): Queue =
            played(order, at, picked).sortedDescending().fold(this) { queue, i ->
                Queue(
                    queue.songs.removeRange(i, i + 1),
                    if (i < queue.at) queue.at - 1 else queue.at,
                    queue.mixed?.cloneAndRemove(i, i + 1) as Mixed?,
                )
            }

        fun shuffle() = withoutPlayed().run { Queue(songs, at, Mixed(shuffledFrom(at, picked))) }

        fun inOrder(): Queue {
            val left = withoutPlayed()
            val list = left.songs.toMutableList()
            moves(left.at, waiting(left.order, left.at, left.picked), list.size).forEach { (from, to) -> list.add(to, list.removeAt(from)) }
            return Queue(list.joinToString(""), list.indexOf(left.now))
        }
    }

    private fun sorted(text: String) = text.toList().sorted().joinToString("")

    private val atC = Queue("abcde", 2)

    @Test
    fun shuffleKeepsWhatWasPickedToPlayNextAndPutsItBackThere() {
        val mixed = atC.playNext('Y').playNext('X').shuffle()
        assertEquals("cXY", mixed.says.take(3))
        assertEquals("abde", sorted(mixed.says.drop(3)))
        assertEquals("abcXYde", mixed.inOrder().says)
        assertEquals('c', mixed.inOrder().now)
    }

    @Test
    fun aSongPickedWhileMixedPlaysNextAndStaysWhereTheListIsWhenPutInOrder() {
        val mixed = atC.shuffle()
        val there = mixed.jumpTo(mixed.says[3]).playNext('X')
        assertEquals("X", there.says.substringAfter(there.now).take(1))
        val back = there.inOrder()
        assertEquals("X", back.says.substringAfter(back.now).take(1))
        assertEquals("abcde", back.says.replace("X", ""))
    }

    @Test
    fun aPickedSongThatHasPlayedDoesNotComeBack() {
        val after = atC.playNext('X').jumpTo('d')
        assertEquals("abcde", sorted(after.shuffle().says))
        assertEquals('d', after.shuffle().now)
        assertEquals("abcde", after.shuffle().jumpTo('d').inOrder().says)
    }

    @Test
    fun shuffleWhileAPickedSongPlaysGoesOnFromIt() {
        val playing = atC.playNext('Y').playNext('X').jumpTo('X')
        assertEquals("XY", playing.shuffle().says.take(2))
        assertEquals("abcXYde", playing.shuffle().inOrder().says)
    }
}
