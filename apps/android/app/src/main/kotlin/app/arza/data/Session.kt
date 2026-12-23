package app.arza.data

import android.content.Context
import androidx.core.content.edit
import app.arza.BuildConfig
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class SessionState(
    val serverUrl: String = BuildConfig.DEFAULT_SERVER,
    val token: String = "",
    val username: String = "",
    val theme: String = "system",
    val expired: Boolean = false,
) {
    val signedIn: Boolean
        get() = token.isNotBlank()
}

enum class Leaving {
    SignedOut,
    Expired,
}

class SessionStore(context: Context) {
    private val prefs = context.getSharedPreferences("arza_session", Context.MODE_PRIVATE)
    private val _state =
        MutableStateFlow(
            SessionState(
                serverUrl = prefs.getString("server_url", BuildConfig.DEFAULT_SERVER) ?: BuildConfig.DEFAULT_SERVER,
                token = prefs.getString("token", "") ?: "",
                username = prefs.getString("username", "") ?: "",
                theme = prefs.getString("theme", "system") ?: "system",
            )
        )
    val state: StateFlow<SessionState> = _state.asStateFlow()

    fun save(serverUrl: String, token: String, username: String) {
        val clean = normalizeServer(serverUrl)
        prefs.edit {
            putString("server_url", clean)
            putString("token", token)
            putString("username", username)
        }
        _state.update { it.copy(serverUrl = clean, token = token, username = username, expired = false) }
    }

    fun setTheme(theme: String) {
        prefs.edit { putString("theme", theme) }
        _state.update { it.copy(theme = theme) }
    }

    val leaving: Leaving?
        get() = prefs.getString("leaving", null)?.let { name -> Leaving.entries.find { it.name == name } }

    fun clear(leaving: Leaving): Boolean {
        synchronized(this) {
            if (!_state.value.signedIn) return false
            prefs.edit(commit = true) {
                remove("token")
                remove("username")
                putString("leaving", leaving.name)
            }
            _state.update { it.copy(token = "", username = "", expired = leaving == Leaving.Expired) }
            return true
        }
    }

    fun left() = prefs.edit { remove("leaving") }

    companion object {
        fun normalizeServer(url: String): String = url.trim().trimEnd('/').let { if (it.isEmpty() || "://" in it) it else "https://$it" }
    }
}
