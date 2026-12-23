package app.arza.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.arza.arza
import app.arza.data.MusicStatsSummary
import app.arza.music.Track

private enum class Period(val days: Int, val label: String, val says: String) {
    Week(7, "7 days", "in the last 7 days"),
    Month(30, "30 days", "in the last 30 days"),
    Year(365, "A year", "in the last year"),
    Always(0, "All time", "since the first one"),
}

private const val MOST = 10

@Composable
fun MusicStats(now: SongsNow, onShow: (Screen) -> Unit) {
    val app = LocalContext.current.arza
    var span by rememberSaveable { mutableStateOf(Period.Month) }
    val answer = rememberAnswer(app.questions.musicStats(span.days))
    val asked by answer.now.collectAsState()
    var before by remember { mutableStateOf<Pair<Period, MusicStatsSummary>?>(null) }
    asked.value?.let { before = span to it }
    val (shown, stats) = before ?: (span to null)
    val library by rememberAnswer(app.questions.music).now.collectAsState()
    val artists = remember(library.value) { library.value?.artists.orEmpty().associateBy { it.id } }
    val muted = LocalArzaColors.current.mutedText
    val list = rememberLazyListState()
    ToTop { list.animateScrollToItem(0) }
    LazyColumn(Modifier.fillMaxSize(), list, contentPadding = pagePadding(6)) {
        top { OutOfDate(answer, asked) }
        item(key = "span") { FilterChips(Period.entries.map { Chip(it, it.label) }, span, { span = it }, Modifier.bleed(PageMargin)) }
        if (stats == null || (asked.value == null && asked.problem != null))
            return@LazyColumn item(key = "waiting") { NotYet(answer, asked) }
        if (stats.totalPlays == 0)
            return@LazyColumn item(key = "nothing") {
                Teach(
                    if (shown == Period.Always) "Nothing played yet" else "Nothing played in that time",
                    "A song counts once you've listened to it for 30 seconds, or to half of a shorter one.",
                )
            }
        item(key = "all") {
            Column(Modifier.padding(top = 10.dp, bottom = 8.dp)) {
                Text(
                    lengthInWords(stats.totalSeconds),
                    style = MaterialTheme.typography.headlineLarge.copy(fontFeatureSettings = "lnum"),
                )
                Text(
                    "${plural(stats.totalPlays, "play")} of ${plural(stats.uniqueTracks, "song")}, ${shown.says}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = muted,
                )
            }
        }
        if (stats.topArtists.isNotEmpty()) {
            item(key = "artists") { SectionTitle("Artists you played most", Modifier.padding(top = 10.dp)) }
            item(key = "faces") {
                Sideways(Modifier.bleed(PageMargin), Arrangement.spacedBy(14.dp), PaddingValues(horizontal = PageMargin)) {
                    for (one in stats.topArtists.take(MOST)) {
                        val id = one.artistId
                        Column(
                            Modifier.width(grown(100.dp)).clip(RowShape).clickable(enabled = id != null) {
                                id?.let { onShow(Screen.MusicItem(it)) }
                            },
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            Cover(artists[id]?.let(app.api::coverUrl), one.name, shape = CircleShape)
                            Text(
                                one.name,
                                style = MaterialTheme.typography.labelLarge,
                                maxLines = nameLines(),
                                overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center,
                                modifier = Modifier.padding(top = 6.dp),
                            )
                            Text(plural(one.plays, "play"), style = MaterialTheme.typography.bodySmall, color = muted)
                        }
                    }
                }
            }
        }
        val top = stats.topTracks.take(MOST)
        if (top.isNotEmpty()) item(key = "songs") { SectionTitle("Songs you played most", Modifier.padding(top = 10.dp)) }
        items(top, key = { "top ${it.trackId}" }) { one ->
            val ids = top.map { it.trackId }
            Played(ids, one.trackId, one.title, one.artist, plural(one.plays, "play"), now)
        }
        val lately = stats.recent.take(MOST)
        if (lately.isNotEmpty()) item(key = "lately") { SectionTitle("Lately", Modifier.padding(top = 10.dp)) }
        items(lately.size, key = { "lately $it" }) { at ->
            val one = lately[at]
            Played(lately.map { it.trackId }, one.trackId, one.title, one.artist, moment(one.playedAt), now)
        }
    }
}

@Composable
private fun Played(ids: List<String>, id: String, title: String, artist: String?, end: String, now: SongsNow) {
    val app = LocalContext.current.arza
    val track = now.music.track(id)
    SongRow(
        (track ?: Track(id, title)).copy(artist = artist.orEmpty(), album = ""),
        now,
        end = end,
        onPlay = track?.let { { app.play(ids.distinct().mapNotNull(now.music::track), it) } },
        menu = null,
    )
}
