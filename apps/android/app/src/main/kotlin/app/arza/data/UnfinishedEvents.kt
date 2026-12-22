package app.arza.data

import app.arza.ui.EventForm
import java.io.File
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.serialization.Serializable

@Serializable data class Unfinished(val event: String? = null, val before: EventForm, val form: EventForm)

class UnfinishedEvents(dir: File) {
    private val kept = Kept(dir, Unfinished.serializer())
    private val _all = MutableStateFlow(kept.all())
    val all: StateFlow<Map<String, Unfinished>> = _all.asStateFlow()

    fun put(key: String, unfinished: Unfinished) {
        kept.put(key, unfinished)
        _all.update { it + (key to unfinished) }
    }

    fun drop(key: String) {
        kept.remove(key)
        _all.update { it - key }
    }

    fun erase() {
        kept.erase()
        _all.value = emptyMap()
    }
}
