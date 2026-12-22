package app.arza.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AddTask
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.DarkMode
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.UploadFile
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.ArticleEntity
import app.arza.data.Entity
import app.arza.data.EntityType
import app.arza.data.NewTask
import app.arza.data.TitleKind
import app.arza.data.asA
import app.arza.data.attempt
import app.arza.data.linkIn
import app.arza.data.userMessage
import app.arza.data.withoutHash
import java.io.File
import java.time.LocalDate
import java.time.LocalTime
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.map

private class Offer(
    override val key: String,
    override val label: String,
    val icon: ImageVector,
    val tint: Color? = null,
    val text: AnnotatedString = AnnotatedString(label),
    val under: AnnotatedString? = null,
    val understood: NewTask? = null,
    val hint: String = "",
    val stays: Boolean = false,
    val run: () -> Unit,
) : Offered

private val latelyTypes =
    listOf(
        EntityType.Note,
        EntityType.Task,
        EntityType.Event,
        EntityType.File,
        EntityType.Movie,
        EntityType.Show,
        EntityType.Book,
        EntityType.Game,
        EntityType.Podcast,
        EntityType.Article,
        EntityType.Series,
        EntityType.Album,
        EntityType.Playlist,
    )
private const val SETTLES = 120L
private const val FOUND = 30

