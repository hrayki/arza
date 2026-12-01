package app.arza

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import app.arza.ui.AppShell
import app.arza.ui.ArzaTheme
import app.arza.ui.SignInScreen

class MainActivity : ComponentActivity() {
    private val open = mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) open.value = intent?.getStringExtra(OPEN)
        setContent {
            ArzaTheme {
                val state by arza.session.state.collectAsState()
                if (!state.signedIn) {
                    SignInScreen()
                } else {
                    AppShell(open = open.value, onOpened = { open.value = null })
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        intent.getStringExtra(OPEN)?.let { open.value = it }
    }

    companion object {
        const val OPEN = "open"
        const val OPEN_SCHEDULE = "schedule"
        const val OPEN_MUSIC = "music"
        const val NOTIFICATION = "notification"
        const val ENTITY = "entity"
    }
}
