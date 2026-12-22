package app.arza.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import app.arza.arza

private const val MOST = 40

class Shown {
    private val all =
        object : LinkedHashMap<String, Any>(MOST, 0.75f, true) {
            override fun removeEldestEntry(eldest: Map.Entry<String, Any>) = size > MOST
        }

    @Suppress("UNCHECKED_CAST") fun <T : Any> of(name: String, make: () -> T): T = all.getOrPut(name, make) as T

    fun clear() = all.clear()
}

@Composable
fun <T : Any> rememberShown(name: String, make: () -> T): T {
    val shown = LocalContext.current.arza.shown
    return remember(name) { shown.of(name, make) }
}
