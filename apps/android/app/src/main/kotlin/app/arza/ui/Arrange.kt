package app.arza.ui

interface Offered {
    val key: String
    val label: String

    val words: String
        get() = ""
}

data class Offers<R : Offered>(
    val pages: List<R>,
    val commands: List<R>,
    val found: List<R>,
    val article: R?,
    val task: R,
    val others: List<R>,
    val lookUps: List<R>,
)

data class Group<R : Offered>(val heading: String, val rows: List<R>)

private fun plain(text: String) = text.trim().lowercase()

fun <R : Offered> arrange(typed: String, dated: Boolean, offers: Offers<R>): List<Group<R>> {
    val asked = plain(typed)
    val words = asked.split(Regex("""\s+"""))
    fun begins(row: R) = plain(row.label).startsWith(asked) || (asked.length > 1 && plain(row.label).startsWith("new $asked"))
    fun holds(row: R) = !begins(row) && words.all { it in plain("${row.label} ${row.words}") }
    val goTo = Group("Go to", offers.pages.filter(::begins))
    val act = Group("Actions", offers.commands.filter(::begins))
    val library = Group("In your library", offers.found)
    val add = Group("Add", if (dated) listOf(offers.task) + offers.others else offers.others.take(1) + offers.task + offers.others.drop(1))
    val saveFirst = Group("Add", listOfNotNull(offers.article))
    val known = offers.found.any { plain(it.label) == asked }
    val middle =
        when {
            known -> listOf(library, act, add)
            dated -> listOf(act, add, library)
            else -> listOf(act, library, add)
        }
    return (listOf(saveFirst, goTo) +
            middle +
            listOf(Group("Look up", offers.lookUps), Group("More", (offers.pages + offers.commands).filter(::holds))))
        .filter { it.rows.isNotEmpty() }
}
