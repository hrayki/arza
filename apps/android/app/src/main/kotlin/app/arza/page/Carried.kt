package app.arza.page

private const val MOST_COMPARED = 1_000_000
private val token = Regex("""\s|[\p{L}\p{N}]+|[^\s\p{L}\p{N}]""")

private class Change(val from: Int, val to: Int, val words: String)

private fun tokens(text: String) = token.findAll(text).map { it.value }.toList()

private fun changes(before: String, after: String): List<Change> {
    val (old, new) = tokens(before) to tokens(after)
    val most = minOf(old.size, new.size)
    val same = (0 until most).firstOrNull { old[it] != new[it] } ?: most
    val sameAtEnd = (0 until most - same).firstOrNull { old[old.size - 1 - it] != new[new.size - 1 - it] } ?: (most - same)
    val was = old.subList(same, old.size - sameAtEnd)
    val now = new.subList(same, new.size - sameAtEnd)
    val start = old.take(same).sumOf { it.length }
    if ((was.size + 1L) * (now.size + 1) > MOST_COMPARED)
        return listOf(Change(start, start + was.sumOf { it.length }, now.joinToString("")))
    val shared = Array(was.size + 1) { IntArray(now.size + 1) }
    for (i in was.indices.reversed()) for (j in now.indices.reversed()) shared[i][j] =
        if (was[i] == now[j]) shared[i + 1][j + 1] + 1 else maxOf(shared[i + 1][j], shared[i][j + 1])
    return buildList {
        var i = 0
        var j = 0
        var at = start
        while (i < was.size || j < now.size) {
            if (i < was.size && j < now.size && was[i] == now[j]) {
                at += was[i].length
                i++
                j++
                continue
            }
            val from = at
            val words = StringBuilder()
            while ((i < was.size || j < now.size) && !(i < was.size && j < now.size && was[i] == now[j])) if (
                j == now.size || (i < was.size && shared[i + 1][j] >= shared[i][j + 1])
            )
                at += was[i++].length
            else words.append(now[j++])
            add(Change(from, at, words.toString()))
        }
    }
}

fun carried(before: String, mine: String, theirs: String): String {
    if (before == mine || mine == theirs) return theirs
    if (before == theirs) return mine
    val gone = BooleanArray(before.length)
    val written = mutableMapOf<Int, String>()
    for (change in changes(before, theirs) + changes(before, mine)) {
        gone.fill(true, change.from, change.to)
        written[change.from] = written[change.from].orEmpty() + change.words
    }
    return buildString {
        for (at in 0..before.length) {
            written[at]?.let(::append)
            if (at < before.length && !gone[at]) append(before[at])
        }
    }
}
