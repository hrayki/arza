package app.arza.push

import android.util.Log
import app.arza.arza
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull

class Messaging : FirebaseMessagingService() {
    override fun onRegistered(installationId: String) {
        val app = arza
        if (!app.session.state.value.signedIn) return
        app.scope.launch { Push.send(app, installationId) }
    }

    override fun onNewToken(token: String) {
        val app = arza
        if (!app.session.state.value.signedIn) return
        app.scope.launch { Push.register(app) }
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val app = arza
        if (!app.session.state.value.signedIn) return
        if (message.data["t"] !in setOf("new", "read")) return
        runBlocking {
            withTimeoutOrNull(15_000) {
                try {
                    Shade.sync(app)
                } catch (e: Exception) {
                    Log.w("ArzaPush", "sync", e)
                }
            }
        }
    }
}
