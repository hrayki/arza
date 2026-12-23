package app.arza.data

import app.arza.music.MusicStore
import app.arza.music.Track
import app.arza.ui.ActivityShown
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer

private const val TASKS = 100
private const val FILES = 100
private const val ROWS = 200
const val MOST_FOUND = 100
private const val NOTES = 60
private const val CHANGES = 50
private const val MOST_CHANGES = 200
private const val PHOTOS = 90
private const val MOST_PHOTOS = 500
private const val SONGS = 500
private const val LONG = 60 * 60_000L

private fun here() = ZoneId.systemDefault().id

@Serializable data class Titles(val titles: List<TitleEntity>, val counts: List<ShowCount>)

@Serializable data class ArticleCopy(val html: String? = null)

enum class TaskGroup(val asked: TaskWhen? = null) {
    Overdue(TaskWhen.Overdue),
    Planned(TaskWhen.Planned),
    Someday(TaskWhen.Someday),
    Done,
}

data class PhotoView(val album: String? = null, val favourites: Boolean = false, val year: Int? = null) {
    val all: Boolean
        get() = this == PhotoView()
}

private fun topicsOf(kind: TitleKind) =
    listOfNotNull(kind.asA<LiveTopic>(), LiveTopic.Episode.takeIf { kind == TitleKind.Show || kind == TitleKind.Podcast })

private inline fun <reified E : Entity> List<E>.holding(items: List<Entity>) = map { own ->
    items.lastOrNull { it.id == own.id } as? E ?: own
}

private fun List<NoteEntity>.holding(items: List<Entity>, belongs: (NoteEntity) -> Boolean): Pair<List<NoteEntity>, List<NoteEntity>> {
    val saved = items.filterIsInstance<NoteEntity>().map { it.copy(body = null) }
    return holding(saved) to saved.filter { made -> none { it.id == made.id } && belongs(made) }
}

fun List<NoteCard>.withNotes(items: List<Entity>, folder: String?): List<NoteCard> {
    val (notes, missing) = map { it.note }.holding(items) { folder == null || it.parentId == folder }
    if (missing.isEmpty() && notes == map { it.note }) return this
    return (missing.map { NoteCard(it) } + zip(notes) { card, note -> card.copy(note = note) }).sortedWith(
        compareByDescending<NoteCard> { it.note.properties.pinned }.thenByDescending { it.note.updatedAt }
    )
}

@JvmName("membersHolding")
private fun List<SeriesItem>.holding(items: List<Entity>): List<SeriesItem> {
    val titles = items.filterIsInstance<TitleEntity>().associateBy { it.id }
    return if (titles.isEmpty()) this else map { one -> titles[one.item.id]?.let { one.copy(item = it) } ?: one }
}

private fun List<SeriesItem>.done() = count { it.item.properties.status == TitleStatus.Done }

private fun SeriesView.holding(items: List<Entity>): SeriesView = this.items.holding(items).let { copy(items = it, done = it.done()) }

private val titleTopics =
    arrayOf(LiveTopic.Movie, LiveTopic.Show, LiveTopic.Book, LiveTopic.Game, LiveTopic.Podcast, LiveTopic.Series, LiveTopic.Episode)

class Questions(private val api: Api, private val store: MusicStore) {
    val home =
        Question(
            "home",
            about(
                LiveTopic.Note,
                LiveTopic.Folder,
                LiveTopic.Event,
                LiveTopic.Task,
                LiveTopic.Article,
                LiveTopic.File,
                LiveTopic.FileFolder,
                LiveTopic.Settings,
                *titleTopics,
                text = true,
            ),
            Keep(Home.serializer()),
        ) {
            api.getHome(here())
        }

    fun tasks(group: TaskGroup, today: LocalDate) =
        Pages(
            if (group == TaskGroup.Done) "tasks done" else "tasks ${group.name.lowercase()} $today",
            about(LiveTopic.Task),
            TASKS,
            TaskEntity.serializer(),
            { tasks, items -> tasks.holding(items) },
            { it.id },
        ) { limit, offset ->
            val done = true.takeIf { group == TaskGroup.Done }
            api.listTasks(done = done, `when` = group.asked, tz = here(), limit = limit, offset = offset).let { Paged(it.tasks, it.total) }
        }

