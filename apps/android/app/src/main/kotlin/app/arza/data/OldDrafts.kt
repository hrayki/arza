package app.arza.data

import android.content.Context
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

@Serializable private data class OldEdit(val title: String? = null, val body: String? = null, val properties: JsonObject? = null)

@Serializable private data class OldDraft(val edit: OldEdit, val baseVersion: Int)

fun takeOldDrafts(context: Context, drafts: Kept<Draft>) {
    val old = context.getSharedPreferences("drafts", Context.MODE_PRIVATE)
    if (old.all.isEmpty()) return
    for ((id, kept) in old.all) {
        val (edit, version) = runCatching { wire.decodeFromString<OldDraft>(kept as String) }.getOrNull() ?: continue
        val mine = Edit(edit.title, edit.body, edit.properties).values()
        if (mine.isNotEmpty()) drafts.put(id, Draft(id = id, mine = mine, version = version))
    }
    drafts.finish()
    context.deleteSharedPreferences("drafts")
}
