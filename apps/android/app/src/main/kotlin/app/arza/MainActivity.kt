package app.arza

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import app.arza.data.Connection
import app.arza.data.SharedContent
import app.arza.data.sharedIn
import app.arza.ui.AppShell
import app.arza.ui.ArzaTheme
import app.arza.ui.Asked
import app.arza.ui.LocalReached
import app.arza.ui.Place
import app.arza.ui.SignInScreen

class MainActivity : ComponentActivity() {
    private val asked = mutableStateOf<Asked?>(null)
    private val shared = mutableStateOf<SharedContent?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        when {
            savedInstanceState == null -> if (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0) take(intent)
            savedInstanceState.getBoolean(SHARING) -> shared.value = sharedIn(intent)
        }
        setContent {
            ArzaTheme {
                val state by arza.session.state.collectAsState()
                val reached by Connection.reached.collectAsState()
                CompositionLocalProvider(LocalReached provides reached) {
                    if (state.signedIn)
                        AppShell(asked.value, shared.value, onAsked = { asked.value = null }, onShared = { shared.value = null })
                    else SignInScreen()
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        take(intent)
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putBoolean(SHARING, shared.value != null)
    }

    override fun onStart() {
        super.onStart()
        arza.onShown()
    }

    override fun onStop() {
        super.onStop()
        arza.onHidden()
    }

    private fun take(intent: Intent) {
        val place = intent.getStringExtra(OPEN)?.let { name -> Place.entries.firstOrNull { it.name == name } }
        val wants = Asked(intent.getStringExtra(ENTITY), intent.getStringExtra(NOTIFICATION), place)
        if (wants != Asked()) asked.value = wants
        sharedIn(intent)?.let { shared.value = it }
    }

    companion object {
        const val OPEN = "open"
        const val NOTIFICATION = "notification"
        const val ENTITY = "entity"
        private const val SHARING = "sharing"
    }
}