    fun schedule(from: LocalDate, until: LocalDate) =
        Question(
            "schedule $from $until",
            about(LiveTopic.Event, LiveTopic.Task),
            Keep(ListSerializer(ScheduleItem.serializer())),
            { list, items -> list.holding(items) },
        ) {
            api.listSchedule(from = "$from", to = "$until", tz = here())
        }

    fun day(day: LocalDate) =
        Question(
            "day $day",
            about(LiveTopic.Event, LiveTopic.Task, LiveTopic.Note, LiveTopic.File, LiveTopic.Article, LiveTopic.Settings, *titleTopics),
            Keep(Day.serializer()),
            { shown, items -> shown.holding(items) },
        ) {
            api.getDay("$day", tz = here())
        }

    fun noteCards(folder: String?) =
        Pages(
            folder?.let { "notes in $it" } ?: "notes",
            about(LiveTopic.Note, LiveTopic.Folder, LiveTopic.File, text = true),
            NOTES,
            NoteCard.serializer(),
            { cards, items -> cards.withNotes(items, folder) },
            { it.note.id },
        ) { limit, offset ->
            api.listNotes(folderId = folder, limit = limit, offset = offset).let { Paged(it.notes, it.total) }
        }

    fun notesDirectlyIn(folder: String?) =
        Question(
            "tree ${folder ?: "top"}",
            about(LiveTopic.Note, LiveTopic.Folder),
            Keep(ListSerializer(NoteEntity.serializer())),
            { notes, items -> notes.holding(items) { it.parentId == folder }.let { (there, missing) -> there + missing } },
        ) {
            if (folder == null) api.listTopNotes() else api.listAll<NoteEntity>(parentId = folder)
        }

    val highlights =
        Question("highlights", about(LiveTopic.Article, text = true), Keep(ListSerializer(ArticleHighlights.serializer()))) {
            api.listHighlights()
        }

    fun articleCopy(id: String) =
        Question("copy $id", { it.anything }, Keep(ArticleCopy.serializer())) {
            attempt { ArticleCopy(api.getArticleCopy(id).html) }
                .getOrElse { if (it is ApiException && it.code == 404) ArticleCopy(null) else throw it }
        }

    val folders =
        Question(
            "folders",
            about(LiveTopic.Folder),
            Keep(ListSerializer(FolderEntity.serializer())),
            { folders, items -> folders.holding(items) },
        ) {
            api.listAll<FolderEntity>()
        }

    fun shelf(kind: TitleKind?): Question<Titles> {
        val kinds = kind?.let(::listOf) ?: (TitleKind.entries - TitleKind.Article)
        return Question(
            "shelf-${kind?.value ?: "all"}",
            about(*kinds.flatMap(::topicsOf).toTypedArray()),
            Keep(Titles.serializer()),
            { shown, items -> shown.copy(titles = shown.titles.holding(items)) },
        ) {
            coroutineScope {
                val titles = kinds.map { async { api.listAll<TitleEntity>(listOfNotNull(it.asA<EntityType>())) } }
                val counts = async { if (TitleKind.Show in kinds) api.listShowCounts() else emptyList() }
                Titles(titles.awaitAll().flatten(), counts.await())
            }
        }
    }

    fun series(kind: TitleKind?) =
        Question(
            "series-${kind?.value ?: "all"}",
            about(*titleTopics),
            Keep(ListSerializer(SeriesView.serializer())),
            { series, items -> series.map { it.holding(items) } },
        ) {
            api.listSeries(kind?.asA<SeriesKind>())
        }

    val upNext = Question("up-next", about(*titleTopics), Keep(ListSerializer(UpNextItem.serializer()))) { api.listUpNext() }

