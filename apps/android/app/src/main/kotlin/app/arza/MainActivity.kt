package app.arza

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import app.arza.ui.AppShell
import app.arza.ui.ArzaTheme
import app.arza.ui.SignInScreen

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            ArzaTheme {
                val state by arza.session.state.collectAsState()
                if (state.token.isBlank()) {
                    SignInScreen()
                } else {
                    AppShell()
                }
            }
        }
    }
}
