package app.arza.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import app.arza.arza
import app.arza.data.Answer
import app.arza.data.Answered
import app.arza.data.Paged
import app.arza.data.Pages
import app.arza.data.Problem
import app.arza.data.Question
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow

private const val NEAR_THE_END = 20
private const val MINUTE = 60_000L

val LocalToTop = staticCompositionLocalOf<Flow<Unit>> { emptyFlow() }

@Composable
fun <T : Any> rememberAnswer(question: Question<T>, asks: Boolean = true): Answer<T> {
    val answers = LocalContext.current.arza.answers
    val answer = remember(question.name) { answers.of(question) }
    DisposableEffect(answer, asks) {
        if (asks) answer.watch()
        onDispose { if (asks) answer.unwatch() }
    }
    return answer
}

@Composable
fun NotYet(answer: Answer<*>, now: Answered<*>, modifier: Modifier = Modifier, gone: String? = null) {
    val problem = now.problem
    when {
        problem != null -> ErrorState(gone.takeIf { problem.gone } ?: problem.why, onRetry = { answer.refresh() }, modifier)
        !now.looking -> LoadingState(modifier)
    }
}

@Composable
fun OutOfDate(answer: Answer<*>, now: Answered<*>, modifier: Modifier = Modifier) {
    val problem = now.problem ?: return
    if (now.value == null) return
    Row(modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(
            outOfDate(problem, now.at),
            style = MaterialTheme.typography.bodySmall,
            color = LocalArzaColors.current.mutedText,
            modifier = Modifier.weight(1f).padding(vertical = 8.dp),
        )
        TextButton(onClick = { answer.refresh() }) { Text("Try again") }
    }
}

fun LazyListScope.top(notice: @Composable () -> Unit) = item(key = "top") { Box(Modifier.heightIn(min = 1.dp)) { notice() } }

fun LazyGridScope.top(notice: @Composable () -> Unit) =
    item(key = "top", span = { GridItemSpan(maxLineSpan) }) { Box(Modifier.heightIn(min = 1.dp)) { notice() } }

@Composable
fun ToTop(scroll: suspend () -> Unit) {
    val asked = LocalToTop.current
    LaunchedEffect(asked) { asked.collect { scroll() } }
}

fun outOfDate(problem: Problem, at: Long): String {
    val then = Instant.ofEpochMilli(at).atZone(ZoneId.systemDefault())
    val pattern = if (then.toLocalDate() == LocalDate.now()) "'at' HH:mm" else "EEEE 'at' HH:mm"
    return "${problem.why}. This is how things were ${then.format(DateTimeFormatter.ofPattern(pattern, Locale.ENGLISH))}."
}

@Composable
fun <T : Any> LoadMore(list: LazyListState, pages: Pages<T>, answer: Answer<Paged<T>>) {
    LaunchedEffect(list, answer) {
        snapshotFlow { list.layoutInfo.let { it.totalItemsCount - (it.visibleItemsInfo.lastOrNull()?.index ?: 0) } }
            .collect { left ->
                val more = answer.now.value.let { it.value?.more == true && it.problem == null }
                if (left <= NEAR_THE_END && more) pages.next(answer)
            }
    }
}

@Composable
fun rememberNow(): Instant {
    var now by remember { mutableStateOf(Instant.now()) }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                now = Instant.now()
                delay(MINUTE - now.toEpochMilli() % MINUTE + 1)
            }
        }
    }
    return now
}

@Composable
fun rememberOwnersZone(): ZoneId {
    val settings by rememberAnswer(LocalContext.current.arza.questions.settings).now.collectAsState()
    val name = settings.value?.timeZone
    return remember(name) { name?.let { runCatching { ZoneId.of(it) }.getOrNull() } ?: ZoneId.systemDefault() }
}

@Composable
fun rememberToday(): LocalDate {
    val now = rememberNow()
    return remember(now) { now.atZone(ZoneId.systemDefault()).toLocalDate() }
}
