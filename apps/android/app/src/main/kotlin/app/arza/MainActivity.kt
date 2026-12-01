package app.arza

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import app.arza.data.ShareParser
import app.arza.data.SharedContent
import app.arza.ui.AppShell
import app.arza.ui.ArzaTheme
import app.arza.ui.SignInScreen

class MainActivity : ComponentActivity() {
    private val open = mutableStateOf<String?>(null)
    private val openEntity = mutableStateOf<String?>(null)
    private val openNotification = mutableStateOf<String?>(null)
    private val shared = mutableStateOf<SharedContent?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) consumeIntent(intent)
        setContent {
            ArzaTheme {
                val state by arza.session.state.collectAsState()
                if (!state.signedIn) {
                    SignInScreen()
                } else {
                    AppShell(
                        open = open.value,
                        openEntityId = openEntity.value,
                        openNotificationId = openNotification.value,
                        sharedContent = shared.value,
                        onOpened = {
                            open.value = null
                            openEntity.value = null
                            openNotification.value = null
                        },
                        onSharedHandled = { shared.value = null },
                    )
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        consumeIntent(intent)
    }

    private fun consumeIntent(intent: Intent?) {
        if (intent == null) return
        intent.getStringExtra(OPEN)?.let { open.value = it }
        intent.getStringExtra(ENTITY)?.let { openEntity.value = it }
        intent.getStringExtra(NOTIFICATION)?.let { openNotification.value = it }
        ShareParser.fromIntent(intent)?.let { shared.value = it }
    }

    companion object {
        const val OPEN = "open"
        const val OPEN_SCHEDULE = "schedule"
        const val OPEN_MUSIC = "music"
        const val NOTIFICATION = "notification"
        const val ENTITY = "entity"
    }
}