    fun photos(view: PhotoView) =
        Question(
            "photos ${view.album} ${view.favourites} ${view.year}".takeUnless { view.all } ?: "photos",
            about(LiveTopic.File, LiveTopic.FileFolder),
            if (view.all) Keep(PhotosPage.serializer()) { it.copy(photos = it.photos.take(PHOTOS), nextCursor = null) } else null,
        ) { shown ->
            val wanted = shown?.photos?.size ?: 0
            val first = photosAfter(view, null, wanted.coerceIn(PHOTOS, MOST_PHOTOS))
            val all = first.photos.toMutableList()
            var next = first.nextCursor
            while (next != null && all.size < wanted) {
                val page = photosAfter(view, next, (wanted - all.size).coerceIn(PHOTOS, MOST_PHOTOS))
                all += page.photos
                next = page.nextCursor
            }
            first.copy(photos = all.distinctBy { it.id }, nextCursor = next)
        }

    suspend fun morePhotos(view: PhotoView, answer: Answer<PhotosPage>) = answer.more { shown ->
        val page = photosAfter(view, shown.nextCursor ?: return@more shown, PHOTOS)
        shown.copy(photos = (shown.photos + page.photos).distinctBy { it.id }, nextCursor = page.nextCursor)
    }

    private suspend fun photosAfter(view: PhotoView, cursor: String?, limit: Int) =
        api.listPhotos(albumId = view.album, favourite = true.takeIf { view.favourites }, year = view.year, cursor = cursor, limit = limit)

    val onThisDay =
        Question(
            "on-this-day",
            about(LiveTopic.File, LiveTopic.FileFolder, LiveTopic.Settings),
            Keep(ListSerializer(PhotoItem.serializer())),
        ) {
            api.listPhotosOnThisDay(here())
        }

    fun files(folder: String?, kind: FileKind?, sort: FileSort) =
        Pages(
            "files ${sort.value} ${kind?.value ?: folder ?: "top"}",
            about(LiveTopic.File, LiveTopic.FileFolder),
            FILES,
            FileEntity.serializer(),
            { files, items -> files.holding(items) },
            { it.id },
        ) { limit, offset ->
            val place = folder.takeIf { kind == null }
            val top = true.takeIf { kind == null && folder == null }
            api.listFiles(folderId = place, top = top, kind = kind, sort = sort, limit = limit, offset = offset).let {
                Paged(it.files, it.total)
            }
        }

    fun foundFiles(words: String, kind: FileKind?) =
        Question<List<FileEntity>>("found ${kind?.value} $words", about(LiveTopic.File)) {
            api.searchEntities(q = words, type = listOf(EntityType.File), kind = kind, limit = MOST_FOUND).filterIsInstance<FileEntity>()
        }

    fun foldersIn(folder: String?) =
        Question(
            "folders in ${folder ?: "top"}",
            about(LiveTopic.File, LiveTopic.FileFolder),
            Keep(ListSerializer(FolderContents.serializer())),
        ) {
            api.listFileFolders(parentId = folder)
        }

    fun table(file: FileEntity) =
        Question<FileTable>("table ${file.id} ${file.version}", { it.anything }, freshFor = LONG) {
            it ?: api.getFileTable(file.id, "1-$ROWS")
        }

    suspend fun moreRows(file: FileEntity, answer: Answer<FileTable>) = answer.more { shown ->
        val from = shown.nextRow ?: return@more shown
        val page = api.getFileTable(file.id, "$from-${from + ROWS - 1}")
        shown.copy(rows = shown.rows + page.rows, nextRow = page.nextRow)
    }

    fun words(file: FileEntity) =
        Question<FileTextPage>("words ${file.id} ${file.version} ${file.metadata.indexed}", { it.anything }, freshFor = LONG) {
            it ?: api.getFileText(file.id)
        }

    suspend fun moreWords(file: FileEntity, answer: Answer<FileTextPage>) = answer.more { shown ->
        val page = api.getFileText(file.id, shown.nextOffset ?: return@more shown)
        shown.copy(text = shown.text + page.text, nextOffset = page.nextOffset)
    }

