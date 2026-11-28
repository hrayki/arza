package app.arza.data

import android.content.Context
import app.arza.BuildConfig
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

data class SessionState(
    val serverUrl: String = BuildConfig.DEFAULT_SERVER,
    val token: String = "",
    val username: String = "",
    val theme: String = "system",
)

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
        val clean = serverUrl.trim().trimEnd('/')
        prefs.edit().putString("server_url", clean).putString("token", token).putString("username", username).apply()
        _state.value = _state.value.copy(serverUrl = clean, token = token, username = username)
    }

    fun setTheme(theme: String) {
        prefs.edit().putString("theme", theme).apply()
        _state.value = _state.value.copy(theme = theme)
    }

    fun clear() {
        prefs.edit().remove("token").remove("username").apply()
        _state.value = _state.value.copy(token = "", username = "")
    }
}
