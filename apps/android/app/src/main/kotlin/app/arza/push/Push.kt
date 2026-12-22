package app.arza.push

import android.content.Context
import android.os.Build
import android.util.Log
import app.arza.ArzaApp
import app.arza.BuildConfig
import app.arza.data.RegisterPushDeviceRequest
import app.arza.data.UnregisterPushDeviceRequest
import com.google.android.gms.tasks.Task
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.installations.FirebaseInstallations
import com.google.firebase.messaging.FirebaseMessaging
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.suspendCancellableCoroutine

object Push {
    val available: Boolean
        get() = BuildConfig.FIREBASE_APP.isNotEmpty()

    fun init(context: Context) {
        if (!available || FirebaseApp.getApps(context).isNotEmpty()) return
        runCatching {
            FirebaseApp.initializeApp(
                context,
                FirebaseOptions.Builder()
                    .setApplicationId(BuildConfig.FIREBASE_APP)
                    .setApiKey(BuildConfig.FIREBASE_KEY)
                    .setProjectId(BuildConfig.FIREBASE_PROJECT)
                    .setGcmSenderId(BuildConfig.FIREBASE_SENDER)
                    .build(),
            )
        }
            .onFailure { Log.w(TAG, "init", it) }
    }

    private val ready: Boolean
        get() = available && runCatching { FirebaseApp.getInstance() }.isSuccess

    suspend fun register(app: ArzaApp) {
        if (!ready) return
        try {
            FirebaseMessaging.getInstance().register().await()
            send(app, FirebaseInstallations.getInstance().id.await())
        } catch (e: Exception) {
            Log.w(TAG, "register", e)
        }
    }

    suspend fun send(app: ArzaApp, installationId: String) {
        if (!app.session.state.value.signedIn || installationId.isBlank()) return
        try {
            app.api.registerPushDevice(RegisterPushDeviceRequest(token = installationId, name = deviceName()))
        } catch (e: Exception) {
            Log.w(TAG, "register", e)
        }
    }

    suspend fun unregister(app: ArzaApp, serverUrl: String, sessionToken: String) {
        if (!ready) return
        try {
            runCatching {
                val id = FirebaseInstallations.getInstance().id.await()
                app.api.at(serverUrl, sessionToken).unregisterPushDevice(UnregisterPushDeviceRequest(token = id))
            }
            FirebaseMessaging.getInstance().unregister().await()
        } catch (e: Exception) {
            Log.w(TAG, "unregister", e)
        }
    }

    private fun deviceName(): String =
        listOf(Build.MANUFACTURER.replaceFirstChar { it.uppercase() }, Build.MODEL).distinct().joinToString(" ")

    private const val TAG = "ArzaPush"
}

suspend fun <T> Task<T>.await(): T = suspendCancellableCoroutine { cont ->
    addOnCompleteListener { t ->
        val e = t.exception
        if (e != null) cont.resumeWithException(e)
        else if (t.isCanceled) cont.cancel() else @Suppress("UNCHECKED_CAST") cont.resume(t.result as T)
    }
}
