package app.arza.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.edit
import app.arza.ArzaApp
import app.arza.arza
import app.arza.data.PhotoItem
import app.arza.data.PhotoMonth
import app.arza.data.PhotoView
import app.arza.data.Problem
import app.arza.data.Question
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

private const val KEPT = 2

@Stable
class PhotoMonths(private val app: ArzaApp, val view: PhotoView, private val scope: CoroutineScope) {
    private val answer = app.answers.of(app.questions.photoMonths(view))
    private val watched = mutableMapOf<String, Job>()
    private val loaded = mutableStateMapOf<String, List<PhotoItem>>()
    private val problems = mutableStateMapOf<String, Problem>()
    private val sure = mutableStateMapOf<String, Boolean>()

    var asked by mutableStateOf(answer.now.value)
        private set

    val months: List<PhotoMonth>?
        get() = asked.value

    init {
        for (month in months.orEmpty()) app.answers.known(question(month.month))?.let { loaded[month.month] = it }
        for (month in months.orEmpty().take(KEPT)) app.answers.of(question(month.month))
    }

    fun photos(month: String): List<PhotoItem>? = loaded[month]

    fun problem(month: String): Problem? = problems[month]

    fun isSure(month: String): Boolean = sure[month] == true

    val trouble: Problem?
        get() = problems.values.firstOrNull()

    fun again(month: String) {
        app.answers.of(question(month)).refresh()
    }

    private fun question(month: String) =
        app.questions.photosOf(view, month, keeps = view.all && months.orEmpty().take(KEPT).any { it.month == month })

    suspend fun follow() {
        answer.watch()
        try {
            answer.now.collect { asked = it }
        } finally {
            answer.unwatch()
            want(emptySet())
        }
    }

    fun refresh() {
        answer.refresh()
        problems.keys.toList().forEach(::again)
    }

    fun want(near: Set<String>) {
        (watched.keys - near).toList().forEach { watched.remove(it)?.cancel() }
        for (month in near - watched.keys) {
            val own = app.answers.of(question(month))
            own.now.value.value?.let { loaded[month] = it }
            watched[month] = scope.launch {
                own.watch()
                try {
                    own.now.collect { now ->
                        now.value?.let { loaded[month] = it }
                        sure[month] = now.sure
                        val problem = now.problem
                        if (problem == null || now.asking) problems.remove(month) else problems[month] = problem
                    }
                } finally {
                    own.unwatch()
                }
            }
        }
    }

    fun leaveOut(photo: String) {
        val month = loaded.entries.firstOrNull { (_, photos) -> photos.any { it.id == photo } }?.key ?: return
        app.answers.edit(question(month)) { photos -> photos.filterNot { it.id == photo } }
        app.answers.edit(app.questions.photoMonths(view)) { all ->
            all.map { if (it.month == month) it.copy(count = it.count - 1) else it }.filter { it.count > 0 }
        }
    }

    fun put(photo: PhotoItem) {
        val month = loaded.entries.firstOrNull { (_, photos) -> photos.any { it.id == photo.id } }?.key ?: return
        app.answers.edit(question(month)) { photos -> photos.map { if (it.id == photo.id) photo else it } }
    }
}

suspend fun ArzaApp.recallPhotos() {
    suspend fun <T : Any> known(question: Question<T>): T? {
        val answer = answers.of(question)
        if (answer.now.first { !it.looking }.value == null) answer.refresh().join()
        return answer.now.value.value
    }
    val view = PhotoView()
    val newest = known(questions.photoMonths(view))?.firstOrNull() ?: return
    known(questions.photosOf(view, newest.month, keeps = true))
}

@Composable
fun rememberPhotoMonths(view: PhotoView): PhotoMonths {
    val app = LocalContext.current.arza
    val scope = rememberCoroutineScope()
    val photos = remember(view) { PhotoMonths(app, view, scope) }
    LaunchedEffect(photos) { photos.follow() }
    return photos
}
