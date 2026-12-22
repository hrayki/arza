package app.arza.ui

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import app.arza.data.attempt
import app.arza.data.userMessage
import java.time.Duration
import java.time.LocalDate
import java.time.LocalDateTime
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

data class Page<T>(val items: List<T>, val total: Int)

private const val MOST = 500
private const val NEAR_THE_END = 20

@Stable
class Pages<T : Any>(private val size: Int, private val id: (T) -> String, private val load: suspend (limit: Int, offset: Int) -> Page<T>) {
    var items by mutableStateOf<List<T>?>(null)
        private set

    var total by mutableIntStateOf(0)
        private set

    var error by mutableStateOf<String?>(null)
        private set

    val more: Boolean
        get() = items.let { it != null && it.size < total }

    private val loading = Mutex()

    suspend fun refresh() = loading.withLock {
        val wanted = maxOf(size, items?.size ?: 0)
        attempt {
            val all = mutableListOf<T>()
            do {
                val page = load(minOf(wanted - all.size, MOST), all.size)
                all += page.items
                total = page.total
            } while (page.items.isNotEmpty() && all.size < minOf(wanted, page.total))
            items = all.distinctBy(id)
        }
            .onSuccess { error = null }
            .onFailure { error = it.userMessage() }
    }

    suspend fun next() {
        if (!loading.tryLock()) return
        try {
            val known = items ?: return
            attempt { load(size, known.size) }
                .onSuccess { page ->
                    items = (known + page.items).distinctBy(id)
                    total = if (page.items.isEmpty()) known.size else page.total
                    error = null
                }
                .onFailure { error = it.userMessage() }
        } finally {
            loading.unlock()
        }
    }
}

@Composable
fun LoadMore(list: LazyListState, pages: Pages<*>) {
    LaunchedEffect(list, pages) {
        snapshotFlow {
            val shown = list.layoutInfo
            val last = shown.visibleItemsInfo.lastOrNull()?.index ?: 0
            pages.items?.size.takeIf { pages.more && pages.error == null && last >= shown.totalItemsCount - NEAR_THE_END }
        }
            .collect { if (it != null) pages.next() }
    }
}

@Composable
fun rememberToday(): LocalDate {
    var today by remember { mutableStateOf(LocalDate.now()) }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                val now = LocalDateTime.now()
                today = now.toLocalDate()
                val midnight = Duration.between(now, today.plusDays(1).atStartOfDay()).toMillis()
                delay(minOf(midnight + 1, 60_000L))
            }
        }
    }
    return today
}