    val fileFolders =
        Question(
            "file-folders",
            about(LiveTopic.FileFolder),
            Keep(ListSerializer(FileFolderEntity.serializer())),
            { folders, items -> folders.holding(items) },
        ) {
            api.listAll<FileFolderEntity>()
        }

    val songs =
        Question<List<Track>>("songs", about(LiveTopic.Track, LiveTopic.Album, LiveTopic.Artist), freshFor = LONG) {
            store.refresh().also { store.downloadMissing() }
        }

    val music =
        Question(
            "music",
            about(LiveTopic.Playlist, LiveTopic.Track, LiveTopic.Album, LiveTopic.Artist),
            Keep(MusicLibrary.serializer()),
        ) {
            api.getMusic()
        }

    fun musicStats(days: Int) =
        Question("music-stats $days", about(LiveTopic.MusicListen, LiveTopic.Track), Keep(MusicStatsSummary.serializer())) {
            api.getMusicStats(days = days)
        }

    fun songsOf(playlist: String) =
        Question("songs $playlist", about(LiveTopic.Playlist, LiveTopic.Track), Keep(ListSerializer(Song.serializer()))) {
            val songs = mutableListOf<Song>()
            do {
                val page = api.listSongs(playlistId = playlist, limit = SONGS, offset = songs.size)
                songs += page.songs
            } while (page.songs.isNotEmpty() && songs.size < page.total)
            songs.distinctBy { it.id }
        }

    fun item(id: String) = Question(itemName(id), aboutItem(id), Keep(EntitySerializer)) { api.getItem(id) }

    fun links(id: String) = Question("links $id", aboutAnyItem, Keep(EntityLinks.serializer())) { api.getEntityLinks(id) }

    fun seriesOf(id: String) =
        Question(
            "series of $id",
            about(*titleTopics),
            Keep(ListSerializer(ItemSeriesContext.serializer())),
            { series, items -> series.map { one -> one.items.holding(items).let { one.copy(items = it, done = it.done()) } } },
        ) {
            api.listSeriesOf(id)
        }

    fun oneSeries(id: String) =
        Question("series $id", about(*titleTopics), Keep(SeriesView.serializer()), { series, items -> series.holding(items) }) {
            api.getSeries(id)
        }

    fun episodes(id: String) =
        Question(
            "episodes $id",
            aboutItem(id),
            Keep(ListSerializer(EpisodeEntity.serializer())),
            { episodes, items -> episodes.holding(items) },
        ) {
            api.listAll<EpisodeEntity>(parentId = id)
                .sortedWith(compareBy({ it.properties.season }, { it.properties.number }, { it.metadata.aired }))
        }

    fun editions(book: String) =
        Question<List<BookEdition>>("editions $book", { it.anything }) { api.listBookEditions(book).distinctBy { it.id } }

    fun activity(shown: ActivityShown) =
        Pages("activity ${shown.name}", { it.type != LiveTopic.MusicListen }, CHANGES, id = Activity::id) { limit, offset ->
            val most = minOf(limit, MOST_CHANGES)
            val got =
                api.listActivity(
                    action = Action.Deleted.takeIf { shown == ActivityShown.Deleted },
                    by = ActorKind.Client.takeIf { shown == ActivityShown.ByAi },
                    limit = most,
                    offset = offset,
                )
            Paged(got, offset + got.size + if (got.size < most) 0 else 1)
        }

    val notifications = Question<List<Notification>>("notifications", about(LiveTopic.Notification)) { api.listNotifications() }

    val settings = Question("settings", about(LiveTopic.Settings), Keep(Settings.serializer())) { api.getSettings() }

    val update = Question("update", about(LiveTopic.Settings), Keep(UpdateInfo.serializer())) { api.checkUpdate() }

    val sessions = Question<List<SessionInfo>>("sessions", about(LiveTopic.Settings)) { api.listSessions() }
}
