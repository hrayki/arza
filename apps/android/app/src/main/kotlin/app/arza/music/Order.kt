package app.arza.music

import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.source.ShuffleOrder
import kotlin.random.Random

fun shuffledFrom(at: Int, picked: List<Boolean>, random: Random = Random.Default): List<Int> {
    val (waiting, others) = picked.indices.filter { it != at }.partition { picked[it] }
    return listOf(at) + waiting + others.shuffled(random)
}

fun played(order: List<Int>, at: Int, picked: List<Boolean>): List<Int> = order.take(order.indexOf(at)).filter { picked[it] }

fun waiting(order: List<Int>, at: Int, picked: List<Boolean>): List<Int> = order.drop(order.indexOf(at) + 1).filter { picked[it] }

fun moves(at: Int, waiting: List<Int>, size: Int): List<Pair<Int, Int>> {
    val now = (0 until size).toMutableList()
    return waiting.asReversed().mapNotNull { one ->
        val from = now.indexOf(one)
        now.removeAt(from)
        val to = now.indexOf(at) + 1
        now.add(to, one)
        (from to to).takeIf { from != to }
    }
}

@UnstableApi
class Mixed(private val order: List<Int>, private val random: Random = Random.Default) : ShuffleOrder {
    private val placeOf = IntArray(order.size).also { places -> order.forEachIndexed { place, index -> places[index] = place } }

    override fun getLength(): Int = order.size

    override fun getNextIndex(index: Int): Int = order.getOrElse(placeOf[index] + 1) { C.INDEX_UNSET }

    override fun getPreviousIndex(index: Int): Int = order.getOrElse(placeOf[index] - 1) { C.INDEX_UNSET }

    override fun getFirstIndex(): Int = order.firstOrNull() ?: C.INDEX_UNSET

    override fun getLastIndex(): Int = order.lastOrNull() ?: C.INDEX_UNSET

    override fun cloneAndInsert(insertionIndex: Int, insertionCount: Int): ShuffleOrder {
        val more = (insertionIndex until insertionIndex + insertionCount).toList()
        if (order.isEmpty()) return Mixed(more.shuffled(random), random)
        val moved = order.map { if (it >= insertionIndex) it + insertionCount else it }
        val after = moved.indexOf(insertionIndex - 1) + 1
        return Mixed(moved.take(after) + more + moved.drop(after), random)
    }

    override fun cloneAndRemove(indexFrom: Int, indexToExclusive: Int): ShuffleOrder {
        val gone = indexToExclusive - indexFrom
        return Mixed(order.filter { it !in indexFrom until indexToExclusive }.map { if (it >= indexToExclusive) it - gone else it }, random)
    }

    override fun cloneAndClear(): ShuffleOrder = Mixed(emptyList(), random)
}