@Composable
fun SearchScreen(
    adding: Adding,
    onBack: () -> Unit,
    onGo: (Place) -> Unit,
    onOpen: (Entity) -> Unit,
    onSheet: (Sheet) -> Unit,
    onPickFiles: () -> Unit,
    onPickPhotos: () -> Unit,
) {
    val app = LocalContext.current.arza
    val colors = LocalArzaColors.current
    val dark = colors.isDark
    var query by rememberSaveable { mutableStateOf("") }
    var taskOnly by rememberSaveable { mutableStateOf(false) }
    var found by remember { mutableStateOf<List<Entity>>(emptyList()) }
    var lately by remember { mutableStateOf<List<Entity>>(emptyList()) }
    var asked by remember { mutableStateOf("") }
    var problem by remember { mutableStateOf<String?>(null) }
    var waiting by remember { mutableStateOf(false) }
    var again by remember { mutableIntStateOf(0) }
    val typed = query.trim()
    val focus = remember { FocusRequester() }

    BackHandler(enabled = taskOnly) {
        query = ""
        taskOnly = false
    }
    LaunchedEffect(Unit) {
        runCatching { focus.requestFocus() }
        attempt { app.api.listEntities(type = latelyTypes, limit = 8) }.onSuccess { lately = it }
    }
    LaunchedEffect(typed, taskOnly, again) {
        if (typed.isEmpty() || taskOnly) {
            asked = typed
            problem = null
            return@LaunchedEffect
        }
        delay(SETTLES)
        attempt { app.api.searchEntities(q = typed, limit = FOUND) }
            .onSuccess {
                found = it
                problem = null
            }
            .onFailure {
                found = emptyList()
                problem = it.userMessage()
            }
        asked = typed
    }

    fun offerOf(item: Entity, link: String?): Offer {
        val saved = link != null && item is ArticleEntity && item.metadata.providerId == withoutHash(link)
        return Offer(
            key = item.id,
            label = if (saved) typed else item.title.ifBlank { "Untitled" },
            icon = typeIcon(item.type),
            text = AnnotatedString(item.title.ifBlank { "Untitled" }),
            under = item.snippet?.let(::snippetText),
            hint = typeName(item.type),
            run = { onOpen(item) },
        )
    }

    fun named(what: String, name: String) = AnnotatedString("$what “$name”")

    fun lookUp(kind: TitleKind, words: String) = onSheet(Sheet.LookUp(kind, words))

    fun newEvent(form: EventForm, typed: EventForm = form) = onSheet(Sheet.Event(EventTarget(blank = form, typed = typed)))

    val makes =
        listOf(
            Offer("new note", "New note", Icons.Default.EditNote, run = { adding.note() }),
            Offer("new task", "New task", Icons.Default.AddTask, stays = true, run = { taskOnly = true }),
            Offer("new event", "New event", Icons.Default.Event, run = { newEvent(EventForm.blank(LocalDate.now())) }),
            Offer("upload", "Upload files", Icons.Default.UploadFile, run = onPickFiles),
            Offer("upload photos", "Upload photos", Icons.Default.PhotoLibrary, run = onPickPhotos),
            Offer("add title", "Add a movie, show, book, game or podcast", Icons.Default.Add, run = { lookUp(TitleKind.Movie, "") }),
            Offer("add article", "Save an article", Icons.AutoMirrored.Filled.Article, run = { lookUp(TitleKind.Article, "") }),
        )
    val others =
        listOf(
            Offer("new folder", "New folder for notes", Icons.Default.CreateNewFolder, run = { adding.folder("New folder") }),
            Offer(
                "theme",
                "Light or dark",
                Icons.Default.DarkMode,
                stays = true,
                run = { app.session.setTheme(if (dark) "light" else "dark") },
            ),
        )

    fun offers(): List<Group<Offer>> {
        if (typed.isEmpty()) {
            if (taskOnly) return emptyList()
            return listOf(Group("Add", makes), Group("Lately", lately.map { offerOf(it, null) }), Group("More", others)).filter {
                it.rows.isNotEmpty()
            }
        }
        val task = parseQuickAdd(typed)
        val p = task.properties
        val addTask =
            Offer(
                "task named",
                task.title,
                Icons.Default.AddTask,
                text = named("New task", task.title),
                understood = task.takeIf(::readsMore),
                run = { adding.task(typed) },
            )
        if (taskOnly) return listOf(Group("Add", listOf(addTask)))
        val link = linkIn(typed)
        val isSaved = link != null && found.any { it is ArticleEntity && it.metadata.providerId == withoutHash(link) }
        val day = p?.dueDate?.let { LocalDate.parse(it) } ?: LocalDate.now()
        val blank = EventForm.blank(day, p?.dueTime?.let(LocalTime::parse))
        return arrange(
            typed,
            readsMore(task),
            Offers(
                pages = Place.entries.map { place -> Offer(place.name, place.label, place.icon, run = { onGo(place) }) },
                commands = makes + others,
                found = found.map { offerOf(it, link) },
                article =
                    if (link == null || isSaved) null
                    else
                        Offer(
                            "article",
                            "Save article",
                            Icons.AutoMirrored.Filled.Article,
                            under = AnnotatedString(link),
                            run = { adding.article(link) },
                        ),
                task = addTask,
                others =
                    listOf(
                        Offer("note named", typed, Icons.Default.EditNote, text = named("New note", typed), run = { adding.note(typed) }),
                        Offer(
                            "event named",
                            typed,
                            Icons.Default.Event,
                            text = named("New event", task.title),
                            run = {
                                newEvent(blank, blank.copy(title = task.title, repeat = p?.repeat, repeatEvery = p?.repeatEvery ?: 1))
                            },
                        ),
                    ),
                lookUps =
                    if (link != null) emptyList()
                    else
                        mixedKinds.map { kind ->
                            Offer(
                                "look up ${kind.value}",
                                kindLabel(kind),
                                typeIcon(kind.asA<EntityType>()),
                                text = named(kindLabel(kind), typed),
                                run = { lookUp(kind, typed) },
                            )
                        },
            ),
        )
    }

    val groups = offers()

    fun run(offer: Offer) {
        waiting = false
        if (offer.stays) {
            query = ""
            offer.run()
            return
        }
        onBack()
        offer.run()
    }

    LaunchedEffect(waiting, asked, typed) { if (waiting && asked == typed) groups.firstOrNull()?.rows?.firstOrNull()?.let(::run) }

    Column(modifier = Modifier.fillMaxSize().imePadding()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = 4.dp, end = 12.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
            OutlinedTextField(
                value = query,
                onValueChange = {
                    query = it
                    waiting = false
                },
                placeholder = { Text(if (taskOnly) "What needs doing?" else "Find anything, or add it", maxLines = 1) },
                trailingIcon = {
                    if (query.isNotEmpty() || taskOnly) {
                        IconButton(
                            onClick = {
                                if (query.isEmpty()) taskOnly = false
                                query = ""
                            }
                        ) {
                            Icon(Icons.Default.Close, contentDescription = "Clear")
                        }
                    }
                },
                singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = if (taskOnly) ImeAction.Done else ImeAction.Go),
                keyboardActions = KeyboardActions(onAny = { waiting = typed.isNotEmpty() }),
                modifier = Modifier.weight(1f).focusRequester(focus),
            )
        }
        HorizontalDivider(color = colors.border)
        LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            if (typed.isEmpty()) {
                item(key = "how") {
                    Text(
                        if (taskOnly) "Like “Pay rent tomorrow 9am”: a date, a time or “every monday” in it is understood."
                        else
                            "Type to find something, or to add it: a task like “Pay rent tomorrow”, a note's name, or a link to an article.",
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        modifier = Modifier.padding(horizontal = 20.dp, vertical = 10.dp),
                    )
                }
            }
            problem
                ?.takeIf { typed.isNotEmpty() }
                ?.let { why ->
                    item(key = "problem") {
                        InlineNotice("Couldn't look in your library: $why.", Modifier.padding(horizontal = 20.dp)) { again++ }
                    }
                }
            groups.forEachIndexed { at, group ->
                item(key = "head $at ${group.heading}") {
                    Text(
                        group.heading,
                        style = MaterialTheme.typography.labelMedium,
                        color = colors.mutedText,
                        modifier = Modifier.padding(start = 20.dp, top = 14.dp, bottom = 4.dp),
                    )
                }
                items(group.rows, key = { "$at ${it.key}" }) { offer -> OfferRow(offer) { run(offer) } }
            }
        }
    }
}

@Composable
private fun OfferRow(offer: Offer, onClick: () -> Unit) {
    val colors = LocalArzaColors.current
    Row(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).heightIn(min = 52.dp).padding(horizontal = 20.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Icon(offer.icon, null, tint = offer.tint ?: colors.mutedText, modifier = Modifier.size(20.dp))
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(offer.text, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
            offer.understood?.let { Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) { Understood(it) } }
            offer.under
                ?.takeIf { it.isNotEmpty() }
                ?.let {
                    Text(
                        it,
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.mutedText,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
        }
        if (offer.hint.isNotEmpty()) Text(offer.hint, style = MaterialTheme.typography.labelSmall, color = colors.subtleText)
    }
}
