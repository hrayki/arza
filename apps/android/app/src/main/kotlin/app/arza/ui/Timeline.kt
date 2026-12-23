package app.arza.ui

import androidx.compose.foundation.layout.Row
import app.arza.data.PhotoItem
import app.arza.data.PhotoMonth
import java.time.LocalDate
import kotlin.math.roundToInt

private const val USUAL_SHAPE = 1.3f
private const val FEW = 80
private const val SCATTERED = 8
const val TOGETHER = "together"

data class Measures(val width: Int, val gap: Int, val wanted: Int, val heading: Int, val label: Int)

class PhotoCell(val photo: PhotoItem, val width: Int, val begins: LocalDate?)

sealed interface PhotoLine {
    val key: String
    val height: Int

    class Month(override val key: String, override val height: Int, val count: Int) : PhotoLine

    class Row(override val key: String, override val height: Int, val cells: List<PhotoCell>, val labelled: Boolean) : PhotoLine

    class Waiting(override val key: String, override val height: Int, val at: Int) : PhotoLine
}

sealed interface MonthPart {
    val month: String
    val size: Int
    val height: Int

    fun line(at: Int): PhotoLine

    fun top(line: Int): Int

    fun at(y: Int): Int
}

class LaidMonth(override val month: String, val lines: List<PhotoLine>) : MonthPart {
    private val tops = lines.runningFold(0) { top, line -> top + line.height }.toIntArray()

    override val size: Int
        get() = lines.size

    override val height: Int
        get() = tops.last()

    override fun line(at: Int) = lines[at]

    override fun top(line: Int) = tops[line]

    override fun at(y: Int): Int = tops.binarySearch(y, 0, lines.size).let { if (it >= 0) it else -it - 2 }.coerceIn(0, lines.lastIndex)
}

class WaitingMonth(override val month: String, val count: Int, private val m: Measures) : MonthPart {
    private val high = m.wanted + m.gap + m.label / 2

    override val size = 1 + guessed(count, m)

    override val height = top(size)

    override fun line(at: Int) =
        if (at == 0) PhotoLine.Month("month $month", m.heading, count) else PhotoLine.Waiting("waiting $month ${at - 1}", high, at - 1)

    override fun top(line: Int) = if (line == 0) 0 else m.heading + (line - 1) * high

    override fun at(y: Int): Int = if (y < m.heading) 0 else (1 + (y - m.heading) / high).coerceIn(0, size - 1)
}

private fun guessed(count: Int, m: Measures): Int {
    val inRow = maxOf(1, (m.width / (USUAL_SHAPE * m.wanted + m.gap)).roundToInt())
    return (count + inRow - 1) / inRow
}

fun layMonth(month: String, photos: List<PhotoItem>, m: Measures, dayOf: (PhotoItem) -> LocalDate?): LaidMonth {
    val lines = mutableListOf<PhotoLine>(PhotoLine.Month("month $month", m.heading, photos.size))
    var day: LocalDate? = null
    for (row in justified(photos.map(::shapeOf), m.width.toFloat(), m.gap.toFloat(), m.wanted.toFloat())) {
        val own = photos.subList(row.from, row.from + row.count)
        val full = row.from + row.count < photos.size || row.height != m.wanted.toFloat()
        var left = 0f
        val cells = own.mapIndexed { at, photo ->
            val its = dayOf(photo)
            val begins = its.takeIf { it != day }
            if (begins != null) day = its
            val from = left.roundToInt()
            left += shapeOf(photo) * row.height
            val to = if (full && at == own.lastIndex) m.width else left.roundToInt()
            left += m.gap
            PhotoCell(photo, (to - from).coerceAtLeast(1), begins)
        }
        val labelled = cells.any { it.begins != null }
        lines += PhotoLine.Row("photo $month ${own[0].id}", row.height.roundToInt() + m.gap + if (labelled) m.label else 0, cells, labelled)
    }
    return LaidMonth(month, lines)
}

class Timeline(val parts: List<MonthPart>) {
    private val firsts = parts.runningFold(0) { at, part -> at + part.size }.toIntArray()
    private val tops = parts.runningFold(0) { top, part -> top + part.height }.toIntArray()

    val size: Int
        get() = firsts.last()

    val height: Int
        get() = tops.last()

    private fun partOf(starts: IntArray, at: Int): Int =
        starts.binarySearch(at, 0, parts.size).let { if (it >= 0) it else -it - 2 }.coerceIn(0, parts.lastIndex)

    fun part(line: Int): MonthPart = parts[partOf(firsts, line)]

    fun line(at: Int): PhotoLine = partOf(firsts, at).let { parts[it].line(at - firsts[it]) }

    fun top(line: Int): Int = partOf(firsts, line).let { tops[it] + parts[it].top(line - firsts[it]) }

    fun topOf(part: Int): Int = tops[part]

    fun first(part: Int): Int = firsts[part]

    fun partAt(y: Int): Int = partOf(tops, y)

    fun lineAt(y: Int): Pair<Int, Int> {
        val part = partAt(y)
        val line = parts[part].at(y - tops[part])
        return firsts[part] + line to (y - tops[part] - parts[part].top(line)).coerceAtLeast(0)
    }

    fun waitingFor(month: String): Int? = parts.indexOfFirst { it is WaitingMonth && it.month == month }.takeIf { it >= 0 }?.let(::first)

    fun find(photo: String): Int? {
        parts.forEachIndexed { at, part ->
            val line =
                (part as? LaidMonth)?.lines.orEmpty().indexOfFirst {
                    it is PhotoLine.Row && it.cells.any { cell -> cell.photo.id == photo }
                }
            if (line >= 0) return firsts[at] + line
        }
        return null
    }
}

fun isSparse(months: List<PhotoMonth>): Boolean {
    val all = months.sumOf { it.count }
    return months.size > 1 && all <= FEW && all / months.size.toFloat() < SCATTERED
}
