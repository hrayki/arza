package app.arza.data

import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

private const val SETTLES = 300L
private const val FIRST_TRY = 2_000L
private const val LAST_TRY = 60_000L

class EventStream(private val heard: (LiveEvent) -> Unit) {
    private val data = StringBuilder()

    fun line(text: String) {
        when {
            text.startsWith("data:") -> data.append(text.removePrefix("data:").removePrefix(" ")).append('\n')
            text.isEmpty() && data.isNotEmpty() -> {
                heard(runCatching { wire.decodeFromString<LiveEvent>(data.toString()) }.getOrDefault(LiveEvent()))
                data.clear()
            }
        }
    }
}

class Live(private val api: Api, private val answers: Answers, private val onReminders: suspend () -> Unit) {
    suspend fun follow() = coroutineScope {
        val heard = Channel<LiveEvent>(Channel.UNLIMITED)
        launch {
            for (first in heard) {
                delay(SETTLES)
                val events = generateSequence(first) { heard.tryReceive().getOrNull() }.toList()
                answers.changed(*events.toTypedArray())
                if (events.any { it.type == LiveTopic.Notification || it.type == null }) onReminders()
            }
        }
        var opened = false
        var wait = FIRST_TRY
        while (true) {
            attempt {
                api.follow(
                    onOpen = {
                        if (opened) heard.trySend(LiveEvent()) else launch { answers.resume() }
                        opened = true
                        wait = FIRST_TRY
                    },
                    onEvent = { heard.trySend(it) },
                )
            }
            withTimeoutOrNull(wait) { merge(Connection.online.drop(1), Connection.reached.drop(1)).filter { it }.first() }
            wait = (wait * 2).coerceAtMost(LAST_TRY)
        }
    }
}
