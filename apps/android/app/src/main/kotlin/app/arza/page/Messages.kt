package app.arza.page

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

@Serializable data class Spot(val top: Int = 0, val from: Int = 0, val to: Int = 0)

@Serializable
data class LinkRow(val id: String, val title: String, val about: String, val icon: String, val color: String, val own: Boolean)

@Serializable data class NextArticle(val id: String, val title: String, val length: String)

@Serializable data class ReaderLook(val size: Int = 18, val width: Int = 42)

@Serializable
data class ArticleShown(
    val html: String? = null,
    val why: String? = null,
    val overview: String? = null,
    val site: String? = null,
    val hasPage: Boolean = false,
    val readTo: Int = 0,
    val quote: Int? = null,
    val look: ReaderLook = ReaderLook(),
)

@Serializable data class Crumb(val id: String, val title: String)

@Serializable data class PageMark(val icon: String, val says: String)

@Serializable data class Linkable(val id: String, val title: String, val kind: String)

@Serializable data class LookedUp(val title: String, val kind: String)

@Serializable data class NamedFile(val key: String, val name: String)

@Serializable
enum class Insertion {
    @SerialName("checklist") Checklist,
    @SerialName("heading") Heading,
    @SerialName("link") Link,
    @SerialName("table") Table,
    @SerialName("maths") Maths,
    @SerialName("code") Code,
}

@Serializable
enum class Part {
    @SerialName("title") Title,
    @SerialName("body") Body,
    @SerialName("nothing") Nothing,
}

@Serializable
sealed interface ToPage {
    @Serializable
    @SerialName("look")
    data class Look(
        val dark: Boolean,
        val scale: Float,
        val titleScale: Float,
        val below: Float,
        val wide: Boolean,
        val explored: Boolean,
    ) : ToPage

    @Serializable
    @SerialName("open")
    data class Open(
        val doc: Int,
        val title: String,
        val body: String,
        val revision: Int,
        val place: Spot? = null,
        val focus: Part? = null,
        val article: ArticleShown? = null,
    ) : ToPage

    @Serializable @SerialName("close") data class Close(val doc: Int) : ToPage

    @Serializable
    @SerialName("words")
    data class Words(val doc: Int, val title: String, val body: String, val revision: Int, val after: Int) : ToPage

    @Serializable @SerialName("heard") data class Heard(val doc: Int, val seq: Int) : ToPage

    @Serializable
    @SerialName("about")
    data class About(
        val doc: Int,
        val folders: List<Crumb> = emptyList(),
        val marks: List<PageMark> = emptyList(),
        val facts: String = "",
        val over: Boolean = false,
        val next: NextArticle? = null,
        val linked: List<LinkRow> = emptyList(),
        val mentions: List<LinkRow> = emptyList(),
    ) : ToPage

    @Serializable @SerialName("insert") data class Insert(val doc: Int, val what: Insertion) : ToPage

    @Serializable @SerialName("undo") data class Undo(val doc: Int) : ToPage

    @Serializable @SerialName("redo") data class Redo(val doc: Int) : ToPage

    @Serializable @SerialName("rest") data class Rest(val doc: Int) : ToPage

    @Serializable @SerialName("highlight") data class Highlight(val doc: Int) : ToPage

    @Serializable @SerialName("focus") data class Focus(val doc: Int, val on: Part) : ToPage

    @Serializable @SerialName("attach") data class Attach(val doc: Int, val files: List<NamedFile>) : ToPage

    @Serializable @SerialName("sent") data class Sent(val doc: Int, val key: String, val fraction: Float) : ToPage

    @Serializable
    @SerialName("attached")
    data class Attached(val doc: Int, val key: String, val id: String, val title: String, val picture: Boolean) : ToPage

    @Serializable @SerialName("failed") data class Failed(val doc: Int, val key: String, val why: String) : ToPage

    @Serializable @SerialName("found") data class Found(val ask: Int, val items: List<Linkable>) : ToPage

    @Serializable @SerialName("looked") data class Looked(val ask: Int, val known: Boolean, val item: LookedUp? = null) : ToPage

    @Serializable @SerialName("article") data class Article(val doc: Int, val look: ReaderLook) : ToPage

    @Serializable @SerialName("copy") data class Copy(val doc: Int, val article: ArticleShown) : ToPage

    @Serializable @SerialName("go") data class Go(val doc: Int, val to: Int) : ToPage
}

@Serializable
sealed interface FromPage {
    val doc: Int?
        get() = null

    @Serializable @SerialName("ready") data object Ready : FromPage

    @Serializable @SerialName("drawn") data class Drawn(override val doc: Int) : FromPage

    @Serializable @SerialName("broken") data class Broken(override val doc: Int) : FromPage

    @Serializable @SerialName("closed") data class Closed(override val doc: Int) : FromPage

    @Serializable
    @SerialName("typed")
    data class Typed(override val doc: Int, val seq: Int, val revision: Int, val title: String? = null, val body: String? = null) : FromPage

    @Serializable @SerialName("place") data class Place(override val doc: Int, val top: Int, val from: Int, val to: Int) : FromPage

    @Serializable
    @SerialName("writing")
    data class Writing(override val doc: Int, val on: Part, val undo: Boolean, val redo: Boolean) : FromPage

    @Serializable @SerialName("find") data class Find(val ask: Int, val words: String) : FromPage

    @Serializable @SerialName("look up") data class LookUp(val ask: Int, val id: String) : FromPage

    @Serializable @SerialName("open item") data class OpenItem(val id: String) : FromPage

    @Serializable @SerialName("open folder") data class OpenFolder(val id: String) : FromPage

    @Serializable @SerialName("next") data class Next(val id: String) : FromPage

    @Serializable @SerialName("open address") data class OpenAddress(val address: String) : FromPage

    @Serializable @SerialName("copy") data class Copy(val words: String) : FromPage

    @Serializable @SerialName("say") data class Say(val problem: String) : FromPage

    @Serializable @SerialName("ticked") data object Ticked : FromPage

    @Serializable @SerialName("again") data class Again(override val doc: Int, val key: String) : FromPage

    @Serializable @SerialName("leave out") data class LeaveOut(override val doc: Int, val key: String) : FromPage

    @Serializable @SerialName("paste") data class Paste(override val doc: Int) : FromPage

    @Serializable @SerialName("link") data class Link(override val doc: Int) : FromPage

    @Serializable @SerialName("finish") data class Finish(override val doc: Int) : FromPage

    @Serializable @SerialName("original") data class Original(override val doc: Int) : FromPage

    @Serializable @SerialName("highlighted") data class Highlighted(override val doc: Int) : FromPage

    @Serializable @SerialName("unlink") data class Unlink(override val doc: Int, val id: String) : FromPage

    @Serializable @SerialName("choosing") data class Choosing(override val doc: Int, val words: Boolean) : FromPage

    @Serializable @SerialName("read") data class Read(override val doc: Int, val percent: Int, val moved: Boolean) : FromPage
}

val pageWire = Json {
    classDiscriminator = "is"
    ignoreUnknownKeys = true
    explicitNulls = false
    encodeDefaults = true
}
