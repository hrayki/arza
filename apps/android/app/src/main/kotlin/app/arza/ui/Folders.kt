package app.arza.ui

import app.arza.data.Entity
import app.arza.data.FolderEntity
import app.arza.data.NoteEntity

private const val DEEPEST = 50

private fun named(item: Entity) = item.title.ifBlank { "Untitled" }

val byTitle = Comparator<Entity> { a, b -> naturalCompare(named(a), named(b)) }

fun naturalCompare(a: String, b: String): Int {
    val re = Regex("""\d+|\D+""")
    val x = re.findAll(a.lowercase()).map { it.value }.toList()
    val y = re.findAll(b.lowercase()).map { it.value }.toList()
    for (i in 0 until minOf(x.size, y.size)) {
        val p = x[i]
        val q = y[i]
        val c =
            if (p[0].isDigit() && q[0].isDigit()) {
                p.trimStart('0').length.compareTo(q.trimStart('0').length).takeIf { it != 0 }
                    ?: p.trimStart('0').compareTo(q.trimStart('0'))
            } else {
                p.compareTo(q)
            }
        if (c != 0) return c
    }
    return x.size.compareTo(y.size)
}

fun pathTo(folders: List<FolderEntity>, id: String?): List<FolderEntity> {
    val byId = folders.associateBy { it.id }
    return generateSequence(id?.let(byId::get)) { it.parentId?.let(byId::get) }.take(DEEPEST).toList().asReversed()
}

fun pathName(folders: List<FolderEntity>, id: String?): String = pathTo(folders, id).joinToString(" / ", transform = ::named)

fun isWithin(folders: List<FolderEntity>, id: String?, folder: String): Boolean = pathTo(folders, id).any { it.id == folder }

fun foldersToMoveTo(folders: List<FolderEntity>, item: Entity): List<Pair<String, String>> =
    folders
        .filter { it.id != item.parentId && !(item is FolderEntity && isWithin(folders, it.id, item.id)) }
        .map { it.id to pathName(folders, it.id) }
        .sortedWith { a, b -> naturalCompare(a.second, b.second) }

class Branch(val item: Entity, val depth: Int)

fun treeOf(
    folders: List<FolderEntity>,
    unfolded: Set<String>,
    loose: List<NoteEntity>,
    inside: Map<String, List<NoteEntity>>,
): List<Branch> {
    val known = folders.mapTo(hashSetOf()) { it.id }
    val seen = loose + inside.filterKeys { it in known && it in unfolded }.values.flatten()
    val notes = seen.groupBy { it.id }.values.map { copies -> copies.maxBy { it.version } }
    val placed = (folders + notes).groupBy { it.parentId?.takeIf(known::contains) }
    return buildList {
        fun walk(place: String?, depth: Int) {
            val (within, written) = placed[place].orEmpty().sortedWith(byTitle).partition { it is FolderEntity }
            for (folder in within) {
                add(Branch(folder, depth))
                if (folder.id in unfolded) walk(folder.id, depth + 1)
            }
            written.forEach { add(Branch(it, depth)) }
        }
        walk(null, 0)
    }
}
