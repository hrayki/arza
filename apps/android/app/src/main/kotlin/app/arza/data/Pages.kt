package app.arza.data

import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable

private const val MOST = 500

@Serializable
data class Paged<T>(val items: List<T> = emptyList(), val total: Int = 0) {
    val more: Boolean
        get() = items.size < total
}

class Pages<T : Any>(
    name: String,
    about: About,
    private val size: Int,
    kept: KSerializer<T>? = null,
    private val holding: ((List<T>, List<Entity>) -> List<T>)? = null,
    private val id: (T) -> String,
    private val load: suspend (limit: Int, offset: Int) -> Paged<T>,
) {
    val question =
        Question(
            name,
            about,
            kept?.let { item -> Keep(Paged.serializer(item)) { it.copy(items = it.items.take(size)) } },
            holding?.let { hold ->
                { paged, items -> hold(paged.items, items).let { Paged(it, paged.total + it.size - paged.items.size) } }
            },
        ) { shown ->
            val wanted = maxOf(size, shown?.items?.size ?: 0)
            val all = mutableListOf<T>()
            var total: Int
            do {
                val page = load(minOf(wanted - all.size, MOST), all.size)
                all += page.items
                total = page.total
            } while (page.items.isNotEmpty() && all.size < minOf(wanted, page.total))
            Paged(all.distinctBy(id), total)
        }

    suspend fun next(answer: Answer<Paged<T>>) = answer.more { shown ->
        val page = load(size, shown.items.size)
        Paged((shown.items + page.items).distinctBy(id), if (page.items.isEmpty()) shown.items.size else page.total)
    }
}
