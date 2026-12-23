package app.arza.ui

import app.arza.data.ArticleEntity
import app.arza.data.TitleStatus
import app.arza.data.finished
import java.time.LocalDate
import kotlin.math.max
import kotlin.math.roundToInt

private const val HOUR = 60
private const val MANY_HOURS = 10
private const val WHOLE = 100

val ArticleEntity.minutes: Int
    get() = metadata.readingMinutes ?: 0

val ArticleEntity.begun: Boolean
    get() = properties.status == TitleStatus.InProgress

val ArticleEntity.minutesLeft: Int
    get() = if (minutes == 0) 0 else max(1, (minutes * (WHOLE - (properties.readTo ?: 0)) / WHOLE.toFloat()).roundToInt())

fun sayLength(article: ArticleEntity): String {
    val readTo = article.properties.readTo ?: 0
    return when {
        article.minutes == 0 -> ""
        !article.begun || readTo == 0 -> "${article.minutes} min"
        readTo >= WHOLE -> "Read to the end"
        else -> "${article.minutesLeft} min left"
    }
}

fun sayTime(minutes: Int): String {
    if (minutes == 0) return ""
    if (minutes < HOUR) return "$minutes min"
    val (hours, rest) = minutes / HOUR to minutes % HOUR
    return if (rest > 0 && hours < MANY_HOURS) "${plural(hours, "hour")} $rest min"
    else plural((minutes / HOUR.toFloat()).roundToInt(), "hour")
}

fun sayArticle(article: ArticleEntity, today: LocalDate = LocalDate.now()): String {
    val p = article.properties
    val finished = dateIn(p.finishedOn)
    val at =
        if (p.status == TitleStatus.Done) finished?.let { "Read ${shortDay(it, today)}" } else "Saved ${moment(article.createdAt, today)}"
    return listOfNotNull(article.metadata.site, sayLength(article), at).filter { it.isNotEmpty() }.joinToString(" · ")
}

enum class ArticleLength(val label: String, private val holds: (Int) -> Boolean) {
    Any("All", { true }),
    Short("5 min or less", { it in 1..5 }),
    Middling("Up to 15 min", { it in 6..15 }),
    Long("Longer", { it > 15 });

    fun has(article: ArticleEntity) = holds(article.minutesLeft)
}

private fun shortest(article: ArticleEntity) = article.minutes.takeIf { it > 0 } ?: Int.MAX_VALUE

enum class ArticleSort(val label: String, val order: Comparator<ArticleEntity>) {
    Newest("Last saved first", compareByDescending { it.createdAt }),
    Oldest("First saved first", compareBy { it.createdAt }),
    Shortest("Shortest first", compareBy(::shortest)),
    Title("Title", { a, b -> naturalCompare(a.title, b.title) }),
}

class ToRead(val begun: List<ArticleEntity>, val later: List<ArticleEntity>)

fun toRead(articles: List<ArticleEntity>, length: ArticleLength, sort: ArticleSort): ToRead {
    val (begun, later) = articles.filter { !it.finished() && length.has(it) }.partition { it.begun }
    return ToRead(begun.sortedByDescending { it.updatedAt }, later.sortedWith(sort.order))
}

fun readByYear(articles: List<ArticleEntity>): List<Pair<String, List<ArticleEntity>>> =
    articles
        .filter { it.properties.status == TitleStatus.Done }
        .sortedWith(compareByDescending<ArticleEntity> { it.properties.finishedOn.orEmpty() }.thenByDescending { it.createdAt })
        .groupBy { it.properties.finishedOn.orEmpty().take(4) }
        .toList()
